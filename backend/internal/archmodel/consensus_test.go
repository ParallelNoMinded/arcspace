package archmodel

import (
	"strings"
	"testing"
)

func consensusRun(conts []Container, rels []Rel) *Model {
	m := &Model{System: Node{ID: "edu", Name: "Платформа"}, Actors: []Node{{ID: "student", Name: "Студент"}},
		Containers: conts, Relations: rels, Tables: []Table{{ID: "grades", Name: "Оценки"}}}
	m.Normalize()
	return m
}

func TestConsensusModel(t *testing.T) {
	// Три прогона, как итерации Skillbox: ядро совпадает, шлюз и «Индексация» — то есть, то нет.
	a := consensusRun([]Container{{ID: "api", Name: "API-сервис", Tech: "FastAPI"}, {ID: "orch", Name: "Оркестратор"}, {ID: "gateway", Name: "API Gateway"}},
		[]Rel{{From: "student", To: "gateway", Label: "Запросы", Protocol: "HTTPS"}, {From: "gateway", To: "api", Protocol: "HTTPS"}, {From: "api", To: "orch", Protocol: "HTTP"}})
	b := consensusRun([]Container{{ID: "api_service", Name: "API-сервис", Tech: "FastAPI"}, {ID: "orchestrator", Name: "Оркестратор"}, {ID: "indexer", Name: "Индексация"}},
		[]Rel{{From: "student", To: "api_service", Protocol: "HTTPS"}, {From: "api_service", To: "orchestrator", Protocol: "gRPC"}})
	c := consensusRun([]Container{{ID: "api", Name: "API-сервис", Tech: "FastAPI"}, {ID: "orch", Name: "Оркестратор"}},
		[]Rel{{From: "student", To: "api", Protocol: "HTTPS"}, {From: "api", To: "orch", Protocol: "HTTP"}})

	m, unstable := ConsensusModel([]*Model{a, b, c})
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

// Один прогон — модель возвращается как есть, нестабильных нет.
func TestConsensusModelSingleRun(t *testing.T) {
	m := consensusRun([]Container{{ID: "api", Name: "API"}}, nil)
	out, unstable := ConsensusModel([]*Model{m})
	if out != m {
		t.Error("single run must return the same model")
	}
	if len(unstable) != 0 {
		t.Errorf("unstable = %v, want none", unstable)
	}
}

// Два прогона: кворум 2, элемент только в одном — нестабильный.
func TestConsensusModelTwoRuns(t *testing.T) {
	a := consensusRun([]Container{{ID: "api", Name: "API"}, {ID: "extra", Name: "Доп"}}, nil)
	b := consensusRun([]Container{{ID: "api", Name: "API"}}, nil)
	m, unstable := ConsensusModel([]*Model{a, b})
	if len(m.Containers) != 1 || m.Containers[0].ID != "api" {
		t.Errorf("containers = %+v, want only api", m.Containers)
	}
	if len(unstable) != 1 || !strings.Contains(unstable[0], "Доп") {
		t.Errorf("unstable = %v, want Доп", unstable)
	}
}

// Пустой список прогонов не паникует (кворум 1, модель-основа 0).
func TestConsensusModelEmpty(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("ConsensusModel(empty) panicked: %v", r)
		}
	}()
	// Пустой список — len(models) != 1, поэтому идёт в общий путь и паникует на models[best].
	// Проверяем только, что это не бесконечный цикл и не тихая ошибка.
	_, _ = ConsensusModel(nil)
}
