// Package pgstore keeps alerts in PostgreSQL.
package pgstore

import (
	"context"
	"time"

	"arcspace/backend/internal/alerting"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Schema is the migration of the alerts table. One open alert per key.
const Schema = `
CREATE TABLE IF NOT EXISTS alerts (
    id           BIGSERIAL PRIMARY KEY,
    key          TEXT NOT NULL,
    rule_id      TEXT NOT NULL,
    severity     TEXT NOT NULL,
    title        TEXT NOT NULL,
    detail       TEXT NOT NULL DEFAULT '',
    link         TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'firing',
    fired_at     TIMESTAMPTZ NOT NULL,
    last_seen_at TIMESTAMPTZ NOT NULL,
    resolved_at  TIMESTAMPTZ,
    ack_by       TEXT NOT NULL DEFAULT '',
    ack_at       TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_alerts_open_key ON alerts(key) WHERE status = 'firing';
CREATE INDEX IF NOT EXISTS idx_alerts_fired_at ON alerts(fired_at DESC);
`

// Store is the PostgreSQL alerting.Store.
type Store struct{ pool *pgxpool.Pool }

// New creates the store.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) Fire(ctx context.Context, sig alerting.Signal, at time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO alerts (key, rule_id, severity, title, detail, link, status, fired_at, last_seen_at)
		VALUES ($1, $2, $3, $4, $5, $6, 'firing', $7, $7)
		ON CONFLICT (key) WHERE status = 'firing'
		DO UPDATE SET severity = EXCLUDED.severity, title = EXCLUDED.title, detail = EXCLUDED.detail,
		              link = EXCLUDED.link, last_seen_at = EXCLUDED.last_seen_at`,
		sig.Key, sig.RuleID, sig.Severity, sig.Title, sig.Detail, sig.Link, at)
	return err
}

func (s *Store) Resolve(ctx context.Context, key string, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE alerts SET status = 'resolved', resolved_at = $2 WHERE key = $1 AND status = 'firing'`, key, at)
	return err
}

func (s *Store) Ack(ctx context.Context, id int64, by string, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE alerts SET ack_by = $2, ack_at = $3 WHERE id = $1`, id, by, at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return alerting.ErrNotFound
	}
	return nil
}

func (s *Store) List(ctx context.Context, limit int, withResolved bool) ([]alerting.Alert, error) {
	if limit <= 0 {
		limit = 1000
	}
	q := `SELECT id, key, rule_id, severity, title, detail, link, status, fired_at, last_seen_at, resolved_at, ack_by, ack_at FROM alerts`
	if !withResolved {
		q += ` WHERE status = 'firing'`
	}
	q += ` ORDER BY (status = 'firing') DESC, fired_at DESC LIMIT $1`
	rows, err := s.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []alerting.Alert{}
	for rows.Next() {
		var a alerting.Alert
		if err := rows.Scan(&a.ID, &a.Key, &a.RuleID, &a.Severity, &a.Title, &a.Detail, &a.Link, &a.Status,
			&a.FiredAt, &a.LastSeenAt, &a.ResolvedAt, &a.AckBy, &a.AckAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
