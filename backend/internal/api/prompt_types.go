package api

import "fmt"

type PromptType string

const (
	PTC1Context   PromptType = "c1"
	PTC2Containers PromptType = "c2"
	PTC3Components PromptType = "c3"
	PTDeploy       PromptType = "deploy"
	PTSequence     PromptType = "sequence"
	PTER           PromptType = "er"
	PTAPIMap       PromptType = "api"
	PTEpics        PromptType = "epics"
	PTStories      PromptType = "stories"
	PTTasks        PromptType = "tasks"
	PTOther        PromptType = "other"
)

type PromptInput struct {
	Type         PromptType
	Requirements string
	Context      string
	MaxTokens    int
}

func BuildPrompt(t PromptType, requirements, context string) string {
	switch t {
	case PTC1Context:
		return buildC1Prompt(requirements)
	case PTC2Containers:
		return buildC2Prompt(requirements, context)
	case PTC3Components:
		return buildC3Prompt(requirements, context)
	case PTDeploy:
		return buildDeployPrompt(requirements, context)
	case PTSequence:
		return buildSequencePrompt(requirements, context)
	case PTER:
		return buildERPrompt(requirements, context)
	case PTAPIMap:
		return buildAPIMapPrompt(requirements, context)
	case PTEpics:
		return buildEpicsPrompt(requirements)
	case PTStories:
		return buildStoriesPrompt(requirements, context)
	case PTTasks:
		return buildTasksPrompt(requirements, context)
	case PTOther:
		return buildOtherPrompt(requirements)
	default:
		return buildC2Prompt(requirements, context)
	}
}

func baseRequirementsBlock(s string) string {
	return fmt.Sprintf(`User requirements: "%s"`, s)
}

func baseJSONInstruction(fields ...string) string {
	out := "Return ONLY valid JSON without markdown fences or explanations:\n{"
	for i, f := range fields {
		if i > 0 {
			out += ","
		}
		out += "\n  " + f
	}
	out += "\n}"
	return out
}

// C1: System Context — actors, external systems, boundaries
func buildC1Prompt(requirements string) string {
	return `You are a system architect. ` + baseRequirementsBlock(requirements) + `

Design a **C1 — System Context** diagram strictly in D2 syntax.

Architecture rules:
- Exactly **one** designed system at the center (rectangle shape)
- Actors (person shape) and external systems (cloud shape) connect ONLY to the central system, NOT to each other (hub-and-spoke)
- Arrows from actors/systems to the central system and back

` + "```" + `d2
EXAMPLE — copy this pattern exactly:
direction: right

user: "User" { shape: person }
admin: "Administrator" { shape: person }
external_crm: "CRM System" { shape: cloud }

target_system: "My System" {
  // Internal components not needed — this is C1
}

user -> target_system: "HTTPS"
admin -> target_system: "HTTPS (Admin)"
target_system -> external_crm: "REST API (Sync)"
` + "```" + `

` + baseJSONInstruction(
		`"d2Code": "D2 код C1 System Context диаграммы"`,
		`"summary": "Краткое описание контекста системы"`,
	) +
		buildD2BestPracticesBlock(PTC1Context)
}

