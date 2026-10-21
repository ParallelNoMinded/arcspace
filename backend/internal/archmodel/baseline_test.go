package archmodel

import (
	"reflect"
	"strings"
	"testing"
)

func TestGuardBaseline(t *testing.T) {
	before := &Model{
		System: Node{ID: "edu", Name: "Платформа"},
		Containers: []Container{
			{ID: "api", Name: "API-сервис", Tech: "FastAPI", Kind: KindService},
			{ID: "gateway", Name: "API Gateway", Tech: "Envoy", Kind: KindService},
			{ID: "cache", Name: "Кэш", Tech: "Redis", Kind: KindCache},
			{ID: "worker", Name: "Воркер", Tech: "Python", Kind: KindService},
		},
		Relations: []Rel{{From: "gateway", To: "api", Label: "Проксирует", Protocol: "HTTPS"}},
		Tables:    []Table{{ID: "grades", Name: "Оценки"}},
	}
	before.Normalize()
	after := before.Clone()
	after.Containers = []Container{
		{ID: "api", Name: "API-сервис", Tech: "FastAPI", Kind: KindService},
		{ID: "cache", Name: "Очередь", Tech: "Redis Streams", Kind: KindQueue},
		{ID: "search", Name: "Поиск", Tech: "Managed RAG", Kind: KindService},
	}
	after.Relations = nil
	after.Tables = nil
	after.Normalize()
	baseline := map[string]bool{"api": true, "gateway": true, "cache": true, "worker": true, "grades": true}

	restored := GuardBaseline(before, after, baseline, "Убери воркер, задачи выполняет API")
	if !reflect.DeepEqual(restored, []string{"cache", "gateway", "grades"}) {
		t.Fatalf("restored = %v", restored)
	}
	c, _ := after.ContainerByID("cache")
	if c.Kind != KindCache || c.Tech != "Redis" {
		t.Errorf("cache not reverted: %+v", c)
	}
	if _, ok := after.ContainerByID("worker"); ok {
		t.Error("worker removed by feedback must stay removed")
	}
	if _, ok := after.ContainerByID("search"); !ok {
		t.Error("new element must be kept")
	}
	if len(after.Relations) != 1 || after.Relations[0].From != "gateway" {
		t.Errorf("gateway relation not restored: %+v", after.Relations)
	}
	if GuardBaseline(before, after, nil, "") != nil {
		t.Error("no baseline — no guard")
	}
}

// «С нуля» при зафиксированной базе: реестр требует сохранить элементы базы,
// а если новая модель всё же их потеряла — защита возвращает их.
func TestFreshModelKeepsBaseline(t *testing.T) {
	stored := &Model{System: Node{ID: "edu", Name: "Платформа"},
		Containers: []Container{{ID: "api", Name: "API", Tech: "Go"}, {ID: "cache", Name: "Кэш", Tech: "Redis"}},
		Tables:     []Table{{ID: "users", Name: "Пользователи"}}}
	stored.Normalize()
	baseline := map[string]bool{"api": true, "users": true}
	reg := BaselineRegistry(stored, baseline)
	if !strings.Contains(reg, "контейнер api «API» [Go]") || !strings.Contains(reg, "таблица users") || strings.Contains(reg, "cache") {
		t.Fatalf("registry: %s", reg)
	}
	fresh := &Model{System: Node{ID: "edu", Name: "Платформа"}, Containers: []Container{{ID: "gateway", Name: "Шлюз", Tech: "Kong"}}}
	fresh.Normalize()
	restored := GuardBaseline(stored, fresh, baseline, "")
	if len(restored) != 2 || len(fresh.Tables) != 1 {
		t.Fatalf("restored=%v model=%+v", restored, fresh)
	}
	if BaselineRegistry(stored, nil) != "" {
		t.Fatal("no baseline — no registry")
	}
}
