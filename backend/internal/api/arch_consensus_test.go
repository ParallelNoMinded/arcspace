package api

import (
	"context"
	"strings"
	"testing"
)

func run(conts []ArchContainer, rels []ArchRel) *ArchModel {
	m := &ArchModel{System: ArchNode{ID: "edu", Name: "Платформа"}, Actors: []ArchNode{{ID: "student", Name: "Студент"}},
		Containers: conts, Relations: rels, Tables: []ArchTable{{ID: "grades", Name: "Оценки"}}}
	m.Normalize()
	return m
}

func TestConsensusModel(t *testing.T) {
	// Три прогона, как итерации Skillbox: ядро совпадает, шлюз и «Индексация» — то есть, то нет.
	a := run([]ArchContainer{{ID: "api", Name: "API-сервис", Tech: "FastAPI"}, {ID: "orch", Name: "Оркестратор"}, {ID: "gateway", Name: "API Gateway"}},
		[]ArchRel{{From: "student", To: "gateway", Label: "Запросы", Protocol: "HTTPS"}, {From: "gateway", To: "api", Protocol: "HTTPS"}, {From: "api", To: "orch", Protocol: "HTTP"}})
	b := run([]ArchContainer{{ID: "api_service", Name: "API-сервис", Tech: "FastAPI"}, {ID: "orchestrator", Name: "Оркестратор"}, {ID: "indexer", Name: "Индексация"}},
		[]ArchRel{{From: "student", To: "api_service", Protocol: "HTTPS"}, {From: "api_service", To: "orchestrator", Protocol: "gRPC"}})
	c := run([]ArchContainer{{ID: "api", Name: "API-сервис", Tech: "FastAPI"}, {ID: "orch", Name: "Оркестратор"}},
		[]ArchRel{{From: "student", To: "api", Protocol: "HTTPS"}, {From: "api", To: "orch", Protocol: "HTTP"}})

	m, unstable := consensusModel([]*ArchModel{a, b, c})
	var ids []string
	for _, x := range m.Containers {
		ids = append(ids, x.ID)
	}
	if strings.Join(ids, ",") != "api,orch" {
		t.Fatalf("containers = %v (variants of one element must merge by name)", ids)
	}
	if got := strings.Join(unstable, "; "); !strings.Contains(got, "API Gateway") || !strings.Contains(got, "Индексация") {
		t.Errorf("unstable = %q", got)
	}
	rel := map[string]string{}
	for _, r := range m.Relations {
		rel[r.From+"->"+r.To] = r.Protocol
	}
	if rel["api->orch"] != "HTTP" || rel["student->api"] == "" {
		t.Errorf("relations by majority with representative ids: %v", rel)
	}
	if len(m.Tables) != 1 || len(m.Unstable) != 2 {
		t.Errorf("tables %v unstable %v", m.Tables, m.Unstable)
	}
}

func TestModelConsensusRuns(t *testing.T) {
	t.Setenv("ARCH_MODEL_RUNS", "")
	if modelConsensusRuns(context.Background()) != 1 {
		t.Error("default must be a single run")
	}
	if modelConsensusRuns(WithModelConsensus(context.Background(), 3)) != 3 {
		t.Error("production consensus")
	}
	t.Setenv("ARCH_MODEL_RUNS", "9")
	if modelConsensusRuns(context.Background()) != 5 {
		t.Error("runs are capped")
	}
}
