package api

import (
	"testing"
)

func diffFixture() (*ArchModel, *ArchModel) {
	old := &ArchModel{System: ArchNode{ID: "edu", Name: "Платформа"},
		Actors:     []ArchNode{{ID: "student", Name: "Студент"}},
		Containers: []ArchContainer{{ID: "api", Name: "API", Tech: "Go"}, {ID: "cache", Name: "Кэш", Tech: "Redis"}, {ID: "db", Name: "БД", Tech: "PostgreSQL"}},
		Relations:  []ArchRel{{From: "api", To: "cache", Label: "кэш", Protocol: "RESP"}, {From: "api", To: "db", Label: "данные", Protocol: "SQL"}},
		Tables:     []ArchTable{{ID: "users", Name: "Пользователи", Fields: []ArchField{{Name: "id", Type: "uuid"}}}},
	}
	old.Normalize()
	next := old.clone()
	next.Containers = []ArchContainer{{ID: "api", Name: "API", Tech: "Go 1.26"}, {ID: "db", Name: "БД", Tech: "PostgreSQL"}, {ID: "gw", Name: "Шлюз", Tech: "Kong"}}
	next.Relations = []ArchRel{{From: "gw", To: "api", Label: "прокси", Protocol: "HTTP"}, {From: "api", To: "db", Label: "данные", Protocol: "SQL"}}
	next.Normalize()
	return old, next
}

func TestDiffModels(t *testing.T) {
	old, next := diffFixture()
	chs := diffModels(old, next, map[string]bool{"api": true})
	got := map[string]ModelChange{}
	for _, c := range chs {
		got[c.ID] = c
	}
	if got["container:api"].Op != "changed" || !got["container:api"].Baseline {
		t.Errorf("api: %+v", got["container:api"])
	}
	if got["container:cache"].Op != "removed" || got["container:gw"].Op != "added" {
		t.Errorf("cache/gw: %+v %+v", got["container:cache"], got["container:gw"])
	}
	if got["relation:api->cache"].Op != "removed" || got["relation:gw->api"].Op != "added" {
		t.Errorf("relations: %+v", chs)
	}
	if _, ok := got["container:db"]; ok {
		t.Error("unchanged element reported")
	}
	if summarizeChanges(chs) != "добавлено 2, убрано 2, изменено 1" {
		t.Errorf("summary: %s", summarizeChanges(chs))
	}
}

func TestMergeModelsAcceptsOnlySelected(t *testing.T) {
	old, next := diffFixture()
	// Принять: шлюз и его связь, удаление кэша; не принимать смену версии API.
	m := mergeModels(old, next, map[string]bool{"container:gw": true, "relation:gw->api": true, "container:cache": true})
	have := map[string]ArchContainer{}
	for _, c := range m.Containers {
		have[c.ID] = c
	}
	if _, ok := have["gw"]; !ok {
		t.Fatal("accepted addition missing")
	}
	if _, ok := have["cache"]; ok {
		t.Fatal("accepted removal not applied")
	}
	if have["api"].Tech != "Go" {
		t.Fatalf("rejected change applied: %+v", have["api"])
	}
	for _, r := range m.Relations {
		if r.To == "cache" {
			t.Fatal("relation of a removed container kept")
		}
	}
	if len(diffModels(old, mergeModels(old, next, nil), nil)) != 0 {
		t.Fatal("nothing accepted must keep the model")
	}
	all := map[string]bool{}
	for _, c := range diffModels(old, next, nil) {
		all[c.ID] = true
	}
	if d := diffModels(next, mergeModels(old, next, all), nil); len(d) != 0 {
		t.Fatalf("everything accepted must equal the proposal: %+v", d)
	}
}
