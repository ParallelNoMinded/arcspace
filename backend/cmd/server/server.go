package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/alerting"
	alertstore "arcspace/backend/internal/alerting/pgstore"
	"arcspace/backend/internal/api"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/config"
	"arcspace/backend/internal/db"
	"arcspace/backend/internal/jobs"
	"arcspace/backend/internal/llmlog"
	llmlogstore "arcspace/backend/internal/llmlog/pgstore"
	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/observability"
	"arcspace/backend/internal/promptcore"
	"arcspace/backend/internal/vault"
)

type Server struct {
	cfg        *config.Config
	dbConn     *db.Client
	router     *ai.Router
	queue      *ai.RequestQueue
	jobManager *jobs.Manager
	mcpHost    *mcp.MCPHost
	providers  *mcp.ProviderStore
	skillStore *mcp.SkillStore
	mr         *ai.ModelRouter
	sfs        staticFS
	httpSrv    *http.Server
	metricsSrv *http.Server
	skillsDir  string
	authStore  *auth.Store
	vault      *vault.Vault
	// Журнал LLM-вызовов и алерты (nil без БД).
	llmLog *llmlogstore.Store
	alerts alerting.Store
	// stopLLMLog — остановить запись журнала и дождаться сброса буфера в БД.
	stopLLMLog func()

	// healthFailures — счётчик последовательных неудач health-check по провайдеру,
	// чтобы транзиентный сбой не выключал провайдера навсегда.
	healthFailures map[string]int
}

