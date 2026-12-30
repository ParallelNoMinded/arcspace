package archmodel

import (
	"reflect"
	"testing"
)

// traceModel — минимальная модель: актор → ui → api → db, плюс обходной путь
// ui → cache → db. Кратчайший путь должен идти через api.
func traceModel() *Model {
	return &Model{
		System: Node{ID: "system", Name: "Система"},
		Actors: []Node{{ID: "user", Name: "Пользователь"}},
		Containers: []Container{
			{ID: "ui", Name: "Веб-интерфейс", Kind: KindUI},
			{ID: "api", Name: "API-сервис", Kind: KindService},
			{ID: "cache", Name: "Кэш", Kind: KindCache},
			{ID: "db", Name: "База данных", Kind: KindDB},
		},
		Relations: []Rel{
			{From: "user", To: "ui", Label: "Открывает"},
			{From: "ui", To: "api", Label: "HTTPS/REST"},
			{From: "api", To: "db", Label: "SQL"},
			{From: "ui", To: "cache", Label: "Читает"},
			{From: "cache", To: "db", Label: "Проксирует"},
		},
	}
}

func TestTraceScenarioShortestPath(t *testing.T) {
	m := traceModel()
	tr, ok := m.TraceScenario("user", "db")
	if !ok {
		t.Fatal("path user→db not found")
	}
	want := []string{"user", "ui", "api", "db"}
	if !reflect.DeepEqual(tr.Path, want) {
		t.Errorf("path = %v, want %v", tr.Path, want)
	}
	if len(tr.Steps) != 3 {
		t.Fatalf("steps = %d, want 3", len(tr.Steps))
	}
	if tr.Steps[1].Label != "HTTPS/REST" {
		t.Errorf("step label = %q, want HTTPS/REST", tr.Steps[1].Label)
	}
}

func TestTraceScenarioNoPath(t *testing.T) {
	m := traceModel()
	if _, ok := m.TraceScenario("user", "nonexistent"); ok {
		t.Error("path to unknown node must not be found")
	}
	if _, ok := m.TraceScenario("user", "user"); ok {
		t.Error("path to self must not be found")
	}
}

// Детерминизм: один и тот же граф даёт один и тот же путь при любом порядке
// связей во входных данных.
func TestTraceScenarioDeterministic(t *testing.T) {
	m1 := traceModel()
	m2 := traceModel()
	// Перемешиваем порядок связей и контейнеров.
	m2.Relations = []Rel{
		{From: "cache", To: "db", Label: "Проксирует"},
		{From: "ui", To: "cache", Label: "Читает"},
		{From: "api", To: "db", Label: "SQL"},
		{From: "ui", To: "api", Label: "HTTPS/REST"},
		{From: "user", To: "ui", Label: "Открывает"},
	}
	m2.Containers = []Container{
		{ID: "db", Name: "База данных", Kind: KindDB},
		{ID: "cache", Name: "Кэш", Kind: KindCache},
		{ID: "api", Name: "API-сервис", Kind: KindService},
		{ID: "ui", Name: "Веб-интерфейс", Kind: KindUI},
	}
	t1, ok1 := m1.TraceScenario("user", "db")
	t2, ok2 := m2.TraceScenario("user", "db")
	if !ok1 || !ok2 {
		t.Fatal("path not found")
	}
	if !reflect.DeepEqual(t1.Path, t2.Path) {
		t.Errorf("paths differ: %v vs %v", t1.Path, t2.Path)
	}
}

// Сценарий без пути в графе отбрасывается: LLM не может выдумать путь.
func TestTraceAllDropsInventedPath(t *testing.T) {
	m := traceModel()
	m.Scenarios = []Scenario{
		{ID: "sc1", Name: "Реальный", Steps: []Step{
			{From: "user", To: "ui", Label: "Открывает"},
			{From: "ui", To: "api", Label: "HTTPS/REST"},
		}},
		{ID: "sc2", Name: "Выдуманный", Steps: []Step{
			{From: "user", To: "ghost", Label: "Телепатия"},
			{From: "ghost", To: "db", Label: "Магия"},
		}},
	}
	traces := m.TraceAll()
	if len(traces) != 1 {
		t.Fatalf("traces = %d, want 1 (invented path must be dropped)", len(traces))
	}
	if traces[0].Name != "Реальный" {
		t.Errorf("name = %q, want Реальный", traces[0].Name)
	}
	// Путь берётся из модели, а не из шагов сценария.
	want := []string{"user", "ui", "api"}
	if !reflect.DeepEqual(traces[0].Path, want) {
		t.Errorf("path = %v, want %v", traces[0].Path, want)
	}
}
