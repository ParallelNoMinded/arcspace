package api

import "fmt"

// d2BestPractices returns type-specific D2 best practices block
// sourced from the d2-architect meta-skill (drawio/plantuml/clean-architecture/AWS/graphviz).
func d2BestPractices(diagramType PromptType) string {
	switch diagramType {
	case PTC1Context:
		return c1BestPractices()
	case PTC2Containers:
		return c2BestPractices()
	case PTC3Components:
		return c3BestPractices()
	case PTDeploy:
		return deployBestPractices()
	case PTSequence:
		return sequenceBestPractices()
	case PTER:
		return erBestPractices()
	case PTAPIMap:
		return apiMapBestPractices()
	default:
		return c2BestPractices()
	}
}

func c1BestPractices() string {
	return `D2 Best Practices (System Context):
- Shape: person for actors, cloud for external systems, rectangle for the designed system
- Layout: hub-and-spoke — ALL connections go through the central system only
- Direction: right
- Prohibited: direct edges between actors, between external systems, or actor↔external system
- Each edge label must specify the protocol (HTTPS, gRPC, WebSocket, REST)
- Total 2-10 nodes recommended`
}

func c2BestPractices() string {
	return `D2 Best Practices (Containers):
- Strict tiered layout: Client → Gateway → Engine → Data → Monitoring (left to right)
- Shape: oval for API Gateway, rectangle for services, cylinder for databases, queue for brokers, hexagon for load balancers
- Direction: right
- Each layer is a D2 container: name: "Layer Label" { ... }
- Mandatory edges between ALL adjacent layers + Engine→Monitoring + Gateway→Monitoring
- Every node must have technology: "XXX-XX-XX" (normative catalog ID)
- Deployment boundaries: k8s (blue), observability (green), vm (orange)
- Corridor routing: group similar connections (metrics/logs/traces)`
}

func c3BestPractices() string {
	return `D2 Best Practices (Components):
- Strict layered sequence: Presentation → Application → Domain → Infrastructure (left to right)
- Dependency Rule: ALL arrows point INWARD (Application→Domain, NOT domain→presentation)
- Domain layer MUST NOT depend on Infrastructure — infrastructure implements domain interfaces
- Shape: hexagon for ports/adapters, rectangle for services, class for interfaces
- Bounded context boundaries must not cross layers
- No framework dependencies in Domain layer`
}

func deployBestPractices() string {
	return `D2 Best Practices (Deployment):
- Hierarchical nesting: Region → Availability Zone → VPC → K8s/VM → Pod/Service
- Direction: down
- Boundary colors: k8s=blue, vm=orange, observability=green, vpc=purple
- Shape: cylinder for databases, oval for load balancers, rectangle for services
- Max 5 nesting levels — deeper systems go to separate diagrams
- Every node should have address/CIDR annotation
- Edges show network flow direction`
}

func sequenceBestPractices() string {
	return `D2 Best Practices (Sequence):
- Shape: person for actors, rectangle for services, cylinder for databases, cloud for external participants
- Direction: right
- All messages flow top-to-bottom (list order = time)
- Every message must have an action label
- Response arrows: source <- target: "response" (use reverse arrow <-)
- Prohibited: participant, activate/deactivate, note (PlantUML — not valid D2)
- Prohibited: subgraph nesting (sequence diagram is flat)`
}

func erBestPractices() string {
	return `D2 Best Practices (ER):
- Shape: sql_table for ALL tables
- Fields inside each table with type annotations: id: BIGSERIAL PK, email: VARCHAR(255) UNIQUE
- PK, FK, INDEX markers required
- Every FK must reference the target table (FK -> table.field)
- Relationship arrows with cardinality: 1:1, 1:N, M:N
- No orphan tables — every table must have at least one relationship
- Prohibited: entity, table, relationship (PlantUML ER syntax)`
}

func apiMapBestPractices() string {
	return `D2 Best Practices (API Map):
- Shape: class for resource/controller groups
- Direction: down (vertical tree)
- Each method: HTTP_VERB /api/resource/{param} — brief description
- Nested sub-resources with depth-first structure
- All method descriptions in Russian (output language)
- Prohibited: rectangle, oval, cylinder shapes (only class)`
}

// d2GeneralRules returns the universal D2 syntax rules block
func d2GeneralRules() string {
	return `
Universal D2 syntax rules:
- Snake_case for all IDs; labels in double quotes
- Nesting: parent: "Label" { child: "Label" { ... } } — NOT subgraph
- Connection types: source -> target: "label" (directed L→R), source <- target: "label" (directed R→L), source <-> target: "label" (bidirectional), source -- target: "label" (undirected straight line)
- Direction set at top of file: direction: right|down|left|up
- Style: merged inside shape block { style: { stroke: "#hex", fill: "#hex" } }
- Prohibited: rectangle "X" as id, person "X" as id, cloud "X" as id — that's PlantUML
- Prohibited: subgraph, graph TD/LR/RL, end, participant, activate, deactivate, note — that's Mermaid.js/PlantUML
- Only pure D2 syntax: id: "Label" { shape: ...; style: { ... }; technology: "..." }
- Output ALL labels in Russian`
}

