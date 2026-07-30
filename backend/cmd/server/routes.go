package main

import (
	"embed"
	"io/fs"
	"net/http"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/api"
	"arcspace/backend/internal/config"
	"arcspace/backend/internal/db"
	"arcspace/backend/internal/gpucalc"
	"arcspace/backend/internal/mcp"
)

type staticFS struct {
	fs  embed.FS
	sub fs.FS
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
) {
	cors := api.CORS

	mux.HandleFunc("/api/health", cors(cfg.CORSOrigin, api.HealthHandler(dbConn)))
	mux.HandleFunc("/api/ai/status", cors(cfg.CORSOrigin, api.AIStatusHandler(router)))
	mux.HandleFunc("/api/render-puml", cors(cfg.CORSOrigin, api.RenderHandler()))
	mux.HandleFunc("/api/analyze", cors(cfg.CORSOrigin, api.AnalyzeHandler(router, queue, dbConn)))
	mux.HandleFunc("/api/analyze/stream", cors(cfg.CORSOrigin, api.StreamAnalyzeHandler(router, queue, dbConn)))
	mux.HandleFunc("/api/re-analyze", cors(cfg.CORSOrigin, api.ReAnalyzeHandler(router, queue, dbConn)))

	mux.HandleFunc("/api/diagram/", cors(cfg.CORSOrigin, api.DiagramHandler(router, queue)))
	mux.HandleFunc("/api/bdd/evaluate", cors(cfg.CORSOrigin, api.BDDHandler(router, queue)))
	mux.HandleFunc("/api/normative-tasks", cors(cfg.CORSOrigin, api.NormativeTasksHandler()))
	mux.HandleFunc("/api/normative-tasks/create", cors(cfg.CORSOrigin, api.CreateNormativeTaskHandler(dbConn)))
	mux.HandleFunc("/api/openapi.yaml", cors(cfg.CORSOrigin, api.OpenAPIHandler(sfs.fs)))
	mux.HandleFunc("/api/docs", cors(cfg.CORSOrigin, api.DocsHandler()))

	if dbConn != nil {
		mux.HandleFunc("/api/friction-config", cors(cfg.CORSOrigin, api.FrictionConfigGetHandler(dbConn.Pool)))
		mux.HandleFunc("/api/friction-config/update", cors(cfg.CORSOrigin, api.FrictionConfigUpdateHandler(dbConn.Pool)))
	}

	mux.HandleFunc("/api/tools/list-dir", cors(cfg.CORSOrigin, handleListDir()))
	mux.HandleFunc("/api/tools/read-file", cors(cfg.CORSOrigin, handleReadFile()))
	mux.HandleFunc("/api/tools/grep-search", cors(cfg.CORSOrigin, handleGrepSearch()))
	mux.HandleFunc("/api/tools/write-file", cors(cfg.CORSOrigin, handleWriteFile()))
	mux.HandleFunc("/api/tools/create-dir", cors(cfg.CORSOrigin, handleCreateDir()))
	mux.HandleFunc("/api/tools/rename", cors(cfg.CORSOrigin, handleRename()))
	mux.HandleFunc("/api/tools/delete", cors(cfg.CORSOrigin, handleDelete()))

	mux.HandleFunc("/api/fcc/v1/messages", cors(cfg.CORSOrigin, ai.AnthropicHandler(mr, providers, mcpHost)))
	mux.HandleFunc("/api/fcc/v1/messages/count_tokens", cors(cfg.CORSOrigin, ai.AnthropicTokenCountHandler()))
	mux.HandleFunc("/api/fcc/v1/models", cors(cfg.CORSOrigin, ai.AnthropicModelsHandler(providers)))
	mux.HandleFunc("/api/fcc/health", cors(cfg.CORSOrigin, api.JSONHandler(map[string]string{"status": "healthy"})))
	mux.HandleFunc("/api/fcc/skills", cors(cfg.CORSOrigin, api.SkillsHandler(skillStore, mcpHost)))
	mux.HandleFunc("/api/fcc/skills/", cors(cfg.CORSOrigin, api.SkillsItemHandler(skillStore)))
	mux.HandleFunc("/api/fcc/providers", cors(cfg.CORSOrigin, api.ProvidersHandler(providers, router)))
	mux.HandleFunc("/api/fcc/providers/", cors(cfg.CORSOrigin, api.ProvidersItemHandler(providers, router)))
	mux.HandleFunc("/api/fcc/mcp", cors(cfg.CORSOrigin, api.MCPHandler(skillsDir)))
	mux.HandleFunc("/api/fcc/mcp/", cors(cfg.CORSOrigin, api.MCPItemHandler(skillsDir)))

	if dbConn != nil {
		gpuCalcHandler := gpucalc.NewHandler(dbConn.Pool)
		gpucalc.RegisterRoutes(mux, api.CORS, cfg.CORSOrigin, gpuCalcHandler)

		agentClient := db.NewAgentClient(dbConn.Pool)
		mux.HandleFunc("/api/agent/sessions", cors(cfg.CORSOrigin, api.AgentSessionHandler(agentClient)))
		mux.HandleFunc("/api/agent/sessions/", cors(cfg.CORSOrigin, api.AgentSessionHandler(agentClient)))

		ph := &api.ProjectHandler{
			Pool:             dbConn.Pool,
			Router:           router,
			Queue:            queue,
			EstimatorBaseURL: cfg.EstimatorBaseURL,
			EstimatorAPIKey:  cfg.EstimatorAPIKey,
		}
		mux.HandleFunc("/api/projects", cors(cfg.CORSOrigin, ph.ServeHTTP))
		mux.HandleFunc("/api/projects/", cors(cfg.CORSOrigin, ph.ServeHTTP))
	}

	mux.Handle("/", http.FileServer(http.FS(sfs.sub)))
}
