package api

import (
	"reflect"
	"strings"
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

// «С нуля» при зафиксированной базе: реестр требует сохранить элементы базы,
// а если новая модель всё же их потеряла — защита возвращает их.
func TestFreshModelKeepsBaseline(t *testing.T) {
	stored := &ArchModel{System: ArchNode{ID: "edu", Name: "Платформа"},
		Containers: []ArchContainer{{ID: "api", Name: "API", Tech: "Go"}, {ID: "cache", Name: "Кэш", Tech: "Redis"}},
		Tables:     []ArchTable{{ID: "users", Name: "Пользователи"}}}
	stored.Normalize()
	baseline := map[string]bool{"api": true, "users": true}
	reg := baselineRegistry(stored, baseline)
	if !strings.Contains(reg, "контейнер api «API» [Go]") || !strings.Contains(reg, "таблица users") || strings.Contains(reg, "cache") {
		t.Fatalf("registry: %s", reg)
	}
	fresh := &ArchModel{System: ArchNode{ID: "edu", Name: "Платформа"}, Containers: []ArchContainer{{ID: "gateway", Name: "Шлюз", Tech: "Kong"}}}
	fresh.Normalize()
	restored := guardBaseline(stored, fresh, baseline, "")
	if len(restored) != 2 || len(fresh.Tables) != 1 {
		t.Fatalf("restored=%v model=%+v", restored, fresh)
	}
	if baselineRegistry(stored, nil) != "" {
		t.Fatal("no baseline — no registry")
	}
}