// C2: Containers — applications, databases, queues, caches, ports
func buildC2Prompt(requirements, context string) string {
	contextBlock := ""
	if context != "" {
		contextBlock = "C1 context (System Context):\n" + context + "\n\n"
	}
	return `You are a system architect. ` + baseRequirementsBlock(requirements) + `

` + contextBlock + `Design a **C2 — Container** diagram strictly in D2 syntax. This is a high-level architecture: applications, databases, queues, caches, API gateways.

Tier layout requirements:
- STRICT sequential tiers: Client Layer → Gateway Layer → Engine Layer → Data Layer → Monitoring Layer (left to right)
- Each tier is a D2 container { ... } with its components inside
- Mandatory edges BETWEEN tiers for correct ELK layout
- Deployment boundaries (k8s_cluster, observability, vm, edge) as nested containers
- Every node must have technology: "XXX-XX-XX" from normative catalog (SEC-OP, RAG-OP, MON-OP etc.)

Layer specifications:
1. Client Layer — GUI, CLI, Mobile, WebApp, API clients
2. Gateway Layer — API Gateway, Load Balancer, Reverse Proxy, Auth Proxy
3. Engine Layer — business logic, VoiceBot, Core Service, Worker, Processor
4. Data Layer — PostgreSQL, Redis, Qdrant, S3, Kafka, RabbitMQ
5. Monitoring Layer — Prometheus, Grafana, Loki, AlertManager, Jaeger

Cross-layer edges (include ALL for correct sequencing):
- All Client Layer nodes → Gateway Layer: "HTTPS/gRPC"
- Gateway Layer → Engine Layer: "gRPC/REST"
- Engine Layer → Data Layer: "SQL/Redis/S3"
- Engine Layer → Monitoring Layer: "metrics/logs/traces"
- Gateway Layer → Monitoring Layer: "metrics/logs"

` + "```" + `d2
EXAMPLE — strict tiered architecture with boundaries:
direction: right

Client: "Client Layer" {
  web_app: "Web App (React)" { shape: rectangle; technology: "SEC-OP-05" }
  mobile: "Mobile App" { shape: rectangle; technology: "SEC-OP-06" }
}

Gateway: "Gateway Layer" {
  api_gw: "API Gateway" { shape: oval; technology: "SEC-OP-02" }
  auth_svc: "Auth Service" { shape: rectangle; technology: "SEC-OP-01" }
}

Engine: "Engine Layer" {
  core: "Core Service" { shape: rectangle; technology: "SEC-OP-03" }
  worker: "Async Worker" { shape: rectangle; technology: "SEC-OP-04" }
}

DataLayer: "Data Layer" {
  pg: "PostgreSQL" { shape: cylinder; technology: "DB-ST-01" }
  redis: "Redis Cache" { shape: cylinder; technology: "DB-ST-02" }
}

Monitoring: "Monitoring Layer" {
  prom: "Prometheus" { shape: rectangle; technology: "MON-OP-01" }
  grafana: "Grafana" { shape: rectangle; technology: "MON-OP-02" }
}

# Cross-layer edges (left to right) — strict sequence for ELK
web_app -> api_gw: "HTTPS (443)"
mobile -> api_gw: "HTTPS (443)"
api_gw -> auth_svc: "gRPC (50051)"
api_gw -> core: "gRPC (50052)"
core -> pg: "SQL (5432)"
core -> redis: "Redis (6379)"
worker -> pg: "SQL (5433)"
core -> prom: "metrics (9090)"
core -> grafana: "logs (3100)"

# Deployment boundaries (optional, if required)
# k8s: "Kubernetes Cluster" {
#   Observability: "Observability Stack" {
#     prom: "Prometheus" { shape: rectangle; technology: "MON-OP-01" }
#     grafana: "Grafana" { shape: rectangle; technology: "MON-OP-02" }
#   }
# }
` + "```" + `

` + baseJSONInstruction(
		`"d2Code": "D2 код C2 Container диаграммы"`,
		`"summary": "Краткое описание контейнерной архитектуры"`,
	) +
		buildD2BestPracticesBlock(PTC2Containers)
}

// C3: Components — internal structure of a key container (post-MVP)
func buildC3Prompt(requirements, context string) string {
	return `You are a system architect. ` + baseRequirementsBlock(requirements) + `

C2 context (Container):
` + context + `

Design a **C3 — Component** diagram for a key system container. Show internal structure: routers, controllers, services, repositories, middleware.

Strict tiered layers (left to right):
- Presentation Layer → Application Layer → Domain Layer → Infrastructure Layer

Each layer is a D2 container. Boundaries: bounded_context: "Label" { ... } for modules.

` + baseJSONInstruction(
		`"d2Code": "D2 код C3 Component диаграммы"`,
		`"summary": "Краткое описание компонентной архитектуры"`,
	) +
		buildD2BestPracticesBlock(PTC3Components)
}

// Deploy: physical deployment topology (post-MVP)
func buildDeployPrompt(requirements, context string) string {
	return `You are a system architect. ` + baseRequirementsBlock(requirements) + `

Architecture context:
` + context + `

Design a **Deploy** diagram in D2. Show the physical deployment topology.

Strict structure (top to bottom):
- Region → Availability Zone → Kubernetes Cluster → Node → Pod/Container
- OR: Region → VPC → Subnet → VM → Service
- Boundaries: cluster: "K8s Cluster" { ... }, vm: "VM Name" { ... }
- Nested boundaries: monitoring inside k8s, databases inside VPC etc.

` + baseJSONInstruction(
		`"d2Code": "D2 код Deploy диаграммы"`,
		`"summary": "Краткое описание топологии развертывания"`,
	) +
		buildD2BestPracticesBlock(PTDeploy)
}

// Sequence: sequence diagram (post-MVP)
func buildSequencePrompt(requirements, context string) string {
	return `You are a system architect. ` + baseRequirementsBlock(requirements) + `

Architecture context:
` + context + `

Design a **Sequence** diagram of a key end-to-end scenario strictly in D2.

` + baseJSONInstruction(
		`"d2Code": "D2 код Sequence диаграммы"`,
		`"summary": "Описание сценария"`,
	) +
		buildD2BestPracticesBlock(PTSequence)
}

// ER: table structure (post-MVP)
func buildERPrompt(requirements, context string) string {
	return `You are a system architect. ` + baseRequirementsBlock(requirements) + `

Architecture context:
` + context + `

Design an **ER** (Entity-Relationship) diagram of the relational data structure strictly in D2. Show tables, field types, primary/foreign keys, indexes, and relationships.

` + baseJSONInstruction(
		`"d2Code": "D2 код ER диаграммы"`,
		`"summary": "Описание структуры данных"`,
	) +
		buildD2BestPracticesBlock(PTER)
}

