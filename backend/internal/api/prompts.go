package api

import (
	"encoding/json"
	"errors"
)

func ValidateAIResponse(raw string) (*AnalysisResponse, error) {
	cleaned := cleanAIJSON(raw)

	var resp AnalysisResponse
	if err := json.Unmarshal([]byte(cleaned), &resp); err != nil {
		return nil, errors.New("invalid AI JSON: " + err.Error())
	}
	if resp.PumlCode == "" && resp.C1Context == nil && resp.C2Containers == nil {
		return nil, errors.New("AI response missing pumlCode or C4 diagrams")
	}
	if resp.AnalysisSummary == "" {
		resp.AnalysisSummary = "Analysis complete."
	}
	return &resp, nil
}

func DefaultAnalysis() *AnalysisResponse {
	return &AnalysisResponse{
		Thoughts: []string{"Loading reference architecture...", "AI module not configured. Add keys in Supabase Vault or ANTHROPIC_API_KEY in .env"},
		Risks:            []RiskItem{},
		UnrecognizedTech: []string{},
		RecipeSteps:      []string{},
		BDDScenario:      "",
		PumlCode: `@startuml
!include <C4/C4_Container>
LAYOUT_TOP_DOWN()

System_Boundary(platform, "ArcSpace Platform") {
    Container(api_gw, "API Gateway", "Kong", "Routes requests, enforces auth")
    Container(auth_svc, "Auth Service", "JWT / Go", "Session and token management")
    Container(core, "Core Engine", "Go", "Business logic and orchestration")
    Container(rag, "RAG Orchestrator", "Python / LangChain", "Retrieval-augmented generation")
    ContainerDb(vector_db, "Vector DB", "pgvector / PostgreSQL", "Semantic search storage")
}

Person(user, "System User", "Interacts with the platform")

Rel(user, api_gw, "HTTPS Request")
Rel(api_gw, auth_svc, "Validate Session")
Rel(api_gw, core, "Proxy Route")
Rel(core, rag, "Retrieve context")
Rel(rag, vector_db, "Semantic Search")
SHOW_LEGEND()
@enduml
`,
		AnalysisSummary: "AI module not configured. Add API keys in Supabase Vault (GROQ_API_KEY, OPENROUTER_API_KEY, GOOGLE_GENERATIVE_AI_API_KEY) or set ANTHROPIC_API_KEY in .env. A reference ArcSpace architecture is displayed.",
		PresentationSlides: []Slide{
			{Title: "ArcSpace Architecture", Points: []string{
				"SEC-OP security reference scheme",
				"pgvector integration for semantic search",
				"JWT authentication via API Gateway",
			}},
			{Title: "Cost Efficiency", Points: []string{
				"60-80% TTM reduction via Vibecoding",
				"AI-generated architecture diagrams",
				"Automated WBS effort estimation",
			}},
		},
	}
}

// prompt preserves backward compatibility and returns the monolith prompt.
// New code should use BuildPrompt from prompt_types.go.
func prompt(s string) string {
	return `You are GLM-5.2, running in "Max-Effort System Architect" mode [Strict Production / Consistency-focused].

User requirements: "` + s + `"

Based on the requirements, design the architecture in PlantUML C4.

CRITICAL LAYOUT: LAYOUT_TOP_DOWN() — vertical stacking, NOT horizontal.

Each logical layer is a System_Boundary() or Deployment_Node() with elements inside.
All relationships use Rel() with protocol string.

Use normative catalog identifiers (SEC-OP, RAG-OP, MON-OP, BKP-OP, K8S-, DB-ST-, CICD-OP, NET-GW, KF-REG, PG-INFRA, PG-MIGR, PG-VEC, ETL- etc.) where applicable.

Return ONLY valid JSON without markdown fences or explanations:
{
  "thoughts": ["4 thoughts about the analysis"],
  "pumlCode": "PlantUML C4 diagram code (@startuml..@enduml)",
  "analysisSummary": "Brief architecture description",
  "presentationSlides": [
    {"title": "Slide title", "points": ["point1", "point2", "point3"]}
  ],
  "risks": [
    {"id": "RISK-001", "title": "Technology name", "description": "Risk description", "source": "From which PRD requirement", "status": "pending"}
  ],
  "unrecognizedTech": ["Technology1", "Technology2"],
  "recipeSteps": ["Step 1: ...", "Step 2: ...", "Step 3: ..."],
  "bddScenario": "Scenario: Title\nGiven precondition\nWhen action\nThen result"
}

PlantUML C4 syntax rules:
- @startuml / @enduml wrapping
- !include <C4/C4_Container> (or Context/Component/Deployment)
- LAYOUT_TOP_DOWN() for vertical layout
- Person(), System(), System_Ext(), Container(), ContainerDb(), ContainerQueue()
- System_Boundary() for grouping
- Rel(from, to, "description", "protocol")
- SHOW_LEGEND() at end
- PROHIBITED: D2 syntax (shape:, |md, direction: right), Mermaid syntax (graph, subgraph)

Additionally:
- Identify technologies and components NOT in the normative catalog
- For each such technology, return a risk object in the "risks" array
- Return an "unrecognizedTech" array with uncovered technology names

` + buildBestPracticesBlock(PTC2Containers)
}
