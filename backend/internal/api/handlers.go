package api

// handlers.go is intentionally empty — handlers are split into domain files:
//   handlers_health.go          — CORS, health, status, openapi, docs
//   handlers_analysis_analyze.go — analyze endpoint
//   handlers_analysis_diagram.go — diagram generation
//   handlers_analysis_enrich.go  — enrichment
//   handlers_analysis_helpers.go — shared helpers
//   handlers_analysis_reanalyze.go — re-analyze
//   handlers_analysis_stream.go  — SSE stream
//   handlers_norms.go            — normative tasks
//   handlers_fcc.go              — skills, providers
//   handlers_sessions.go         — agent sessions
//   handlers_friction.go         — friction matrix
//   handlers_render.go           — PlantUML render
//   handlers_wbs_crud.go         — WBS CRUD (V1)
//   handlers_wbs_crud_v2.go      — WBS CRUD (V2)
//   handlers_wbs_enrich.go       — WBS AI enrichment
