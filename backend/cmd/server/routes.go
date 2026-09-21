package main

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/api"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/config"
	"arcspace/backend/internal/db"
	"arcspace/backend/internal/gpucalc"
	"arcspace/backend/internal/jobs"
	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/vault"
	"github.com/jackc/pgx/v5/pgxpool"
)

type staticFS struct {
	fs  embed.FS
	sub fs.FS
}

// checkRole — middleware: требует роль не ниже min.
func checkRole(min auth.Role, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if auth.ContextRole(r.Context()).Level() < min.Level() {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

// checkRoleRW — middleware: для GET/HEAD требует read, для остальных методов — write.
func checkRoleRW(read, write auth.Role, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		min := read
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			min = write
		}
		if auth.ContextRole(r.Context()).Level() < min.Level() {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func registerRoutes(
	mux *http.ServeMux,
	cfg *config.Config,
	router *ai.Router,
	queue *ai.RequestQueue,
	dbConn *db.Client,
	skillStore *mcp.SkillStore,
	mcpHost *mcp.MCPHost,
	providers *mcp.ProviderStore,
	mr *ai.ModelRouter,
	sfs staticFS,
	skillsDir string,
	authStore *auth.Store,
	jobManager *jobs.Manager,
	vlt *vault.Vault,
) {
	authn := auth.Authenticate(auth.Mode(cfg.AuthMode), authStore)

	var agentClient *db.AgentClient
	var pool *pgxpool.Pool
	if dbConn != nil {
		agentClient = db.NewAgentClient(dbConn.Pool)
		pool = dbConn.Pool
	}
	claudeDir := api.EnsureClaudeDir(skillsDir)

	// gate — CORS → аутентификация → проверка роли.
	gate := func(min auth.Role, h http.HandlerFunc) http.HandlerFunc {
		return api.CORS(cfg.CORSOrigin, authn(checkRole(min, h)))
	}
	// gateRW — роли для чтения (GET) и изменений раздельно.
	gateRW := func(read, write auth.Role, h http.HandlerFunc) http.HandlerFunc {
		return api.CORS(cfg.CORSOrigin, authn(checkRoleRW(read, write, h)))
	}

	// Публичные
	mux.HandleFunc("/api/health", api.CORS(cfg.CORSOrigin, api.HealthHandler(dbConn)))

	// Профиль и управление пользователями
	mux.HandleFunc("/api/me", gate(auth.RoleViewer, api.MeHandler()))
	mux.HandleFunc("/api/admin/users", gate(auth.RoleAdmin, api.AdminUsersHandler(authStore)))
	mux.HandleFunc("/api/admin/users/", gate(auth.RoleAdmin, api.AdminUsersHandler(authStore)))

	// Мониторинг: статус observability-стека (все роли) и последние job (admin).
	mux.HandleFunc("/api/monitoring/status", gate(auth.RoleViewer, api.MonitoringStatusHandler()))
	if jobManager != nil {
		mux.HandleFunc("/api/admin/jobs/recent", gate(auth.RoleAdmin, api.RecentJobsHandler(jobManager)))
	}

	// Анализ и диаграммы (architect+)
	mux.HandleFunc("/api/analyze", gate(auth.RoleArchitect, api.AnalyzeHandler(router, queue, dbConn)))
	var jh *api.JobHandlers
	if jobManager != nil {
		jh = api.NewJobHandlers(jobManager)
		mux.HandleFunc("/api/analyze/stream", gate(auth.RoleArchitect, api.EnqueueAnalysisHandler(jh)))
		mux.HandleFunc("/api/re-analyze", gate(auth.RoleArchitect, api.EnqueueReanalyzeHandler(jh)))
		mux.HandleFunc("/api/diagram/", gate(auth.RoleArchitect, api.EnqueueDiagramHandler(jh)))
		mux.HandleFunc("/api/jobs/", gate(auth.RoleArchitect, api.JobHandler(jh)))
		mux.HandleFunc("/api/jobs", gate(auth.RoleArchitect, api.JobHandler(jh)))
	} else {
		mux.HandleFunc("/api/analyze/stream", gate(auth.RoleArchitect, api.StreamAnalyzeHandler(router, queue, dbConn)))
		mux.HandleFunc("/api/re-analyze", gate(auth.RoleArchitect, api.ReAnalyzeHandler(router, queue, dbConn)))
		mux.HandleFunc("/api/diagram/", gate(auth.RoleArchitect, api.DiagramHandler(router, queue)))
	}
	mux.HandleFunc("/api/render-puml", gate(auth.RoleArchitect, api.RenderHandler()))

	// Каталог нормативов: чтение — viewer, изменение — catalog_editor
	mux.HandleFunc("/api/normative-tasks", gateRW(auth.RoleViewer, auth.RoleCatalogEditor, api.NormativeTasksHandler()))
	mux.HandleFunc("/api/normative-tasks/create", gate(auth.RoleCatalogEditor, api.CreateNormativeTaskHandler(dbConn)))

	// Документация API (viewer+)
	mux.HandleFunc("/api/openapi.yaml", gate(auth.RoleViewer, api.OpenAPIHandler(sfs.fs)))
	mux.HandleFunc("/api/docs", gate(auth.RoleViewer, api.DocsHandler()))

	if dbConn != nil {
		mux.HandleFunc("/api/friction-config", gate(auth.RoleViewer, api.FrictionConfigGetHandler(dbConn.Pool)))
		// architect+: подбор friction-параметров — часть работы архитектора (как и ключи провайдеров).
		mux.HandleFunc("/api/friction-config/update", gate(auth.RoleArchitect, api.FrictionConfigUpdateHandler(dbConn.Pool)))
	}

	// Файловые инструменты (admin+)
	mux.HandleFunc("/api/tools/list-dir", gate(auth.RoleAdmin, handleListDir()))
	mux.HandleFunc("/api/tools/read-file", gate(auth.RoleAdmin, handleReadFile()))
	mux.HandleFunc("/api/tools/grep-search", gate(auth.RoleAdmin, handleGrepSearch()))
	mux.HandleFunc("/api/tools/write-file", gate(auth.RoleAdmin, handleWriteFile()))
	mux.HandleFunc("/api/tools/create-dir", gate(auth.RoleAdmin, handleCreateDir()))
	mux.HandleFunc("/api/tools/rename", gate(auth.RoleAdmin, handleRename()))
	mux.HandleFunc("/api/tools/delete", gate(auth.RoleAdmin, handleDelete()))

	// FCC-совместимый API: чат — viewer (общий openrouter доступен всем ролям), чтение — viewer, управление — admin.
	mux.HandleFunc("/api/fcc/v1/messages", gate(auth.RoleViewer, ai.AnthropicHandler(ai.AnthropicDeps{
		MR:         mr,
		Store:      providers,
		MCPHost:    mcpHost,
		Agent:      agentClient,
		SkillStore: skillStore,
		ClaudeDir:  claudeDir,
		Pool:       pool,
		Vault:      vlt,
	})))
	mux.HandleFunc("/api/fcc/v1/messages/count_tokens", gate(auth.RoleViewer, ai.AnthropicTokenCountHandler()))
	mux.HandleFunc("/api/fcc/v1/models", gate(auth.RoleViewer, ai.AnthropicModelsHandler(providers, vlt)))
	mux.HandleFunc("/api/fcc/health", gate(auth.RoleViewer, api.JSONHandler(map[string]string{"status": "healthy"})))
	mux.HandleFunc("/api/ai/status", gate(auth.RoleViewer, api.AIStatusHandler(router)))
	mux.HandleFunc("/api/fcc/skills", gateRW(auth.RoleViewer, auth.RoleAdmin, api.SkillsHandler(skillStore, mcpHost)))
	mux.HandleFunc("/api/fcc/skills/", gateRW(auth.RoleViewer, auth.RoleAdmin, api.SkillsItemHandler(skillStore)))
	mux.HandleFunc("/api/fcc/providers", gateRW(auth.RoleViewer, auth.RoleArchitect, api.ProvidersHandler(providers, router, vlt)))
	mux.HandleFunc("/api/fcc/providers/", gateRW(auth.RoleViewer, auth.RoleArchitect, api.ProvidersItemHandler(providers, router, vlt)))
	// Vault per-user API-ключей: СВОИМИ управляет любой viewer+ (владелец всегда
	// из контекста запроса); чужие видит/отзывает только admin via /api/admin/vault.
	mux.HandleFunc("/api/vault/keys", gate(auth.RoleViewer, api.VaultKeysHandler(vlt)))
	mux.HandleFunc("/api/vault/keys/", gate(auth.RoleViewer, api.VaultKeyItemHandler(vlt)))
	mux.HandleFunc("/api/admin/vault", gate(auth.RoleAdmin, api.AdminVaultListHandler(vlt)))
	mux.HandleFunc("/api/admin/vault/", gate(auth.RoleAdmin, api.AdminVaultItemHandler(vlt)))
	mux.HandleFunc("/api/vault/share", gateRW(auth.RoleArchitect, auth.RoleAdmin, api.VaultShareHandler(vlt)))
	mux.HandleFunc("/api/vault/unshare", gateRW(auth.RoleArchitect, auth.RoleAdmin, api.VaultUnshareHandler(vlt)))
	// Список общих (shared) моделей виден и viewer'у (только чтение: в «Мои
	// ключи» девелопер видит общие модели списком внизу блока). Мутации
	// (share/unshare) остаются за architect/admin — см. строки ниже.
	mux.HandleFunc("/api/vault/shared/list", gateRW(auth.RoleViewer, auth.RoleAdmin, api.VaultSharedListHandler(vlt)))
	mux.HandleFunc("/api/vault/default", gateRW(auth.RoleArchitect, auth.RoleAdmin, api.VaultUserDefaultHandler(vlt)))
	mux.HandleFunc("/api/admin/vault/default", gate(auth.RoleAdmin, api.AdminVaultSystemDefaultHandler(vlt)))
	mux.HandleFunc("/api/fcc/mcp", gateRW(auth.RoleViewer, auth.RoleAdmin, api.MCPHandler(skillsDir)))
	mux.HandleFunc("/api/fcc/mcp/", gateRW(auth.RoleViewer, auth.RoleAdmin, api.MCPItemHandler(skillsDir)))

	if dbConn != nil {
		gpuCalcHandler := gpucalc.NewHandler(dbConn.Pool)
		gpuMin := func(r *http.Request) auth.Role {
			switch r.URL.Path {
			case "/api/gpu-calc/calculate", "/api/gpu-calc/hf-import":
				return auth.RoleArchitect
			}
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				return auth.RoleViewer
			}
			return auth.RoleCatalogEditor
		}
		gpucalc.RegisterRoutes(mux, func(_ string, h http.HandlerFunc) http.HandlerFunc {
			return api.CORS(cfg.CORSOrigin, authn(checkRoleFunc(gpuMin, h)))
		}, cfg.CORSOrigin, gpuCalcHandler)

		ph := &api.ProjectHandler{
			Pool:             dbConn.Pool,
			Router:           router,
			Queue:            queue,
			JobManager:       jobManager,
			EstimatorBaseURL: cfg.EstimatorBaseURL,
			EstimatorAPIKey:  cfg.EstimatorAPIKey,
			GitLabURL:        cfg.GitLabURL,
			GitLabToken:      cfg.GitLabToken,
		}
		mux.HandleFunc("/api/projects", gateRW(auth.RoleViewer, auth.RoleArchitect, ph.ServeHTTP))
		mux.HandleFunc("/api/projects/", gateRW(auth.RoleViewer, auth.RoleArchitect, ph.ServeHTTP))

		mux.HandleFunc("/api/agent/sessions", gate(auth.RoleViewer, api.AgentSessionHandler(agentClient)))
		mux.HandleFunc("/api/agent/sessions/", gate(auth.RoleViewer, api.AgentSessionHandler(agentClient)))
	}

	mux.HandleFunc("/api/agent/claude-md", gateRW(auth.RoleViewer, auth.RoleArchitect, api.ClaudeMdHandler(claudeDir)))
	mux.HandleFunc("/api/agent/claude-md/", gateRW(auth.RoleViewer, auth.RoleArchitect, api.ClaudeMdHandler(claudeDir)))

	mux.Handle("/", spaCacheHandler(http.FileServer(http.FS(sfs.sub))))
}

// spaCacheHandler задаёт корректные заголовки кэширования для встроенного
// фронтенда: хэшированные ассеты в /assets/ кэшируются на год (immutable),
// а index.html и SPA-маршруты всегда ревалидируются — иначе после деплоя
// новой сборки браузер продолжает показывать старый бандл.
func spaCacheHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}

// checkRoleFunc — middleware: минимальная роль вычисляется по запросу.
func checkRoleFunc(min func(*http.Request) auth.Role, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if auth.ContextRole(r.Context()).Level() < min(r).Level() {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
		next(w, r)
	}
}
