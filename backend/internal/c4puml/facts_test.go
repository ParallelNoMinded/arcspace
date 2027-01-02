package c4puml

import (
	"strings"
	"testing"
)

func TestFactsPresentCount(t *testing.T) {
	// Пустые артефакты — 0.
	if got := (Facts{}).PresentCount(); got != 0 {
		t.Errorf("PresentCount(empty) = %d, want 0", got)
	}
	// Все 7 — 7.
	all := Facts{
		C1: Diagram{Present: true}, C2: Diagram{Present: true}, C3: Diagram{Present: true},
		Deploy: Diagram{Present: true}, Seq: SeqDiagram{Present: true},
		ER: ERDiagram{Present: true}, API: APISpec{Present: true},
	}
	if got := all.PresentCount(); got != 7 {
		t.Errorf("PresentCount(all) = %d, want 7", got)
	}
	// Часть — считает только присутствующие.
	part := Facts{C1: Diagram{Present: true}, ER: ERDiagram{Present: true}}
	if got := part.PresentCount(); got != 2 {
		t.Errorf("PresentCount(part) = %d, want 2", got)
	}
}

func TestElemsOfKind(t *testing.T) {
	es := []Elem{
		{ID: "user", Kind: KindActor},
		{ID: "api", Kind: KindContainer},
		{ID: "db", Kind: KindContainer},
		{ID: "bank", Kind: KindExternal},
	}
	got := ElemsOfKind(es, KindContainer)
	if len(got) != 2 || got[0].ID != "api" || got[1].ID != "db" {
		t.Errorf("ElemsOfKind(container) = %+v", got)
	}
	// Несколько видов.
	got = ElemsOfKind(es, KindActor, KindExternal)
	if len(got) != 2 {
		t.Errorf("ElemsOfKind(actor, external) = %+v", got)
	}
	// Нет совпадений — пусто.
	if got := ElemsOfKind(es, KindNode); len(got) != 0 {
		t.Errorf("ElemsOfKind(node) = %+v, want empty", got)
	}
	// Пустой вход.
	if got := ElemsOfKind(nil, KindContainer); len(got) != 0 {
		t.Errorf("ElemsOfKind(nil) = %+v", got)
	}
}

func TestElemMatch(t *testing.T) {
	// Совпал id.
	if !ElemMatch(Elem{ID: "api"}, Elem{ID: "api"}) {
		t.Error("одинаковый id должен совпадать")
	}
	// Совпал label.
	if !ElemMatch(Elem{ID: "api_service", Label: "API-сервис"}, Elem{ID: "api", Label: "API-сервис"}) {
		t.Error("одинаковый label должен совпадать")
	}
	// id одной схемы = label другой.
	if !ElemMatch(Elem{ID: "api"}, Elem{ID: "gw", Label: "api"}) {
		t.Error("id одной = label другой должен совпадать")
	}
	// Разные элементы.
	if ElemMatch(Elem{ID: "api", Label: "API"}, Elem{ID: "web", Label: "Web"}) {
		t.Error("разные элементы не должны совпадать")
	}
	// Пустые id/label не совпадают.
	if ElemMatch(Elem{}, Elem{}) {
		t.Error("пустые элементы не должны совпадать")
	}
}

func TestElemName(t *testing.T) {
	// label отличается от id — оба.
	if got := ElemName(Elem{ID: "api", Label: "API-сервис"}); got != "api «API-сервис»" {
		t.Errorf("ElemName = %q", got)
	}
	// label совпадает с id — только id.
	if got := ElemName(Elem{ID: "api", Label: "api"}); got != "api" {
		t.Errorf("ElemName = %q, want api", got)
	}
	// Нет label — только id.
	if got := ElemName(Elem{ID: "api"}); got != "api" {
		t.Errorf("ElemName = %q, want api", got)
	}
}

func TestCoverElems(t *testing.T) {
	src := []Elem{{ID: "api", Label: "API"}, {ID: "web", Label: "Web"}, {ID: "db", Label: "БД"}}
	dst := []Elem{{ID: "api", Label: "API"}, {ID: "web", Label: "Web"}}
	num, den, misses := CoverElems(src, dst)
	if num != 2 || den != 3 {
		t.Errorf("CoverElems = %d/%d, want 2/3", num, den)
	}
	if len(misses) != 1 || !strings.Contains(misses[0], "db") {
		t.Errorf("misses = %v, want db", misses)
	}
	// Дубликаты в src считаются один раз.
	num, den, _ = CoverElems([]Elem{{ID: "api"}, {ID: "api"}}, []Elem{{ID: "api"}})
	if num != 1 || den != 1 {
		t.Errorf("дубликаты: %d/%d, want 1/1", num, den)
	}
	// Пустой src.
	num, den, misses = CoverElems(nil, dst)
	if num != 0 || den != 0 || len(misses) != 0 {
		t.Errorf("пустой src: %d/%d %v", num, den, misses)
	}
	// Пустой dst — все потеряны.
	num, den, misses = CoverElems(src, nil)
	if num != 0 || den != 3 || len(misses) != 3 {
		t.Errorf("пустой dst: %d/%d %v", num, den, misses)
	}
	// misses отсортированы.
	_, _, misses = CoverElems([]Elem{{ID: "zzz"}, {ID: "aaa"}}, nil)
	if len(misses) == 2 && misses[0] != "aaa" {
		t.Errorf("misses не отсортированы: %v", misses)
	}
}

func TestSortedKeysFacts(t *testing.T) {
	got := SortedKeys(map[string]bool{"b": true, "a": true, "c": true})
	if len(got) != 3 || got[0] != "a" || got[2] != "c" {
		t.Errorf("SortedKeys = %v", got)
	}
	if got := SortedKeys(nil); len(got) != 0 {
		t.Errorf("SortedKeys(nil) = %v", got)
	}
}
