package archmodel

import "testing"

func TestTierOf(t *testing.T) {
	cases := map[string]int{
		"ui":       0,
		"actor":    0,
		"gateway":  1,
		"service":  2,
		"cache":    3,
		"queue":    3,
		"db":       4,
		"table":    4,
		"external": 5,
		"llm":      5,
		"нечто":    2,
	}
	for kind, want := range cases {
		if got := tierOf(kind); got != want {
			t.Errorf("tierOf(%q) = %d, want %d", kind, got, want)
		}
	}
}

// Пустая модель — пустой результат.
func TestAutoLayoutEmpty(t *testing.T) {
	if got := AutoLayout(nil, nil, LayoutTiers); len(got) != 0 {
		t.Errorf("AutoLayout(empty) = %v, want empty", got)
	}
}

// Режим tiers: клиенты выше сервисов, сервисы выше БД.
func TestAutoLayoutTiers(t *testing.T) {
	nodes := []LayoutNode{
		{ID: "ui", Kind: "ui"},
		{ID: "api", Kind: "service"},
		{ID: "db", Kind: "db"},
	}
	pos := AutoLayout(nodes, nil, LayoutTiers)
	if len(pos) != 3 {
		t.Fatalf("pos = %d, want 3", len(pos))
	}
	if pos["ui"].Y >= pos["api"].Y {
		t.Errorf("ui.Y = %v, want < api.Y = %v", pos["ui"].Y, pos["api"].Y)
	}
	if pos["api"].Y >= pos["db"].Y {
		t.Errorf("api.Y = %v, want < db.Y = %v", pos["api"].Y, pos["db"].Y)
	}
}

// Режим flow: ярусы по длинному пути в DAG.
func TestAutoLayoutFlow(t *testing.T) {
	nodes := []LayoutNode{
		{ID: "a", Kind: "service"},
		{ID: "b", Kind: "service"},
		{ID: "c", Kind: "service"},
	}
	edges := []LayoutEdge{{From: "a", To: "b"}, {From: "b", To: "c"}}
	pos := AutoLayout(nodes, edges, LayoutFlow)
	if pos["a"].Y >= pos["b"].Y {
		t.Errorf("a.Y = %v, want < b.Y = %v", pos["a"].Y, pos["b"].Y)
	}
	if pos["b"].Y >= pos["c"].Y {
		t.Errorf("b.Y = %v, want < c.Y = %v", pos["b"].Y, pos["c"].Y)
	}
}

// Цикл в связях не ломает раскладку (обратное ребро отбрасывается).
func TestAutoLayoutFlowCycle(t *testing.T) {
	nodes := []LayoutNode{
		{ID: "a", Kind: "service"},
		{ID: "b", Kind: "service"},
	}
	edges := []LayoutEdge{{From: "a", To: "b"}, {From: "b", To: "a"}}
	pos := AutoLayout(nodes, edges, LayoutFlow)
	if len(pos) != 2 {
		t.Fatalf("pos = %d, want 2", len(pos))
	}
	if pos["a"].Y == pos["b"].Y {
		t.Errorf("a and b must be on different tiers: %v", pos)
	}
}

// Детерминизм: одинаковый вход — одинаковый выход.
func TestAutoLayoutDeterministic(t *testing.T) {
	nodes := []LayoutNode{
		{ID: "ui", Kind: "ui"},
		{ID: "api", Kind: "service"},
		{ID: "worker", Kind: "service"},
		{ID: "db", Kind: "db"},
		{ID: "cache", Kind: "cache"},
	}
	edges := []LayoutEdge{
		{From: "ui", To: "api"},
		{From: "api", To: "db"},
		{From: "api", To: "cache"},
		{From: "api", To: "worker"},
	}
	for _, mode := range []LayoutMode{LayoutTiers, LayoutFlow} {
		a := AutoLayout(nodes, edges, mode)
		b := AutoLayout(nodes, edges, mode)
		for id, pa := range a {
			if pb := b[id]; pa != pb {
				t.Errorf("mode %s: pos[%s] differs: %v vs %v", mode, id, pa, pb)
			}
		}
	}
}

