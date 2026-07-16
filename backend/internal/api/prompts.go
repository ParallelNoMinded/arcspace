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
	if resp.D2Code == "" && resp.C1Context == nil && resp.C2Containers == nil {
		return nil, errors.New("AI response missing d2Code or C4 diagrams")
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
		D2Code: `direction: right
user: System User {
  shape: person
}

enterprise_boundary: "ArcSpace Security Perimeter" {
  api_gateway: API Gateway {
    shape: oval
    technology: "SEC-OP-02"
  }

  auth_service: JWT Auth Service {
    technology: "SEC-OP-01"
  }

  core_backend: Core System Engine {
    technology: "SEC-OP-03"
  }

  rag_orchestrator: RAG Orchestrator {
    technology: "RAG-OP-08"
  }

  vector_db: Vector pgvector DB {
    shape: cylinder
    technology: "RAG-OP-03"
  }
}

user -> api_gateway: "HTTPS Request"
api_gateway -> auth_service: "Validate Session"
api_gateway -> core_backend: "Proxy Route"
core_backend -> rag_orchestrator: "Retrieve context"
rag_orchestrator -> vector_db: "Semantic Search"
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
	return `You are a system architect. User requirements: "` + s + `"

Based on the requirements, design the architecture in D2 diagram language.

STRICT TIER LAYOUT (left to right):
Client Layer → Gateway Layer → Engine Layer → Data Layer → Monitoring Layer

Each layer is a D2 container { ... } with its components inside.
Deployment boundaries: k8s: "K8s Cluster" { ... }, observability: "Observability" { ... }, vm: "VM" { ... }

Mandatory cross-layer edges (for ELK sequencing):
- Client → Gateway: "HTTPS/gRPC"
- Gateway → Engine: "gRPC/REST"
- Engine → Data: "SQL/Redis/S3"
- Engine → Monitoring: "metrics/logs"
- Gateway → Monitoring: "metrics/logs"

Use normative catalog identifiers (SEC-OP, RAG-OP, MON-OP, BKP-OP, K8S-, DB-ST-, CICD-OP, NET-GW, KF-REG, PG-INFRA, PG-MIGR, PG-VEC, ETL- etc.) where applicable.

Return ONLY valid JSON without markdown fences or explanations:
{
  "thoughts": ["4 thoughts about the analysis"],
  "d2Code": "D2 architecture diagram code",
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

D2 syntax rules:
- direction: right
- Strict sequence: Client → Gateway → Engine → Data → Monitoring
- Every node: id: "Label" { shape: ...; technology: "XXX-XX-XX" }
- person for humans, cylinder for databases, oval for APIs, rectangle for services
- hexagon + technology: "RISK" for technologies without a normative
- Nesting: name: "Layer Label" { child1; child2 } — NOT layer keyword, NOT subgraph
- Deployment boundaries: k8s: "K8s" { ... }, observability: "Observability" { ... }
- Edges: source -> target: "description". Edges ONLY left to right across layers
- PROHIBITED: rectangle "X" as id, person "X" as id, cloud "X" as id — that's PlantUML
- PROHIBITED: subgraph, graph TD/LR, end — that's Mermaid.js
- Only pure D2: id: "Label" { shape: ...; technology: "..." }

Additionally:
- Identify technologies and components NOT in the normative catalog
- For each such technology, return a risk object in the "risks" array
- Return an "unrecognizedTech" array with uncovered technology names

` + buildD2BestPracticesBlock(PTC2Containers)
}
