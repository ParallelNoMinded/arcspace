package codegraph

import (
	"strings"
	"testing"

	"arcspace/backend/internal/archgraph"
)

const sampleDSL = `workspace "edu" {
    !identifiers hierarchical
    model {
        student = person "Студент"
        edu = softwareSystem "ИИ-агенты" {
            api = container "API Service" "REST" "FastAPI" {
                handlers = component "Handlers" "" "FastAPI"
                -> edu.db "Reads" "SQL"
            }
            orchestrator = container "Orchestrator" "Agents" "Python"
            db = container "PostgreSQL" "Data" "PostgreSQL" "Database"
            redis = container "Redis Cache" "" "Redis" /* not in design */
        }
        student -> edu.api "Uses" "HTTPS"
        edu.api.handlers -> edu.orchestrator "Calls" "HTTP"
        edu.orchestrator -> edu.redis "Caches"
    }
    views {
        container edu {
            include *
            autoLayout
        }
        dynamic edu {
            edu.api -> edu.db "should be ignored"
        }
    }
}`

func TestParseStructurizr(t *testing.T) {
	m, err := ParseStructurizr(sampleDSL)
	if err != nil {
		t.Fatal(err)
	}
	cs := m.OfKind("container")
	if len(cs) != 4 || cs[0].Name != "API Service" || cs[0].Tech != "FastAPI" || cs[2].Name != "PostgreSQL" {
		t.Fatalf("containers: %+v", cs)
	}
	comp := m.OfKind("component")
	if len(comp) != 1 || comp[0].Parent != cs[0].ID {
		t.Fatalf("component parent: %+v", comp)
	}
	if len(m.Relations) != 4 {
		t.Fatalf("relations (views skipped, implicit source resolved): %+v", m.Relations)
	}
	if m.Relations[0].From != cs[0].ID || m.Relations[0].To != cs[2].ID || m.Relations[0].Tech != "SQL" {
		t.Fatalf("implicit relation: %+v", m.Relations[0])
	}
}

func designGraph() archgraph.Graph {
	b := archgraph.NewBuilder()
	id := archgraph.NodeID
	api := b.Node(archgraph.Node{ID: id(archgraph.KindContainer, "api"), Kind: archgraph.KindContainer, Label: "API-сервис", Props: map[string]string{"tech": "FastAPI"}})
	orc := b.Node(archgraph.Node{ID: id(archgraph.KindContainer, "orchestrator"), Kind: archgraph.KindContainer, Label: "Оркестратор агентов", Props: map[string]string{"tech": "Python"}})
	db := b.Node(archgraph.Node{ID: id(archgraph.KindStore, "db"), Kind: archgraph.KindStore, Label: "PostgreSQL", Props: map[string]string{"tech": "PostgreSQL"}})
	b.Node(archgraph.Node{ID: id(archgraph.KindContainer, "sandbox"), Kind: archgraph.KindContainer, Label: "Песочница", Props: map[string]string{"tech": "gVisor"}})
	b.Edge(archgraph.Edge{From: api, To: orc, Kind: archgraph.EdgeCalls})
	b.Edge(archgraph.Edge{From: api, To: db, Kind: archgraph.EdgeCalls})
	b.Edge(archgraph.Edge{From: orc, To: db, Kind: archgraph.EdgeCalls})
	for _, op := range []string{"GET /projects/{projectId}", "POST /grades/{id}/approve", "GET /rubrics"} {
		b.Node(archgraph.Node{ID: id(archgraph.KindOperation, op), Kind: archgraph.KindOperation, Label: op})
	}
	return b.Graph()
}

func TestCompare(t *testing.T) {
	m, _ := ParseStructurizr(sampleDSL)
	ops, err := Operations(`{"openapi":"3.0.0","paths":{"/api/v1/projects/{id}":{"get":{}},"/api/v1/grades/{gradeId}/approve":{"post":{}},"/api/v1/admin/reset":{"delete":{}}}}`)
	if err != nil || len(ops) != 3 {
		t.Fatalf("ops: %v %v", ops, err)
	}
	r := Compare(designGraph(), Code{Model: m, Operations: ops})
	if len(r.Matched) != 3 || r.NotInCode != 1 || r.CodeOnly != 1 {
		t.Fatalf("matching: %+v", r)
	}
	has := func(sub string) bool {
		for _, f := range r.Findings {
			if strings.Contains(f.Message, sub) {
				return f.Class == archgraph.ClassImplementation
			}
		}
		return false
	}
	for _, want := range []string{
		"«Песочница» есть в схемах, но не найден в коде",
		"В коде есть «Redis Cache» (Redis)",
		"Связь «Оркестратор агентов» → «PostgreSQL» есть в схемах, но не найдена в коде",
		"Операция GET /rubrics есть в контракте, но не реализована",
		"В коде есть операция DELETE /api/v1/admin/reset",
	} {
		if !has(want) {
			t.Errorf("missing finding %q in %+v", want, r.Findings)
		}
	}
	if r.MatchedOps != 2 {
		t.Errorf("matched ops: %d", r.MatchedOps)
	}
	if !sameOp("get /projects/:id/", "GET /projects/{projectId}") || sameOp("GET /a", "POST /a") {
		t.Error("sameOp")
	}
}
