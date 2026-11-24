// Package pgstore keeps archgraph revisions in PostgreSQL: one JSONB snapshot
// per revision (a project graph is hundreds of nodes, so snapshots are cheap
// and every revision stays self-contained for diffs).
package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"arcspace/backend/internal/archgraph"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Schema is the table the store needs; the server runs it as a migration.
const Schema = `
CREATE TABLE IF NOT EXISTS arch_graph_revisions (
    project_id TEXT NOT NULL,
    rev INT NOT NULL,
    graph JSONB NOT NULL,
    author TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL DEFAULT '',
    baseline BOOLEAN NOT NULL DEFAULT FALSE,
    nodes INT NOT NULL DEFAULT 0,
    edges INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (project_id, rev)
);
CREATE UNIQUE INDEX IF NOT EXISTS arch_graph_revisions_baseline
    ON arch_graph_revisions (project_id) WHERE baseline;
`

type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var _ archgraph.Store = (*Store)(nil)

func (s *Store) Save(ctx context.Context, projectID string, g archgraph.Graph, author, reason string) (int, error) {
	raw, err := json.Marshal(g)
	if err != nil {
		return 0, err
	}
	for attempt := 0; attempt < 3; attempt++ {
		var last int
		var lastGraph []byte
		err := s.pool.QueryRow(ctx,
			`SELECT rev, graph::text FROM arch_graph_revisions WHERE project_id=$1 ORDER BY rev DESC LIMIT 1`, projectID).
			Scan(&last, &lastGraph)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return 0, err
		}
		if err == nil && sameGraph(lastGraph, raw) {
			return last, nil
		}
		var rev int
		err = s.pool.QueryRow(ctx,
			`INSERT INTO arch_graph_revisions (project_id, rev, graph, author, reason, nodes, edges)
			 VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING RETURNING rev`,
			projectID, last+1, string(raw), author, reason, len(g.Nodes), len(g.Edges)).Scan(&rev) // string: the simple-protocol pool sends []byte as bytea
		if err == nil {
			return rev, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return 0, err
		}
		// A concurrent save took this number: read the latest again.
	}
	return 0, fmt.Errorf("archgraph: concurrent saves for project %s", projectID)
}

// sameGraph compares JSON documents semantically (JSONB reorders keys).
func sameGraph(a, b []byte) bool {
	var x, y archgraph.Graph
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ra, _ := json.Marshal(x)
	rb, _ := json.Marshal(y)
	return string(ra) == string(rb)
}

func (s *Store) Get(ctx context.Context, projectID string, rev int) (archgraph.Revision, error) {
	q := `SELECT rev, graph, author, reason, baseline, nodes, edges, created_at FROM arch_graph_revisions
	      WHERE project_id=$1 AND ($2 = 0 OR rev = $2) ORDER BY rev DESC LIMIT 1`
	return s.one(ctx, q, projectID, rev)
}

func (s *Store) Baseline(ctx context.Context, projectID string) (archgraph.Revision, error) {
	q := `SELECT rev, graph, author, reason, baseline, nodes, edges, created_at FROM arch_graph_revisions
	      WHERE project_id=$1 AND baseline LIMIT 1`
	return s.one(ctx, q, projectID)
}

func (s *Store) one(ctx context.Context, q string, args ...any) (archgraph.Revision, error) {
	r := archgraph.Revision{ProjectID: args[0].(string)}
	var raw []byte
	err := s.pool.QueryRow(ctx, q, args...).Scan(&r.Rev, &raw, &r.Author, &r.Reason, &r.Baseline, &r.Nodes, &r.Edges, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, archgraph.ErrNotFound
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(raw, &r.Graph); err != nil {
		return r, fmt.Errorf("archgraph: decode revision %d: %w", r.Rev, err)
	}
	return r, nil
}

func (s *Store) SetBaseline(ctx context.Context, projectID string, rev int) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `UPDATE arch_graph_revisions SET baseline=FALSE WHERE project_id=$1 AND baseline`, projectID); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE arch_graph_revisions SET baseline=TRUE WHERE project_id=$1 AND rev=$2`, projectID, rev)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return archgraph.ErrNotFound
	}
	return tx.Commit(ctx)
}

func (s *Store) List(ctx context.Context, projectID string, limit int) ([]archgraph.Revision, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx,
		`SELECT rev, author, reason, baseline, nodes, edges, created_at FROM arch_graph_revisions
		 WHERE project_id=$1 ORDER BY rev DESC LIMIT $2`, projectID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []archgraph.Revision{}
	for rows.Next() {
		r := archgraph.Revision{ProjectID: projectID}
		if err := rows.Scan(&r.Rev, &r.Author, &r.Reason, &r.Baseline, &r.Nodes, &r.Edges, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