func NewServer() (*Server, error) {
	cfg := config.Load()

	authMode := auth.Mode(cfg.AuthMode)
	if !authMode.Valid() {
		return nil, fmt.Errorf("AUTH_MODE must be \"oidc\" or \"dev\" (got %q)", cfg.AuthMode)
	}

	ctx := context.Background()

	dbConn, err := db.NewClient(ctx)
	if err != nil {
		slog.Warn("PostgreSQL offline", "error", err)
	} else {
		slog.Info("PostgreSQL connected")
	}

	authStore := auth.NewStore(nil, cfg.AdminEmails)
	if dbConn != nil {
		authStore = auth.NewStore(dbConn.Pool, cfg.AdminEmails)
		authStore.Bootstrap(ctx)
	}
	slog.Info("auth mode", "mode", authMode, "admins", len(cfg.AdminEmails))

	skillsDir := "skills"
	if _, err := os.Stat(skillsDir); os.IsNotExist(err) {
		skillsDir = "../skills"
	}
	if _, err := os.Stat(skillsDir); os.IsNotExist(err) {
		skillsDir = "/skills"
	}

	providers := mcp.LoadProviders(skillsDir)

	// Vault per-user ключей: инициализируем сразу после БД. С миграцией 028
	// ключи больше не воскрешаются из env: глобальные записи (owner='')
	// переносятся в личные админа и оживают только через UI/API. ENV остаётся
	// серверным дефолтом исключительно для CLI/headless-агентов.
	var vlt *vault.Vault
	if dbConn != nil {
		vlt = vault.Load(dbConn.Pool)
	} else {
		vlt = vault.Load(nil)
	}

	router := ai.NewRouter(providers)
	// Восстанавливаем ключи в памяти: файл стора их не хранит, без этого
	// после каждого рестарта карточки «нет ключа» и мёртвый анализ.
	vaultN, envN := router.HydrateKeys(ctx, vlt)
	slog.Info("AI providers hydrated", "providers", router.ListProviders(), "vaultKeys", vaultN, "envKeys", envN)
	queue := ai.NewRequestQueueFromEnv()
	slog.Info("AI providers", "providers", router.ListProviders())
	slog.Info("request queue", "concurrency", queue.Cap())

	skillStore, err := mcp.LoadSkills(skillsDir)
	if err != nil {
		slog.Warn("skills load", "error", err)
		skillStore = mcp.EmptySkillStore()
	} else {
		slog.Info("skills loaded", "count", len(skillStore.Skills))
	}

	mcpHost := registerBuiltinTools(skillStore, dbConn)
	if err := mcpHost.StartAll(ctx); err != nil {
		slog.Warn("mcp host start", "error", err)
	}

	userMCPServersPath := filepath.Join(skillsDir, "user-mcp.json")
	if data, readErr := os.ReadFile(userMCPServersPath); readErr == nil {
		var userEntries []struct {
			Name    string `json:"name"`
			Enabled bool   `json:"enabled"`
			Config  *struct {
				Command string            `json:"command"`
				Args    []string          `json:"args"`
				Env     map[string]string `json:"env"`
			} `json:"config,omitempty"`
		}
		if parseErr := json.Unmarshal(data, &userEntries); parseErr == nil {
			for _, e := range userEntries {
				if e.Config == nil || e.Config.Command == "" {
					continue
				}
				if !e.Enabled {
					slog.Info("user-mcp disabled, skipping", "name", e.Name)
					continue
				}
				e := e
				go func() {
					env := e.Config.Env
					if env == nil {
						env = map[string]string{}
					}
					skill := &mcp.Skill{
						Name: e.Name,
						Config: &mcp.MCPConfig{
							Type:    "stdio",
							Command: e.Config.Command,
							Args:    e.Config.Args,
							Env:     env,
						},
					}
					startCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
					defer cancel()
					if startErr := mcpHost.StartServer(startCtx, skill); startErr != nil {
						slog.Warn("user-mcp start failed", "name", e.Name, "error", startErr)
					}
				}()
			}
		}
	}

	distFS, err := fs.Sub(embedded, "dist")
	if err != nil {
		return nil, err
	}

	mr := ai.NewModelRouter(
		cfg.FCCModelDefault, cfg.FCCModelOpus,
		cfg.FCCModelSonnet, cfg.FCCModelHaiku,
	)

	// Строгий выбор провайдера для анализа/jobs (AI_PROVIDER_STRICT=true):
	// сбой выбранного возвращается вызывающему вместо автоперебора остальных.
	defaultProvider := ""
	if parts := strings.SplitN(cfg.FCCModelDefault, "/", 2); len(parts) > 0 {
		defaultProvider = parts[0]
	}
	router.Configure(cfg.ProviderStrict, defaultProvider)
	// Ключи и модели по группам задач — из администрирования (ADR-036).
	if dbConn != nil {
		router.SetTaskRouting(ai.NewTaskRouting(dbConn.Pool, providers, vlt))
		// Кэш ответов LLM для генерации артефактов (ADR-042).
		api.SetGenerationCache(dbConn.Pool)
	}

	// Очередь AI-заданий (jobs): воркеры фоново выполняют analyze/reanalyze/
	// diagram/WBS, авто-сохраняют результат в saved_projects.
	var jobManager *jobs.Manager
	if dbConn != nil {
		jobStore := jobs.NewPgStore(dbConn.Pool)
		processorSet := &api.JobProcessorSet{
			Router: router,
			Queue:  queue,
			DB:     dbConn,
			Pool:   dbConn.Pool,
			Vault:  vlt,
		}
		processors := processorSet.Processors()
		jobManager = jobs.NewManager(jobStore, processors,
			jobs.WithMaxJobDuration(time.Duration(cfg.GetIntEnv("AI_JOB_MAX_DURATION", 600))*time.Second),
			// Генерация WBS агентом Hermes идёт десятки минут (ADR-030).
			jobs.WithJobTypeMaxDuration(jobs.JobWBSHermes, api.HermesJobMaxDuration()),
			jobs.WithJobTypeMaxDuration(jobs.JobHermesCalibrate, api.HermesJobMaxDuration()),
			jobs.WithJobTypeMaxDuration(jobs.JobMLDelivery, api.MLDeliveryJobMaxDuration()),
		)
		processorSet.Jobs = jobManager // цепочки job (Production: analyze → diagram_all)
		jobManager.Start(context.Background(), cfg.GetIntEnv("AI_JOB_WORKERS", 4))
		slog.Info("job queue started", "workers", cfg.GetIntEnv("AI_JOB_WORKERS", 4))
	}

	srv := &Server{
		cfg:            cfg,
		dbConn:         dbConn,
		router:         router,
		queue:          queue,
		jobManager:     jobManager,
		mcpHost:        mcpHost,
		providers:      providers,
		skillStore:     skillStore,
		mr:             mr,
		sfs:            staticFS{fs: embedded, sub: distFS},
		skillsDir:      skillsDir,
		authStore:      authStore,
		vault:          vlt,
		healthFailures: make(map[string]int),
	}

	go startBackgroundHealthChecks(ctx, srv)

	// Версия системного промпта — в LLM-спанах и журнале вызовов.
	ai.PromptVersion = promptcore.Version
	if dbConn != nil {
		srv.llmLog = llmlogstore.New(dbConn.Pool)
		llmlog.SetSink(srv.llmLog)
		logCtx, stopLog := context.WithCancel(ctx)
		logDone := make(chan struct{})
		go func() { srv.llmLog.Run(logCtx); close(logDone) }()
		srv.stopLLMLog = func() {
			stopLog()
			select {
			case <-logDone:
			case <-time.After(5 * time.Second):
			}
		}
		// Цены моделей от администратора перекрывают таблицу и AI_PRICING_JSON.
		if err := api.LoadAdminPrices(ctx, dbConn.Pool); err != nil {
			slog.Warn("model prices: load", "error", err)
		}
		srv.alerts = alertstore.New(dbConn.Pool)
		engine := alerting.NewEngine(srv.alerts, api.AlertRules(dbConn.Pool, srv.llmLog)...)
		go api.RunAlerting(ctx, engine, srv.alerts, time.Minute)
	}

	return srv, nil
}