// API Map: endpoint tree (post-MVP)
func buildAPIMapPrompt(requirements, context string) string {
	return `You are a system architect. ` + baseRequirementsBlock(requirements) + `

Architecture context:
` + context + `

Design an **API Map** — REST/gRPC endpoint tree for the system strictly in D2. Group by resource/controller, specify methods and brief description.

` + baseJSONInstruction(
		`"d2Code": "D2 код API Map диаграммы"`,
		`"summary": "Описание API структуры"`,
	) +
		buildD2BestPracticesBlock(PTAPIMap)
}

// Epics: decomposition into epics with acceptance criteria
func buildEpicsPrompt(requirements string) string {
	return `You are a system analyst. ` + baseRequirementsBlock(requirements) + `

Decompose the requirements into **epics** (EPIC). For each epic:
- ID and title
- Description
- Acceptance criteria
- Priority

` + baseJSONInstruction(
		`"epics": [{"id": "EPIC-XXX", "title": "Название", "description": "Описание", "acceptanceCriteria": ["AC1", "AC2"], "priority": "high|medium|low"}]`,
	) + `

Return no fewer than 2 and no more than 8 epics. Each epic must be concrete and verifiable.`
}

// Stories: user stories with architecture mapping
func buildStoriesPrompt(requirements, epicsContext string) string {
	contextBlock := ""
	if epicsContext != "" {
		contextBlock = "Based on the following epics:\n" + epicsContext + "\n\n"
	}
	return `You are a system analyst. ` + baseRequirementsBlock(requirements) + `

` + contextBlock + `Create **user stories** for each epic. Each user story must follow the template:
"As a [role], I want [goal], So that [business value]"

For each story specify:
- Which EPIC it belongs to
- Role, goal, benefit
- Architecture technologies required (REST API, LLM, RAG, PostgreSQL, Redis, etc.)

` + baseJSONInstruction(
		`"stories": [{"id": "US-XXX", "epicId": "EPIC-XXX", "role": "Actor", "goal": "хочу...", "benefit": "чтобы...", "techMapping": ["Tech1", "Tech2"]}]`,
	) + `

Return all user stories for all epics. Each story must be atomic.`
}

// Tasks: tasks with norms + WBS
func buildTasksPrompt(requirements, storiesContext string) string {
	contextBlock := ""
	if storiesContext != "" {
		contextBlock = "Based on the following user stories:\n" + storiesContext + "\n\n"
	}
	return `You are an architect and WBS estimator. ` + baseRequirementsBlock(requirements) + `

` + contextBlock + `Break down into **tasks** for a complete WBS.

For each task specify:
- Title — concise actionable name
- Category (Backend, Frontend, DevOps, Data, Integration, Security)
- Difficulty (Базовый, Средний, Сложный)
- Base hours (person-hours, realistic estimates)
- Normative reference (e.g. "SEC-OP-05") if applicable
- StoryId — which user story this task belongs to
- EpicId — which epic this task belongs to
- DOR — Definition of Ready (minimum 3 items, concrete and verifiable)
- DOD — Definition of Done (minimum 3 items, concrete and verifiable)

` + baseJSONInstruction(
		`"tasks": [{"title": "Название", "category": "Backend", "difficulty": "Базовый", "baseHours": 8, "normative": "XXX-XX-XX", "storyId": "US-001", "epicId": "EPIC-001", "dor": ["DOR1", "DOR2", "DOR3"], "dod": ["DOD1", "DOD2", "DOD3"]}]`,
	) + `

Each task must have at least 3 DOR items and 3 DOD items. Vibecoding coefficient = 0.125 of base hours.`
}

// Other: slides, risks, BDD, recipes
func buildOtherPrompt(requirements string) string {
	return `You are a system architect. ` + baseRequirementsBlock(requirements) + `

Based on the requirements, prepare additional artifacts:

1. **Presentation slides** (3-5 slides for architecture review)
2. **Risks** — technologies from the requirements NOT in the normative catalog
3. **Step-by-step recipe** for implementation (steps 1..N)
4. **BDD scenario** for a key functional scenario

` + baseJSONInstruction(
		`"presentationSlides": [{"title": "Слайд", "points": ["пункт1"]}]`,
		`"risks": [{"id": "RISK-001", "title": "Технология", "description": "Описание риска", "source": "Требование", "status": "pending"}]`,
		`"unrecognizedTech": ["Tech1"]`,
		`"recipeSteps": ["Шаг 1: ..."]`,
		`"bddScenario": "Scenario: ..."`,
	) + `

Rules:
- Risks: array of objects, each with id (RISK-NNN), title, description, source, status
- Slides: minimum 3 slides, each with 2-4 points
- BDD scenario: Scenario + Given/When/Then`
}