// Изолированные узлы не теряются.
func TestAutoLayoutIsolatedNodes(t *testing.T) {
	nodes := []LayoutNode{
		{ID: "a", Kind: "service"},
		{ID: "b", Kind: "service"},
		{ID: "lonely", Kind: "db"},
	}
	edges := []LayoutEdge{{From: "a", To: "b"}}
	pos := AutoLayout(nodes, edges, LayoutFlow)
	if len(pos) != 3 {
		t.Fatalf("pos = %d, want 3", len(pos))
	}
	if _, ok := pos["lonely"]; !ok {
		t.Error("isolated node must have a position")
	}
}

// Широкий ярус переносится на дополнительные строки.
func TestAutoLayoutWrapsWideBand(t *testing.T) {
	nodes := make([]LayoutNode, 0, 20)
	for i := 0; i < 20; i++ {
		nodes = append(nodes, LayoutNode{ID: string(rune('a' + i)), Kind: "service", Width: 200})
	}
	pos := AutoLayout(nodes, nil, LayoutTiers)
	// 20 узлов по 200 + 56 = 5120 > 2100 — должно быть несколько строк.
	ys := map[float64]bool{}
	for _, p := range pos {
		ys[p.Y] = true
	}
	if len(ys) < 2 {
		t.Errorf("expected multiple rows for wide band, got %d", len(ys))
	}
}

// Барицентр: узел ставится под связанным с ним.
func TestAutoLayoutBarycenter(t *testing.T) {
	nodes := []LayoutNode{
		{ID: "ui1", Kind: "ui"},
		{ID: "ui2", Kind: "ui"},
		{ID: "svc1", Kind: "service"},
		{ID: "svc2", Kind: "service"},
	}
	// svc2 связан с ui2 (правый), svc1 — с ui1 (левый).
	edges := []LayoutEdge{
		{From: "ui1", To: "svc1"},
		{From: "ui2", To: "svc2"},
	}
	pos := AutoLayout(nodes, edges, LayoutTiers)
	// svc1 должен быть левее svc2 (под своим ui).
	if pos["svc1"].X >= pos["svc2"].X {
		t.Errorf("svc1.X = %v, want < svc2.X = %v", pos["svc1"].X, pos["svc2"].X)
	}
}

// LayoutModelNodes и LayoutModelEdges собирают узлы и связи из модели.
func TestLayoutModelNodesEdges(t *testing.T) {
	m := &Model{
		Actors:     []Node{{ID: "user", Name: "Пользователь"}},
		Externals:  []Node{{ID: "ext", Name: "Внешняя"}},
		Containers: []Container{{ID: "api", Name: "API", Kind: KindService}},
		Tables:     []Table{{ID: "orders", Name: "Заказы"}},
		Relations:  []Rel{{From: "user", To: "api", Label: "Запрос"}},
	}
	nodes := LayoutModelNodes(m)
	if len(nodes) != 4 {
		t.Fatalf("nodes = %d, want 4", len(nodes))
	}
	edges := LayoutModelEdges(m)
	if len(edges) != 1 || edges[0].From != "user" || edges[0].To != "api" {
		t.Errorf("edges = %+v", edges)
	}
	// Раскладка модели не падает.
	pos := AutoLayout(nodes, edges, LayoutTiers)
	if len(pos) != 4 {
		t.Errorf("pos = %d, want 4", len(pos))
	}
}

// Nil-модель не паникует.
func TestLayoutModelNil(t *testing.T) {
	if got := LayoutModelNodes(nil); got != nil {
		t.Errorf("LayoutModelNodes(nil) = %v, want nil", got)
	}
	if got := LayoutModelEdges(nil); got != nil {
		t.Errorf("LayoutModelEdges(nil) = %v, want nil", got)
	}
}