func (s *Server) Start() {
	mux := http.NewServeMux()

	registerRoutes(mux, s.cfg, s.router, s.queue, s.dbConn,
		s.skillStore, s.mcpHost, s.providers, s.mr, s.sfs, s.skillsDir, s.authStore,
		s.jobManager, s.vault)
	if s.llmLog != nil && s.alerts != nil {
		registerMonitoringRoutes(mux, s.cfg, s.authStore, s.llmLog, s.alerts, s.dbConn.Pool)
	}

	// Observability-обёртка: трейсы (otelhttp), HTTP-метрики, X-Request-Id,
	// access-лог. В no-op режиме — только метрики и логи, поведение то же.
	var handler http.Handler = mux
	if rt := observability.Global(); rt != nil {
		handler = rt.WrapHTTP(mux)
	}

	s.httpSrv = &http.Server{
		Addr:         ":" + s.cfg.ServerPort,
		Handler:      handler,
		ReadTimeout:  0,
		WriteTimeout: 1800 * time.Second,
	}

	// Внутренний /metrics для Prometheus (не публикуется наружу).
	if rt := observability.Global(); rt != nil {
		s.metricsSrv = rt.StartMetricsServer(rt.MetricsAddr())
	}

	go func() {
		slog.Info("server starting", "port", s.cfg.ServerPort)
		if err := s.httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()
}

func (s *Server) Shutdown() {
	s.mcpHost.StopAll()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s.httpSrv.Shutdown(shutdownCtx)
	if s.stopLLMLog != nil {
		s.stopLLMLog()
	}
}

func (s *Server) Run() error {
	s.Start()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	slog.Info("shutting down")

	s.Shutdown()
	return nil
}

// startBackgroundHealthChecks периодически проверяет провайдеров и обновляет их статус,
// чтобы транзиентный сбой не выключал провайдера навсегда.
func startBackgroundHealthChecks(ctx context.Context, s *Server) {
	s.runHealthChecks(ctx)
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runHealthChecks(ctx)
		}
	}
}

// healthMaxConsecutiveFails — сколько проверок подряд должен провалить
// провайдер, чтобы быть помеченным unhealthy.
const healthMaxConsecutiveFails = 3

// runHealthChecks проверяет доступность провайдеров.
// Постоянные 4xx-ошибки (410 retirement, 451 regional block, 404 bad model)
// НЕ выключают провайдера — это конфигурация, а не транзиентный сбой.
func (s *Server) runHealthChecks(ctx context.Context) {
	for _, providerName := range s.router.ListProviders() {
		p, _ := s.router.GetProvider(providerName)
		if p == nil || !p.IsConfigured() {
			continue
		}
		timeout := ai.HealthCheckQuickTimeout
		if ai.SlowHealthProviders[providerName] {
			timeout = ai.HealthCheckSlowTimeout
		}
		testCtx, cancel := context.WithTimeout(ctx, timeout)
		// Health-пинг тоже обязан нести session для шлюзов вроде opencode.ai/zen.
		testCtx = ai.WithSessionID(testCtx, "arcspace-health")
		_, err := p.Complete(testCtx, ai.CompletionRequest{
			Messages:    []ai.Message{{Role: "user", Content: "test"}},
			Temperature: ai.HealthCheckTemperature,
			MaxTokens:   ai.HealthCheckMaxTokens,
		})
		cancel()
		if err == nil {
			s.healthFailures[providerName] = 0
			s.router.MarkHealthy(providerName, true)
			slog.Info("health check ok", "provider", providerName)
			continue
		}
		if isPermanentProviderError(err) {
			slog.Warn("health check config error (provider stays enabled)", "provider", providerName, "error", err)
			continue
		}
		s.healthFailures[providerName]++
		if s.healthFailures[providerName] >= healthMaxConsecutiveFails {
			slog.Warn("health check failed repeatedly, disabling", "provider", providerName, "fails", s.healthFailures[providerName], "error", err)
			s.router.MarkHealthy(providerName, false)
		} else {
			slog.Warn("health check failed", "provider", providerName, "fails", s.healthFailures[providerName], "error", err)
		}
	}
}