// d2FewShot returns the example block for the given diagram type
func d2FewShot(diagramType PromptType) string {
	block := "\n\nRefer to the following few-shot example as a strict template (adapt labels and nodes to your specific case, keep the structure):\n\n```d2\n"
	switch diagramType {
	case PTC1Context:
		block += `# C1 — System Context
direction: right

admin: "Administrator" { shape: person }
end_user: "End User" { shape: person }
crm: "External CRM" { shape: cloud }
smtp: "SMTP Service" { shape: cloud }

system: "System Under Design" { shape: rectangle }

admin -> system: "HTTPS (Admin Panel)"
end_user -> system: "HTTPS (443)"
system -> crm: "REST API (Sync)"
system -> smtp: "SMTP (Email)"`
	case PTC2Containers:
		block += `# C2 — Containers
direction: right

Client: "Client Layer" {
  web: "Web App" { shape: rectangle; technology: "SEC-OP-05" }
  mobile: "Mobile App" { shape: rectangle; technology: "SEC-OP-06" }
}
Gateway: "Gateway Layer" {
  gw: "API Gateway" { shape: oval; technology: "NET-GW-01" }
  auth: "Auth Service" { shape: oval; technology: "SEC-OP-01" }
}
Engine: "Engine Layer" {
  core: "Core Service" { shape: rectangle; technology: "SEC-OP-03" }
  worker: "Worker" { shape: rectangle; technology: "SEC-OP-04" }
}
DataLayer: "Data Layer" {
  pg: "PostgreSQL" { shape: cylinder; technology: "DB-ST-01" }
  redis: "Redis" { shape: cylinder; technology: "DB-ST-02" }
  kafka: "Kafka" { shape: queue; technology: "BKP-OP-03" }
}
Monitoring: "Monitoring Layer" {
  prom: "Prometheus" { shape: rectangle; technology: "MON-OP-01" }
  graf: "Grafana" { shape: rectangle; technology: "MON-OP-02" }
}
web -> gw: "HTTPS"
mobile -> gw: "HTTPS"
gw -> auth: "gRPC auth"
gw -> core: "gRPC"
auth -> core: "gRPC validated"
core -> worker: "internal"
core -> pg: "SQL"
core -> redis: "Redis"
core -> kafka: "produce"
worker -> kafka: "consume"
core -> prom: "metrics"
core -> graf: "logs"
gw -> prom: "metrics"`
	case PTC3Components:
		block += `# C3 — Components
direction: right

Presentation: "Presentation Layer" {
  ctrl: "Controller" { shape: rectangle }
  dto: "Input DTO" { shape: hexagon }
}
Application: "Application Layer" {
  uc: "Use Case" { shape: rectangle }
  port: "Service Port" { shape: hexagon }
}
Domain: "Domain Layer" {
  entity: "Entity" { shape: rectangle }
  repo_iface: "Repo Interface" { shape: hexagon }
}
Infrastructure: "Infrastructure Layer" {
  repo: "Repo Impl" { shape: rectangle }
}

ctrl -> uc: "calls"
uc -> entity: "orchestrates"
uc -> repo_iface: "uses"
repo -> repo_iface: "implements"`
	case PTDeploy:
		block += `# Deploy — Deployment
direction: down

region: "Region" {
  az: "AZ" {
    vpc: "VPC" {
      k8s: "K8s Cluster" {
        node: "Node" {
          pod: "Pod" { shape: rectangle }
        }
      }
      pg: "RDS" { shape: cylinder }
    }
  }
}`
	case PTSequence:
		block += `# Sequence — Sequence Diagram
direction: right

user: "User" { shape: person }
app: "App" { shape: rectangle }
api: "API" { shape: rectangle }
db: "DB" { shape: cylinder }

user -> app: "Action"
app -> api: "POST /resource"
api -> db: "SQL query"
db <- api: "result"
api <- app: "response"
app -> user: "result"`
	case PTER:
		block += `# ER — Entity Relationship
direction: right

user: "user" {
  shape: sql_table
  id: BIGSERIAL PK
  email: VARCHAR(255) UNIQUE
}
order: "order" {
  shape: sql_table
  id: BIGSERIAL PK
  user_id: BIGINT FK
}

user -> order: "1:N"`
	case PTAPIMap:
		block += `# API Map — API Endpoint Tree
direction: down

users: "Users" {
  shape: class
  list: "GET /api/users — list all"
  create: "POST /api/users — create"
}
orders: "Orders" {
  shape: class
  list: "GET /api/orders — list all"
}`
	}
	block += "\n```\n"
	return block
}

// buildD2BestPracticesBlock assembles the complete best-practices suffix for a prompt.
func buildD2BestPracticesBlock(t PromptType) string {
	return fmt.Sprintf("\n\n---\n%s\n\n%s\n%s",
		d2BestPractices(t),
		d2GeneralRules(),
		d2FewShot(t),
	)
}
