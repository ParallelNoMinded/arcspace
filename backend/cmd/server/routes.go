package main

import (
	"context"
	"embed"
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/alerting"
	"arcspace/backend/internal/api"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/config"
	"arcspace/backend/internal/db"
	"arcspace/backend/internal/gpucalc"
	"arcspace/backend/internal/jobs"
	"arcspace/backend/internal/llmlog"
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

// authenticateLLM — после аутентификации помечает LLM-вызовы запроса его
// пользователем (атрибуция расхода, FinOps B4).
func authenticateLLM(authn func(http.HandlerFunc) http.HandlerFunc) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return authn(func(w http.ResponseWriter, r *http.Request) {
			ctx := llmlog.WithAttribution(r.Context(), llmlog.Attribution{User: auth.ContextEmail(r.Context())})
			next(w, r.WithContext(ctx))
		})
	}
}

// registerMonitoringRoutes — алерты, журнал LLM-вызовов и цены моделей (admin).
func registerMonitoringRoutes(mux *http.ServeMux, cfg *config.Config, authStore *auth.Store, llm llmlog.Store, alerts alerting.Store, pool *pgxpool.Pool) {
	authn := auth.Authenticate(auth.Mode(cfg.AuthMode), authStore)
	gate := func(h http.HandlerFunc) http.HandlerFunc {
		return api.CORS(cfg.CORSOrigin, authn(checkRole(auth.RoleAdmin, h)))
	}
	mux.HandleFunc("/api/monitoring/alerts", gate(api.AlertsHandler(alerts)))
	mux.HandleFunc("/api/monitoring/alerts/", gate(api.AlertsHandler(alerts)))
	mux.HandleFunc("/api/monitoring/llm/", gate(api.LLMCallsHandler(llm)))
	mux.HandleFunc("/api/monitoring/llm/prices", gate(api.ModelPricesHandler(pool, llm)))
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
	authn := authenticateLLM(auth.Authenticate(auth.Mode(cfg.AuthMode), authStore))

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
	mux.HandleFunc("/api/version", api.CORS(cfg.CORSOrigin, api.VersionHandler()))
	// Режим WBS: кто генерирует (встроенный конвейер / Hermes) и можно ли править.
	mux.HandleFunc("/api/wbs/config", gate(auth.RoleDeveloper, api.WBSConfigHandler()))

	// Профиль и управление пользователями
	mux.HandleFunc("/api/me", gate(auth.RoleDeveloper, api.MeHandler()))
	mux.HandleFunc("/api/admin/users", gate(auth.RoleAdmin, api.AdminUsersHandler(authStore)))
	mux.HandleFunc("/api/admin/users/", gate(auth.RoleAdmin, api.AdminUsersHandler(authStore)))
	mux.HandleFunc("/api/admin/roles/journal", gate(auth.RoleAdmin, api.AdminRoleJournalHandler(authStore)))

	// Мониторинг: статус observability-стека (все роли) и последние job (admin).
	mux.HandleFunc("/api/monitoring/status", gate(auth.RoleDeveloper, api.MonitoringStatusHandler(dbConn != nil)))
	// ext_authz Envoy для /grafana (deploy/observability/envoy.yaml): Envoy дописывает к
	// префиксу исходный путь. Без CORS: preflight не должен проходить без роли.
	mux.HandleFunc("/api/internal/grafana-auth/", authn(api.GrafanaAuthHandler()))
	if jobManager != nil {
		mux.HandleFunc("/api/admin/jobs/recent", gate(auth.RoleAdmin, api.RecentJobsHandler(jobManager)))
	}

	// Анализ и диаграммы (developer+)
	mux.HandleFunc("/api/analyze", gate(auth.RoleDeveloper, api.AnalyzeHandler(router, queue, dbConn)))
	var jh *api.JobHandlers
	if jobManager != nil {
		jh = api.NewJobHandlers(jobManager)
		mux.HandleFunc("/api/analyze/stream", gate(auth.RoleDeveloper, api.EnqueueAnalysisHandler(jh)))
		mux.HandleFunc("/api/re-analyze", gate(auth.RoleDeveloper, api.EnqueueReanalyzeHandler(jh)))
		mux.HandleFunc("/api/diagram/", gate(auth.RoleDeveloper, api.EnqueueDiagramHandler(jh)))
		mux.HandleFunc("/api/jobs/", gate(auth.RoleDeveloper, api.JobHandler(jh)))
		mux.HandleFunc("/api/jobs", gate(auth.RoleDeveloper, api.JobHandler(jh)))
	} else {
		mux.HandleFunc("/api/analyze/stream", gate(auth.RoleDeveloper, api.StreamAnalyzeHandler(router, queue, dbConn)))
		mux.HandleFunc("/api/re-analyze", gate(auth.RoleDeveloper, api.ReAnalyzeHandler(router, queue, dbConn)))
		mux.HandleFunc("/api/diagram/", gate(auth.RoleDeveloper, api.DiagramHandler(router, queue)))
	}
	mux.HandleFunc("/api/render-puml", gate(auth.RoleDeveloper, api.RenderHandler()))
	// Консистентность артефактов (метрика дрейфа): проверка + история по проекту.
	mux.HandleFunc("/api/consistency/check", gate(auth.RoleDeveloper, api.ConsistencyCheckHandler(pool)))
	mux.HandleFunc("/api/consistency/history", gate(auth.RoleDeveloper, api.ConsistencyHistoryHandler(pool)))
	mux.HandleFunc("/api/drift", gate(auth.RoleDeveloper, api.DriftHandler(pool)))
	mux.HandleFunc("/api/generation-runs", gate(auth.RoleDeveloper, api.GenerationRunsHandler(pool)))

	// Каталог нормативов: чтение — developer, изменение — developer
	mux.HandleFunc("/api/normative-tasks", gateRW(auth.RoleDeveloper, auth.RoleDeveloper, api.NormativeTasksHandler(dbConn)))
	mux.HandleFunc("/api/normative-tasks/create", gate(auth.RoleDeveloper, api.CreateNormativeTaskHandler(dbConn)))

	// Документация API (developer+)
	mux.HandleFunc("/api/openapi.yaml", gate(auth.RoleDeveloper, api.OpenAPIHandler(sfs.fs)))
	mux.HandleFunc("/api/docs", gate(auth.RoleDeveloper, api.DocsHandler()))

	if dbConn != nil {
		mux.HandleFunc("/api/friction-config", gate(auth.RoleDeveloper, api.FrictionConfigGetHandler(dbConn.Pool)))
		// developer: подбор friction-параметров — часть работы разработчика (как и ключи провайдеров).
		mux.HandleFunc("/api/friction-config/update", gate(auth.RoleDeveloper, api.FrictionConfigUpdateHandler(dbConn.Pool)))
	}

	// Файловые инструменты (admin+)
	mux.HandleFunc("/api/tools/list-dir", gate(auth.RoleAdmin, handleListDir()))
	mux.HandleFunc("/api/tools/read-file", gate(auth.RoleAdmin, handleReadFile()))
	mux.HandleFunc("/api/tools/grep-search", gate(auth.RoleAdmin, handleGrepSearch()))
	mux.HandleFunc("/api/tools/write-file", gate(auth.RoleAdmin, handleWriteFile()))
	mux.HandleFunc("/api/tools/create-dir", gate(auth.RoleAdmin, handleCreateDir()))
	mux.HandleFunc("/api/tools/rename", gate(auth.RoleAdmin, handleRename()))
	mux.HandleFunc("/api/tools/delete", gate(auth.RoleAdmin, handleDelete()))

	// FCC-совместимый API: чат — developer (общий openrouter доступен всем ролям), чтение — developer, управление — admin.
	mux.HandleFunc("/api/fcc/v1/messages", gate(auth.RoleDeveloper, ai.AnthropicHandler(ai.AnthropicDeps{
		MR:         mr,
		Store:      providers,
		MCPHost:    mcpHost,
		Agent:      agentClient,
		SkillStore: skillStore,
		ClaudeDir:  claudeDir,
		Pool:       pool,
		Vault:      vlt,
		Routing:    router.TaskRouting(),
	})))
	mux.HandleFunc("/api/fcc/v1/messages/count_tokens", gate(auth.RoleDeveloper, ai.AnthropicTokenCountHandler()))
	mux.HandleFunc("/api/fcc/v1/models", gate(auth.RoleDeveloper, ai.AnthropicModelsHandler(providers, vlt)))
	mux.HandleFunc("/api/fcc/health", gate(auth.RoleDeveloper, api.JSONHandler(map[string]string{"status": "healthy"})))
	mux.HandleFunc("/api/ai/status", gate(auth.RoleDeveloper, api.AIStatusHandler(router)))
	// Настройка Skills, MCP и провайдеров — административная функция. Чтение
	// остаётся доступно рабочим экранам чата и выбору уже назначенной модели.
	mux.HandleFunc("/api/fcc/skills", gateRW(auth.RoleDeveloper, auth.RoleAdmin, api.SkillsHandler(skillStore, mcpHost)))
	mux.HandleFunc("/api/fcc/skills/", gateRW(auth.RoleDeveloper, auth.RoleAdmin, api.SkillsItemHandler(skillStore)))
	mux.HandleFunc("/api/fcc/providers", gateRW(auth.RoleDeveloper, auth.RoleAdmin, api.ProvidersHandler(providers, router, vlt)))
	mux.HandleFunc("/api/admin/status/providers", gate(auth.RoleAdmin, api.ProviderStatusHandler(providers, router, vlt)))
	mux.HandleFunc("/api/fcc/providers/", gateRW(auth.RoleDeveloper, auth.RoleAdmin, api.ProvidersItemHandler(providers, router, vlt)))
	mux.HandleFunc("/api/fcc/providers/{name}/test", gateRW(auth.RoleDeveloper, auth.RoleAdmin, api.ProviderTestHandler(providers, router, vlt)))
	mux.HandleFunc("/api/vault/keys", gate(auth.RoleDeveloper, api.VaultKeysHandler(vlt)))
	mux.HandleFunc("/api/vault/keys/", gate(auth.RoleDeveloper, api.VaultKeyItemHandler(vlt)))
	mux.HandleFunc("/api/admin/vault", gate(auth.RoleAdmin, api.AdminVaultListHandler(vlt)))
	// Администрирование → «Модели для задач»: ключ и модель по группам задач (ADR-036).
	modelRouting := api.ModelRoutingHandler(router.TaskRouting(), providers, vlt)
	mux.HandleFunc("/api/admin/model-routing", gate(auth.RoleAdmin, modelRouting))
	mux.HandleFunc("/api/admin/model-routing/", gate(auth.RoleAdmin, modelRouting))
	// Обратная связь (ADR-047): отправить — любой пользователь, разбор — admin.
	mux.HandleFunc("/api/feedback", gate(auth.RoleDeveloper, api.FeedbackSubmitHandler(pool)))
	adminFeedback := api.AdminFeedbackHandler(pool)
	mux.HandleFunc("/api/admin/feedback", gate(auth.RoleAdmin, adminFeedback))
	mux.HandleFunc("/api/admin/feedback/", gate(auth.RoleAdmin, adminFeedback))
	// Пресеты моделей для запуска анализа (ADR-046): чтение — developer+,
	// назначение — admin.
	analysisPresets := api.AnalysisPresetsHandler(pool, providers)
	mux.HandleFunc("/api/analysis-presets", gateRW(auth.RoleDeveloper, auth.RoleAdmin, analysisPresets))
	mux.HandleFunc("/api/analysis-presets/", gateRW(auth.RoleDeveloper, auth.RoleAdmin, analysisPresets))
	mux.HandleFunc("/api/admin/vault/", gate(auth.RoleAdmin, api.AdminVaultItemHandler(vlt, providers, router)))
	mux.HandleFunc("/api/vault/share", gateRW(auth.RoleDeveloper, auth.RoleAdmin, api.VaultShareHandler(vlt)))
	mux.HandleFunc("/api/vault/unshare", gateRW(auth.RoleDeveloper, auth.RoleAdmin, api.VaultUnshareHandler(vlt)))
	// Список общих (shared) моделей виден и developer'у (только чтение: в «Мои
	// ключи» девелопер видит общие модели списком внизу блока). Мутации
	// (share/unshare) остаются за admin — см. строки ниже.
	mux.HandleFunc("/api/vault/shared/list", gateRW(auth.RoleDeveloper, auth.RoleAdmin, api.VaultSharedListHandler(vlt)))
	mux.HandleFunc("/api/vault/default", gateRW(auth.RoleDeveloper, auth.RoleAdmin, api.VaultUserDefaultHandler(vlt)))
	mux.HandleFunc("/api/admin/vault/default", gate(auth.RoleAdmin, api.AdminVaultSystemDefaultHandler(vlt)))
	mux.HandleFunc("/api/fcc/mcp", gateRW(auth.RoleDeveloper, auth.RoleAdmin, api.MCPHandler(skillsDir)))
	mux.HandleFunc("/api/fcc/mcp/", gateRW(auth.RoleDeveloper, auth.RoleAdmin, api.MCPItemHandler(skillsDir)))

	if dbConn != nil {
		gpuCalcHandler := gpucalc.NewHandler(dbConn.Pool)
		gpuMin := func(r *http.Request) auth.Role {
			switch r.URL.Path {
			case "/api/gpu-calc/calculate", "/api/gpu-calc/hf-import":
				return auth.RoleDeveloper
			}
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				return auth.RoleDeveloper
			}
			return auth.RoleDeveloper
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
		mux.HandleFunc("/api/projects", gateRW(auth.RoleDeveloper, auth.RoleDeveloper, ph.ServeHTTP))
		// MCP-сервер для агента Hermes (ADR-030): свой Bearer-токен, не пользовательская авторизация.
		mux.Handle("/mcp", (&api.ArcspaceMCP{Pool: dbConn.Pool, Jobs: jobManager, Token: api.MCPTokenFromEnv()}).Handler())
		// Модель для Hermes — через ArcSpace с глобальным ключом OpenRouter (ADR-034).
		hermesLLM := func(ctx context.Context) api.HermesUpstream {
			return hermesUpstream(ctx, router.TaskRouting(), providers, vlt)
		}
		mux.Handle(api.HermesLLMPrefix+"/", (&api.HermesLLMProxy{Token: api.MCPTokenFromEnv(), Upstream: hermesLLM}).Handler())
		diagramsLLM := &api.HermesLLMProxy{
			Token: strings.TrimSpace(os.Getenv("DIAGRAMS_LLM_TOKEN")),
			Upstream: func(ctx context.Context) api.HermesUpstream {
				return diagramUpstream(ctx, router.TaskRouting(), providers, vlt)
			},
		}
		diagramsLLM.RegisterDiagrams(mux)
		// Модель группы «Hermes» (администрирование) — в задачах Hermes и в сведениях о WBS.
		api.SetHermesModelResolver(func(ctx context.Context) string { return hermesLLM(ctx).Model })
		// Калибровка Hermes по экспертным оценкам «Доли» (ADR-031) и руководство
		// по оценке (ADR-032) — административный инструмент.
		calib := &api.CalibrationHandler{Pool: dbConn.Pool, Jobs: jobManager}
		mux.HandleFunc("/api/calibration/runs", gate(auth.RoleAdmin, calib.ServeHTTP))
		mux.HandleFunc("/api/calibration/runs/", gate(auth.RoleAdmin, calib.ServeHTTP))
		mux.HandleFunc("/api/calibration/proposals/", gate(auth.RoleAdmin, calib.ServeHTTP))
		guide := &api.EstimationGuideHandler{Pool: dbConn.Pool}
		mux.HandleFunc("/api/estimation-guide", gate(auth.RoleDeveloper, guide.ServeHTTP))
		mux.HandleFunc("/api/estimation-guide/", gate(auth.RoleDeveloper, guide.ServeHTTP))
		mux.HandleFunc("/api/projects/", gateRW(auth.RoleDeveloper, auth.RoleDeveloper, ph.ServeHTTP))
		// Личный кабинет → «Рантайм Hermes»: своя подписка Claude/Codex (ADR-045).
		mux.HandleFunc("/api/me/hermes-runtime", gate(auth.RoleDeveloper, api.HermesRuntimeHandler(dbConn.Pool)))
		mux.HandleFunc("/api/me/hermes-runtime/", gate(auth.RoleDeveloper, api.HermesRuntimeHandler(dbConn.Pool)))
		// Старый endpoint общего тура оставлен для уже загруженных клиентов;
		// новый хранит общий тур и обучение по разделам (ADR-049).
		mux.HandleFunc("/api/me/onboarding", gate(auth.RoleDeveloper, api.OnboardingHandler(dbConn.Pool)))
		mux.HandleFunc("/api/me/tours", gate(auth.RoleDeveloper, api.ToursHandler(dbConn.Pool)))
		// PRD из Сирин (SalesWiki): список, импорт для анализа, новая версия в проекте (ADR-035).
		mux.HandleFunc("/api/sirin", gate(auth.RoleDeveloper, api.SirinHandler(dbConn.Pool)))
		mux.HandleFunc("/api/sirin/", gate(auth.RoleDeveloper, api.SirinHandler(dbConn.Pool)))

		mux.HandleFunc("/api/agent/sessions", gate(auth.RoleDeveloper, api.AgentSessionHandler(agentClient)))
		mux.HandleFunc("/api/agent/sessions/", gate(auth.RoleDeveloper, api.AgentSessionHandler(agentClient)))
	}

	mux.HandleFunc("/api/agent/claude-md", gateRW(auth.RoleDeveloper, auth.RoleDeveloper, api.ClaudeMdHandler(claudeDir)))
	mux.HandleFunc("/api/agent/claude-md/", gateRW(auth.RoleDeveloper, auth.RoleDeveloper, api.ClaudeMdHandler(claudeDir)))

	mux.Handle("/", spaCacheHandler(sfs.sub))
}

// spaCacheHandler отдаёт встроенный фронтенд с корректным кэшированием и
// SPA-fallback. Хэшированные ассеты в /assets/ кэшируются на год (immutable),
// index.html и клиентские маршруты всегда ревалидируются. Клиентские маршруты
// (/p/:id, /projects и т.п.) не существуют как файлы — при прямом заходе или
// обновлении страницы отдаём index.html, чтобы роутер отрисовал нужный экран
// (иначе deep link и шаринг ссылок на проект возвращали бы 404).
func spaCacheHandler(sub fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		// API-пути обслуживаются более специфичными паттернами mux; неизвестный
		// /api/* не подменяем на HTML — пусть файлсервер вернёт 404.
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && !strings.HasPrefix(r.URL.Path, "/api/") {
			name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
			if name == "" {
				name = "index.html"
			}
			if _, err := fs.Stat(sub, name); err != nil {
				r = r.Clone(r.Context())
				r.URL.Path = "/"
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		fileServer.ServeHTTP(w, r)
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
