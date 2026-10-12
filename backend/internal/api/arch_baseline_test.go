package api

import (
	"reflect"
	"testing"
)

func TestGuardBaseline(t *testing.T) {
	before := &ArchModel{
		System: ArchNode{ID: "edu", Name: "Платформа"},
		Containers: []ArchContainer{
			{ID: "api", Name: "API-сервис", Tech: "FastAPI", Kind: ckService},
			{ID: "gateway", Name: "API Gateway", Tech: "Envoy", Kind: ckService},
			{ID: "cache", Name: "Кэш", Tech: "Redis", Kind: ckCache},
			{ID: "worker", Name: "Воркер", Tech: "Python", Kind: ckService},
		},
		Relations: []ArchRel{{From: "gateway", To: "api", Label: "Проксирует", Protocol: "HTTPS"}},
		Tables:    []ArchTable{{ID: "grades", Name: "Оценки"}},
	}
	before.Normalize()
	after := before.clone()
	after.Containers = []ArchContainer{
		{ID: "api", Name: "API-сервис", Tech: "FastAPI", Kind: ckService},
		{ID: "cache", Name: "Очередь", Tech: "Redis Streams", Kind: ckQueue}, // роль сменилась молча
		{ID: "search", Name: "Поиск", Tech: "Managed RAG", Kind: ckService},  // новое — не трогаем
	}
	after.Relations = nil
	after.Tables = nil
	after.Normalize()
	baseline := map[string]bool{"api": true, "gateway": true, "cache": true, "worker": true, "grades": true}

	restored := guardBaseline(before, after, baseline, "Убери воркер, задачи выполняет API")
	if !reflect.DeepEqual(restored, []string{"cache", "gateway", "grades"}) {
		t.Fatalf("restored = %v", restored)
	}
	c, _ := after.container("cache")
	if c.Kind != ckCache || c.Tech != "Redis" {
		t.Errorf("cache not reverted: %+v", c)
	}
	if _, ok := after.container("worker"); ok {
		t.Error("worker removed by feedback must stay removed")
	}
	if _, ok := after.container("search"); !ok {
		t.Error("new element must be kept")
	}
	if len(after.Relations) != 1 || after.Relations[0].From != "gateway" {
		t.Errorf("gateway relation not restored: %+v", after.Relations)
	}
	if guardBaseline(before, after, nil, "") != nil {
		t.Error("no baseline — no guard")
	}
}
