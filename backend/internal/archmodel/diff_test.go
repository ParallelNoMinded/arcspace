package archmodel

import (
	"testing"
)

func diffFixture() (*Model, *Model) {
	old := &Model{System: Node{ID: "edu", Name: "Платформа"},
		Actors:     []Node{{ID: "student", Name: "Студент"}},
		Containers: []Container{{ID: "api", Name: "API", Tech: "Go"}, {ID: "cache", Name: "Кэш", Tech: "Redis"}, {ID: "db", Name: "БД", Tech: "PostgreSQL"}},
		Relations:  []Rel{{From: "api", To: "cache", Label: "кэш", Protocol: "RESP"}, {From: "api", To: "db", Label: "данные", Protocol: "SQL"}},
		Tables:     []Table{{ID: "users", Name: "Пользователи", Fields: []Field{{Name: "id", Type: "uuid"}}}},
	}
	old.Normalize()
	next := old.Clone()
	next.Containers = []Container{{ID: "api", Name: "API", Tech: "Go 1.26"}, {ID: "db", Name: "БД", Tech: "PostgreSQL"}, {ID: "gw", Name: "Шлюз", Tech: "Kong"}}
	next.Relations = []Rel{{From: "gw", To: "api", Label: "прокси", Protocol: "HTTP"}, {From: "api", To: "db", Label: "данные", Protocol: "SQL"}}
	next.Normalize()
	return old, next
}

func TestDiffModels(t *testing.T) {
	old, next := diffFixture()
	chs := Diff(old, next, map[string]bool{"api": true})
	got := map[string]Change{}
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
	if Summarize(chs) != "добавлено 2, убрано 2, изменено 1" {
		t.Errorf("summary: %s", Summarize(chs))
	}
}

func TestMergeModelsAcceptsOnlySelected(t *testing.T) {
	old, next := diffFixture()
	// Принять: шлюз и его связь, удаление кэша; не принимать смену версии API.
	m := Merge(old, next, map[string]bool{"container:gw": true, "relation:gw->api": true, "container:cache": true})
	have := map[string]Container{}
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
	if len(Diff(old, Merge(old, next, nil), nil)) != 0 {
		t.Fatal("nothing accepted must keep the model")
	}
	all := map[string]bool{}
	for _, c := range Diff(old, next, nil) {
		all[c.ID] = true
	}
	if d := Diff(next, Merge(old, next, all), nil); len(d) != 0 {
		t.Fatalf("everything accepted must equal the proposal: %+v", d)
	}
}
