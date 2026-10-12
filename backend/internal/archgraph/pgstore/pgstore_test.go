package pgstore

// Интеграционный тест: TEST_DATABASE_URL=postgres://… go test ./internal/archgraph/pgstore
// Без переменной — пропуск.

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"arcspace/backend/internal/archgraph"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestStoreRevisions(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // registered first, runs last
	if _, err := pool.Exec(ctx, Schema); err != nil {
		t.Fatal(err)
	}
	project := "pgstore-test-" + time.Now().Format("150405.000000")
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM arch_graph_revisions WHERE project_id=$1`, project)
	})
	s := New(pool)

	g1 := archgraph.Graph{Nodes: []archgraph.Node{{ID: "container:api", Kind: archgraph.KindContainer, Label: "API"}}}
	r1, err := s.Save(ctx, project, g1, "a@x", "analysis")
	if err != nil || r1 != 1 {
		t.Fatalf("save 1: %d %v", r1, err)
	}
	if r, _ := s.Save(ctx, project, g1, "a@x", "again"); r != 1 {
		t.Fatalf("same graph stored as a new revision %d", r)
	}
	g2 := archgraph.Graph{Nodes: append(g1.Nodes, archgraph.Node{ID: "store:db", Kind: archgraph.KindStore, Label: "DB"})}
	if r, err := s.Save(ctx, project, g2, "a@x", "c2"); err != nil || r != 2 {
		t.Fatalf("save 2: %d %v", r, err)
	}
	if _, err := s.Baseline(ctx, project); !errors.Is(err, archgraph.ErrNotFound) {
		t.Fatalf("baseline before set: %v", err)
	}
	if err := s.SetBaseline(ctx, project, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.SetBaseline(ctx, project, 2); err != nil {
		t.Fatal(err)
	}
	base, err := s.Baseline(ctx, project)
	if err != nil || base.Rev != 2 || len(base.Graph.Nodes) != 2 {
		t.Fatalf("baseline = %+v, %v", base, err)
	}
	list, err := s.List(ctx, project, 10)
	if err != nil || len(list) != 2 || list[0].Rev != 2 || list[1].Baseline {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if latest, err := s.Get(ctx, project, 0); err != nil || latest.Rev != 2 {
		t.Fatalf("latest = %+v, %v", latest, err)
	}
}