// isPermanentProviderError определяет ошибки, которые не являются транзиентным
// сбоем сервиса: 4xx от API (кроме 408/429 — перегрузка) означают постоянную
// проблему конфигурации (невалидная модель, retirement, региональный блок).
func isPermanentProviderError(err error) bool {
	msg := err.Error()
	for _, code := range []string{"400 ", "401 ", "403 ", "404 ", "410 ", "451 "} {
		if strings.Contains(msg, code) {
			return true
		}
	}
	return false
}

func registerBuiltinTools(skillStore *mcp.SkillStore, dbConn *db.Client) *mcp.MCPHost {
	mcpHost := mcp.NewMCPHost(skillStore)
	mcpHost.RegisterBuiltin("builtin", mcp.BuiltinTool{
		Tool: mcp.Tool{
			Name:        "read_file",
			Description: "Read contents of a file from the filesystem",
			InputSchema: mcp.InputSchema{
				Type: "object",
				Properties: map[string]mcp.ToolProperty{
					"path": {Type: "string", Description: "Absolute or relative path to the file"},
				},
				Required: []string{"path"},
			},
		},
		Fn: builtinReadFile,
	})
	mcpHost.RegisterBuiltin("builtin", mcp.BuiltinTool{
		Tool: mcp.Tool{
			Name:        "grep_search",
			Description: "Search file contents using a regular expression",
			InputSchema: mcp.InputSchema{
				Type: "object",
				Properties: map[string]mcp.ToolProperty{
					"pattern": {Type: "string", Description: "Regex pattern to search for"},
					"include": {Type: "string", Description: "File glob pattern (e.g. *.go)"},
				},
				Required: []string{"pattern"},
			},
		},
		Fn: builtinGrepSearch,
	})
	mcpHost.RegisterBuiltin("builtin", mcp.BuiltinTool{
		Tool: mcp.Tool{
			Name:        "list_dir",
			Description: "List files and directories in a given path",
			InputSchema: mcp.InputSchema{
				Type: "object",
				Properties: map[string]mcp.ToolProperty{
					"path": {Type: "string", Description: "Directory path to list"},
				},
				Required: []string{"path"},
			},
		},
		Fn: builtinListDir,
	})
	mcpHost.RegisterBuiltin("builtin", mcp.BuiltinTool{
		Tool: mcp.Tool{
			Name:        "write_file",
			Description: "Create or overwrite a file with content",
			InputSchema: mcp.InputSchema{
				Type: "object",
				Properties: map[string]mcp.ToolProperty{
					"path":    {Type: "string", Description: "File path to write"},
					"content": {Type: "string", Description: "File content"},
				},
				Required: []string{"path", "content"},
			},
		},
		Fn: builtinWriteFile,
	})
	mcpHost.RegisterBuiltin("builtin", mcp.BuiltinTool{
		Tool: mcp.Tool{
			Name:        "create_dir",
			Description: "Create a directory (including parent directories)",
			InputSchema: mcp.InputSchema{
				Type: "object",
				Properties: map[string]mcp.ToolProperty{
					"path": {Type: "string", Description: "Directory path to create"},
				},
				Required: []string{"path"},
			},
		},
		Fn: builtinCreateDir,
	})
	mcpHost.RegisterBuiltin("builtin", mcp.BuiltinTool{
		Tool: mcp.Tool{
			Name:        "rename",
			Description: "Rename or move a file or directory",
			InputSchema: mcp.InputSchema{
				Type: "object",
				Properties: map[string]mcp.ToolProperty{
					"from": {Type: "string", Description: "Current path"},
					"to":   {Type: "string", Description: "New path"},
				},
				Required: []string{"from", "to"},
			},
		},
		Fn: builtinRename,
	})
	mcpHost.RegisterBuiltin("builtin", mcp.BuiltinTool{
		Tool: mcp.Tool{
			Name:        "delete",
			Description: "Delete a file or directory (recursive)",
			InputSchema: mcp.InputSchema{
				Type: "object",
				Properties: map[string]mcp.ToolProperty{
					"path": {Type: "string", Description: "Path to delete"},
				},
				Required: []string{"path"},
			},
		},
		Fn: builtinDelete,
	})
	registerProjectBuiltins(mcpHost, dbConn)
	return mcpHost
}
