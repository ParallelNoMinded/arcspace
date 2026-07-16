package main

import (
	"embed"
	"io/fs"
	"net/http"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/api"
	"arcspace/backend/internal/config"
	dbLib "arcspace/backend/internal/db"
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
	dbConn *dbLib.Client,
	skillStore *mcp.SkillStore,
	mcpHost *mcp.MCPHost,
	providers *mcp.ProviderStore,
	mr *ai.ModelRouter,
	sfs staticFS,
) {
	cors := api.CORS

	mux.HandleFunc("/api/health", cors(cfg.CORSOrigin, api.HealthHandler()))
	mux.HandleFunc("/api/ai/status", cors(cfg.CORSOrigin, api.AIStatusHandler(router)))
	mux.HandleFunc("/api/render-d2", cors(cfg.CORSOrigin, api.RenderHandler()))
	mux.HandleFunc("/api/analyze", cors(cfg.CORSOrigin, api.AnalyzeHandler(router, queue, dbConn)))
	mux.HandleFunc("/api/re-analyze", cors(cfg.CORSOrigin, api.ReAnalyzeHandler(router, queue, dbConn)))

	mux.HandleFunc("/api/diagram/", cors(cfg.CORSOrigin, api.DiagramHandler(router, queue)))
	mux.HandleFunc("/api/bdd/evaluate", cors(cfg.CORSOrigin, api.BDDHandler(router, queue)))
	mux.HandleFunc("/api/normative-tasks", cors(cfg.CORSOrigin, api.NormativeTasksHandler()))
	mux.HandleFunc("/api/normative-tasks/create", cors(cfg.CORSOrigin, api.CreateNormativeTaskHandler(dbConn)))
	mux.HandleFunc("/api/openapi.yaml", cors(cfg.CORSOrigin, api.OpenAPIHandler(sfs.fs)))
	mux.HandleFunc("/api/docs", cors(cfg.CORSOrigin, api.DocsHandler()))

	mux.HandleFunc("/api/fcc/v1/messages", cors(cfg.CORSOrigin, ai.AnthropicHandler(mr, providers, mcpHost)))
	mux.HandleFunc("/api/fcc/v1/messages/count_tokens", cors(cfg.CORSOrigin, ai.AnthropicTokenCountHandler()))
	mux.HandleFunc("/api/fcc/v1/models", cors(cfg.CORSOrigin, ai.AnthropicModelsHandler()))
	mux.HandleFunc("/api/fcc/health", cors(cfg.CORSOrigin, api.JSONHandler(map[string]string{"status": "healthy"})))
	mux.HandleFunc("/api/fcc/skills", cors(cfg.CORSOrigin, api.SkillsHandler(skillStore, mcpHost)))
	mux.HandleFunc("/api/fcc/providers", cors(cfg.CORSOrigin, api.ProvidersHandler(providers)))
	mux.HandleFunc("/api/fcc/providers/", cors(cfg.CORSOrigin, api.ProvidersItemHandler(providers)))

	if dbConn != nil {
		agentClient := dbLib.NewAgentClient(dbConn.Pool)
		mux.HandleFunc("/api/agent/sessions", cors(cfg.CORSOrigin, api.AgentSessionHandler(agentClient)))
		mux.HandleFunc("/api/agent/sessions/", cors(cfg.CORSOrigin, api.AgentSessionHandler(agentClient)))
	}

	mux.Handle("/", http.FileServer(http.FS(sfs.sub)))
}
