package archgraph

import (
	"strings"
	"testing"
)

func sample() Graph {
	b := NewBuilder()
	prd := Provenance{Source: SourcePRD, Ref: "§7.1"}
	sys := b.Node(Node{ID: NodeID(KindSystem, "edu"), Kind: KindSystem, Label: "Платформа"})
	api := b.Node(Node{ID: NodeID(KindContainer, "api"), Kind: KindContainer, Label: "API", Props: map[string]string{"tech": "FastAPI"}, Provenance: prd})
	db := b.Node(Node{ID: NodeID(KindStore, "db"), Kind: KindStore, Label: "PostgreSQL", Provenance: prd})
	gw := b.Node(Node{ID: NodeID(KindContainer, "gateway"), Kind: KindContainer, Label: "Gateway"}) // без источника
	b.Edge(Edge{From: sys, To: api, Kind: EdgeContains})
	b.Edge(Edge{From: sys, To: db, Kind: EdgeContains})
	b.Edge(Edge{From: sys, To: gw, Kind: EdgeContains})
	b.Edge(Edge{From: api, To: db, Kind: EdgeCalls, Props: map[string]string{"protocol": "SQL"}})
	st := b.Node(Node{ID: NodeID(KindStory, "s1"), Kind: KindStory, Label: "Утверждение оценки", Provenance: prd})
	t := b.Node(Node{ID: NodeID(KindTask, "t1"), Kind: KindTask, Label: "Эндпоинт"})
	b.Edge(Edge{From: st, To: t, Kind: EdgeContains})
	b.Edge(Edge{From: t, To: api, Kind: EdgeRealizes})
	return b.Graph()
}

func TestValidate(t *testing.T) {
	fs := Validate(sample())
	var got []string
	for _, f := range fs {
		got = append(got, f.Class+": "+f.Message)
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"hallucination: Контейнер «Gateway» без источника",
		"business_design_gap: История «Утверждение оценки» не реализована",
		"design_wbs_gap: Контейнер «Gateway» без задач",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in\n%s", want, all)
		}
	}
	if strings.Contains(all, "«API» без задач") {
		t.Errorf("API has a task:\n%s", all)
	}
}

func TestValidateBrokenEdge(t *testing.T) {
	g := sample()
	g.Edges = append(g.Edges, Edge{From: NodeID(KindContainer, "api"), To: NodeID(KindTable, "ghost"), Kind: EdgeCalls})
	fs := Validate(g)
	if fs[0].Class != ClassIntegrity {
		t.Fatalf("first finding = %+v", fs[0])
	}
}

func TestDiffNormalAndAbnormal(t *testing.T) {
	base := sample()
	b := NewBuilder()
	for _, n := range base.Nodes {
		switch n.ID {
		case NodeID(KindStore, "db"):
			n.Props = map[string]string{"role": "queue"} // смена роли без решения
		case NodeID(KindContainer, "gateway"):
			continue // удалён без решения
		}
		b.Node(n)
	}
	for _, e := range base.Edges {
		b.Edge(e)
	}
	b.Node(Node{ID: NodeID(KindDecision, "adr3"), Kind: KindDecision, Label: "Managed RAG", Status: StatusAccepted, Provenance: Provenance{Ref: "ADR-003"}})
	b.Node(Node{ID: NodeID(KindStore, "rag"), Kind: KindStore, Label: "Managed RAG", Provenance: Provenance{Source: SourceDecision, Ref: "ADR-003"}})
	b.Node(Node{ID: NodeID(KindStore, "cache"), Kind: KindStore, Label: "Redis"}) // появился без решения
	cs := Diff(base, b.Graph())

	find := func(id string) Change {
		for _, c := range cs {
			if c.NodeID == id {
				return c
			}
		}
		t.Fatalf("no change for %s in %v", id, cs)
		return Change{}
	}
	if c := find(NodeID(KindStore, "rag")); c.Op != "added" || !c.Normal || c.Reason != NodeID(KindDecision, "adr3") {
		t.Errorf("rag: %+v", c)
	}
	if c := find(NodeID(KindStore, "cache")); c.Normal {
		t.Errorf("cache added without a decision must be abnormal: %+v", c)
	}
	if c := find(NodeID(KindContainer, "gateway")); c.Op != "removed" || c.Normal {
		t.Errorf("gateway: %+v", c)
	}
	if c := find(NodeID(KindStore, "db")); c.Field != "role" || c.Normal {
		t.Errorf("db: %+v", c)
	}
	sum := Summarize(cs)
	if len(sum) == 0 {
		t.Fatal("empty summary")
	}
}

func TestImpact(t *testing.T) {
	ix := sample().Index()
	got := ix.Impact(NodeID(KindStory, "s1"))
	want := []string{NodeID(KindContainer, "api"), NodeID(KindStore, "db"), NodeID(KindTask, "t1")}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("impact = %v, want %v", got, want)
	}
}
