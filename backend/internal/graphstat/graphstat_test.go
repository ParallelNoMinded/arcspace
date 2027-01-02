package graphstat

import (
	"math"
	"testing"
)

func TestUnionFind(t *testing.T) {
	u := UnionFind{}
	u.Add("a")
	u.Add("b")
	u.Add("a") // повторно — no-op
	if len(u) != 2 {
		t.Errorf("len = %d, want 2", len(u))
	}
	u.Union("a", "b")
	if u.Find("a") != u.Find("b") {
		t.Error("после Union корни должны совпадать")
	}
	// Детерминированный корень — лексикографически меньший.
	if u.Find("a") != "a" {
		t.Errorf("корень = %q, want a", u.Find("a"))
	}
	// Union с самим собой — no-op.
	u.Union("a", "a")
	if u.Find("a") != "a" {
		t.Error("Union(a,a) не должен менять корень")
	}
}

func TestUnionFindKeys(t *testing.T) {
	u := UnionFind{"b": "b", "a": "a", "c": "c"}
	got := u.Keys()
	if len(got) != 3 || got[0] != "a" || got[2] != "c" {
		t.Errorf("Keys = %v", got)
	}
	if got := (UnionFind{}).Keys(); len(got) != 0 {
		t.Errorf("Keys(empty) = %v", got)
	}
}

func TestStatsEmpty(t *testing.T) {
	lcc, orphanFree, n, orphans := Stats(nil, nil)
	if lcc != 0 || orphanFree != 0 || n != 0 || orphans != nil {
		t.Errorf("Stats(nil) = %v %v %d %v", lcc, orphanFree, n, orphans)
	}
}

func TestStatsSingleNode(t *testing.T) {
	lcc, orphanFree, n, orphans := Stats([]Node{{ID: "api"}}, nil)
	if lcc != 1 || orphanFree != 1 || n != 1 || orphans != nil {
		t.Errorf("Stats(один узел) = %v %v %d %v", lcc, orphanFree, n, orphans)
	}
}

func TestStatsConnected(t *testing.T) {
	nodes := []Node{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	edges := [][2]string{{"a", "b"}, {"b", "c"}}
	lcc, orphanFree, n, orphans := Stats(nodes, edges)
	if n != 3 {
		t.Errorf("n = %d, want 3", n)
	}
	if math.Abs(lcc-1) > 1e-9 {
		t.Errorf("lcc = %v, want 1 (все связаны)", lcc)
	}
	if math.Abs(orphanFree-1) > 1e-9 {
		t.Errorf("orphanFree = %v, want 1", orphanFree)
	}
	if len(orphans) != 0 {
		t.Errorf("orphans = %v, want пусто", orphans)
	}
}

func TestStatsOrphans(t *testing.T) {
	nodes := []Node{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	edges := [][2]string{{"a", "b"}}
	lcc, orphanFree, n, orphans := Stats(nodes, edges)
	if n != 3 {
		t.Errorf("n = %d, want 3", n)
	}
	if math.Abs(lcc-2.0/3.0) > 1e-9 {
		t.Errorf("lcc = %v, want 2/3", lcc)
	}
	if math.Abs(orphanFree-2.0/3.0) > 1e-9 {
		t.Errorf("orphanFree = %v, want 2/3", orphanFree)
	}
	if len(orphans) != 1 || orphans[0] != "c" {
		t.Errorf("orphans = %v, want [c]", orphans)
	}
}

func TestStatsLabelMerge(t *testing.T) {
	// Один элемент в двух схемах: id в одной = label в другой.
	nodes := []Node{
		{ID: "api_service", Label: "API"},
		{ID: "api", Label: "api"},
	}
	edges := [][2]string{{"api", "api_service"}}
	_, _, n, _ := Stats(nodes, edges)
	if n != 1 {
		t.Errorf("n = %d, want 1 (элементы склеены по label/id)", n)
	}
}

func TestStatsEdgeToUnknown(t *testing.T) {
	// Ребро на неизвестный узел игнорируется.
	nodes := []Node{{ID: "a"}, {ID: "b"}}
	edges := [][2]string{{"a", "unknown"}}
	_, _, n, orphans := Stats(nodes, edges)
	if n != 2 {
		t.Errorf("n = %d, want 2", n)
	}
	if len(orphans) != 2 {
		t.Errorf("orphans = %v, want 2 (ребро на unknown не считается)", orphans)
	}
}

func TestStatsOrphanName(t *testing.T) {
	// Сирота с label — имя «id «label»».
	nodes := []Node{{ID: "api", Label: "API-сервис"}, {ID: "web", Label: "Web"}}
	_, _, _, orphans := Stats(nodes, nil)
	if len(orphans) != 2 {
		t.Fatalf("orphans = %v", orphans)
	}
	found := false
	for _, o := range orphans {
		if o == "api «API-сервис»" {
			found = true
		}
	}
	if !found {
		t.Errorf("orphans = %v, want «api «API-сервис»»", orphans)
	}
}
