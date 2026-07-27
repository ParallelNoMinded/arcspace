package main

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/config"
	"arcspace/backend/internal/db"
	"arcspace/backend/internal/mcp"
)

type Server struct {
	cfg        *config.Config
	dbConn     *db.Client
	router     *ai.Router
	queue      *ai.RequestQueue
	mcpHost    *mcp.MCPHost
	providers  *mcp.ProviderStore
	skillStore *mcp.SkillStore
	mr         *ai.ModelRouter
	sfs        staticFS
	httpSrv    *http.Server
}

func NewServer() (*Server, error) {
	cfg := config.Load()
	ctx := context.Background()

	dbConn, err := db.NewClient(ctx)
	if err != nil {
		slog.Warn("supabase offline", "error", err)
	} else {
		slog.Info("supabase connected")
	}

	if dbConn != nil {
		if vaultCreds, fetchErr := db.FetchAICredentials(dbConn.Pool); fetchErr == nil {
			if vaultCreds.GroqAPIKey != "" {
				os.Setenv("GROQ_API_KEY", vaultCreds.GroqAPIKey)
			}
			if vaultCreds.OpenRouterKey != "" {
				os.Setenv("OPENROUTER_API_KEY", vaultCreds.OpenRouterKey)
			}
			slog.Info("vault keys merged into env")
		} else {
			slog.Warn("vault offline, using env keys")
		}
	}

	skillsDir := "skills"
	if _, err := os.Stat(skillsDir); os.IsNotExist(err) {
		skillsDir = "../skills"
	}
	if _, err := os.Stat(skillsDir); os.IsNotExist(err) {
		skillsDir = "/skills"
	}

	providers := mcp.LoadProviders(skillsDir)
	router := ai.NewRouter(providers)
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

	go startBackgroundHealthChecks(ctx, router)

	distFS, err := fs.Sub(embedded, "dist")
	if err != nil {
		return nil, err
	}

	mr := ai.NewModelRouter(
		cfg.FCCModelDefault, cfg.FCCModelOpus,
		cfg.FCCModelSonnet, cfg.FCCModelHaiku,
	)

	return &Server{
		cfg:        cfg,
		dbConn:     dbConn,
		router:     router,
		queue:      queue,
		mcpHost:    mcpHost,
		providers:  providers,
		skillStore: skillStore,
		mr:         mr,
		sfs:        staticFS{fs: embedded, sub: distFS},
	}, nil
}

func (s *Server) Start() {
	mux := http.NewServeMux()

	registerRoutes(mux, s.cfg, s.router, s.queue, s.dbConn,
		s.skillStore, s.mcpHost, s.providers, s.mr, s.sfs)

	s.httpSrv = &http.Server{
		Addr:         ":" + s.cfg.ServerPort,
		Handler:      mux,
		ReadTimeout:  0,
		WriteTimeout: 1800 * time.Second,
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

func startBackgroundHealthChecks(ctx context.Context, router *ai.Router) {
	for _, providerName := range router.ListProviders() {
		p, _ := router.GetProvider(providerName)
		if p.IsConfigured() {
			timeout := ai.HealthCheckQuickTimeout
			if ai.SlowHealthProviders[providerName] {
				timeout = ai.HealthCheckSlowTimeout
			}
			testCtx, cancel := context.WithTimeout(ctx, timeout)
			_, err := p.Complete(testCtx, ai.CompletionRequest{
				Messages:    []ai.Message{{Role: "user", Content: "test"}},
				Temperature: ai.HealthCheckTemperature,
				MaxTokens:   ai.HealthCheckMaxTokens,
			})
			cancel()
			if err != nil {
				slog.Warn("health check failed", "provider", providerName, "error", err)
				router.MarkHealthy(providerName, false)
			} else {
				slog.Info("health check ok", "provider", providerName)
				router.MarkHealthy(providerName, true)
			}
		}
	}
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
	registerProjectBuiltins(mcpHost, dbConn)
	return mcpHost
}
