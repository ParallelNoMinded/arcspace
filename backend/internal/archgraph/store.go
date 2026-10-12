package archgraph

import (
	"context"
	"errors"
	"time"
)

// Revision is a saved snapshot of a project graph.
type Revision struct {
	ProjectID string    `json:"projectId"`
	Rev       int       `json:"rev"`
	Graph     Graph     `json:"graph,omitempty"`
	Author    string    `json:"author,omitempty"`
	Reason    string    `json:"reason,omitempty"` // what produced it: analysis, regenerate c2, feedback…
	Baseline  bool      `json:"baseline"`
	Nodes     int       `json:"nodes"`
	Edges     int       `json:"edges"`
	CreatedAt time.Time `json:"createdAt"`
}

var ErrNotFound = errors.New("archgraph: revision not found")

// Store persists graph revisions. Implementations: pgstore (PostgreSQL);
// another backend only has to satisfy this interface.
type Store interface {
	// Save stores g as the next revision and returns its number. A graph equal
	// to the latest revision is not stored again (the latest number returns).
	Save(ctx context.Context, projectID string, g Graph, author, reason string) (int, error)
	// Get returns a revision; rev 0 means the latest.
	Get(ctx context.Context, projectID string, rev int) (Revision, error)
	// Baseline returns the accepted baseline revision.
	Baseline(ctx context.Context, projectID string) (Revision, error)
	SetBaseline(ctx context.Context, projectID string, rev int) error
	// List returns revision headers (without graphs), newest first.
	List(ctx context.Context, projectID string, limit int) ([]Revision, error)
}
