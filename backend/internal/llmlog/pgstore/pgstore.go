// Package pgstore keeps the LLM call history in PostgreSQL. Writes are
// asynchronous and batched: a slow database never slows an LLM call down, and
// on overflow calls are dropped (counted) rather than blocking.
package pgstore

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"arcspace/backend/internal/llmlog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Schema is the migration of the history table.
const Schema = `
CREATE TABLE IF NOT EXISTS llm_calls (
    id                BIGSERIAL PRIMARY KEY,
    at                TIMESTAMPTZ NOT NULL,
    provider          TEXT NOT NULL DEFAULT '',
    model             TEXT NOT NULL DEFAULT '',
    purpose           TEXT NOT NULL DEFAULT '',
    prompt_version    TEXT NOT NULL DEFAULT '',
    outcome           TEXT NOT NULL DEFAULT 'ok',
    error             TEXT NOT NULL DEFAULT '',
    duration_ms       BIGINT NOT NULL DEFAULT 0,
    prompt_tokens     INT NOT NULL DEFAULT 0,
    completion_tokens INT NOT NULL DEFAULT 0,
    cost_usd          DOUBLE PRECISION NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_llm_calls_at ON llm_calls(at DESC);
CREATE INDEX IF NOT EXISTS idx_llm_calls_model_at ON llm_calls(model, at DESC);
`

// AttributionSchema is the additive migration that ties each call to the
// project, user and job it was spent on (FinOps B4). Idempotent.
const AttributionSchema = `
ALTER TABLE llm_calls ADD COLUMN IF NOT EXISTS project_id TEXT NOT NULL DEFAULT '';
ALTER TABLE llm_calls ADD COLUMN IF NOT EXISTS user_email TEXT NOT NULL DEFAULT '';
ALTER TABLE llm_calls ADD COLUMN IF NOT EXISTS job_id     TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_llm_calls_project_at ON llm_calls(project_id, at DESC) WHERE project_id <> '';
CREATE INDEX IF NOT EXISTS idx_llm_calls_job ON llm_calls(job_id) WHERE job_id <> '';
`

// columnNames are the columns of a call, in the order of row().
var columnNames = []string{"at", "provider", "model", "purpose", "prompt_version", "outcome", "error", "duration_ms",
	"prompt_tokens", "completion_tokens", "cost_usd", "project_id", "user_email", "job_id"}

var columns = strings.Join(columnNames, ", ")

func row(c llmlog.Call) []any {
	return []any{c.At, c.Provider, c.Model, c.Purpose, c.PromptVersion, c.Outcome, c.Error, c.DurationMs,
		c.PromptTokens, c.CompletionTokens, c.CostUSD, c.ProjectID, c.User, c.JobID}
}

func scanTargets(c *llmlog.Call) []any {
	return []any{&c.At, &c.Provider, &c.Model, &c.Purpose, &c.PromptVersion, &c.Outcome, &c.Error, &c.DurationMs,
		&c.PromptTokens, &c.CompletionTokens, &c.CostUSD, &c.ProjectID, &c.User, &c.JobID}
}

const (
	bufferSize = 2000
	batchSize  = 200
	flushEvery = 2 * time.Second
	// Retention — calls older than this are deleted once a day.
	Retention = 30 * 24 * time.Hour
)

// Store is the PostgreSQL llmlog.Store.
type Store struct {
	pool    *pgxpool.Pool
	ch      chan llmlog.Call
	dropped atomic.Int64
}

// New creates the store; Run must be started to persist recorded calls.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, ch: make(chan llmlog.Call, bufferSize)}
}

// Record queues the call; drops it when the buffer is full.
func (s *Store) Record(c llmlog.Call) {
	select {
	case s.ch <- c:
	default:
		if s.dropped.Add(1)%100 == 1 {
			slog.Warn("llmlog: buffer full, calls dropped", "dropped", s.dropped.Load())
		}
	}
}

// Run writes queued calls in batches until ctx is done.
func (s *Store) Run(ctx context.Context) {
	tick := time.NewTicker(flushEvery)
	defer tick.Stop()
	lastCleanup := time.Time{}
	var batch []llmlog.Call
	flush := func() {
		if len(batch) == 0 {
			return
		}
		wctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := s.insert(wctx, batch); err != nil {
			slog.Warn("llmlog: write failed", "calls", len(batch), "error", err)
		}
		cancel()
		batch = batch[:0]
	}
	for {
		select {
		case <-ctx.Done():
			for {
				select {
				case c := <-s.ch:
					batch = append(batch, c)
				default:
					flush()
					return
				}
			}
		case c := <-s.ch:
			batch = append(batch, c)
			if len(batch) >= batchSize {
				flush()
			}
		case <-tick.C:
			flush()
			if time.Since(lastCleanup) > 24*time.Hour {
				lastCleanup = time.Now()
				if _, err := s.pool.Exec(ctx, `DELETE FROM llm_calls WHERE at < $1`, time.Now().Add(-Retention)); err != nil {
					slog.Warn("llmlog: cleanup failed", "error", err)
				}
			}
		}
	}
}

func (s *Store) insert(ctx context.Context, calls []llmlog.Call) error {
	rows := make([][]any, len(calls))
	for i, c := range calls {
		rows[i] = row(c)
	}
	_, err := s.pool.CopyFrom(ctx, pgx.Identifier{"llm_calls"}, columnNames, pgx.CopyFromRows(rows))
	return err
}

// List returns calls newest first.
func (s *Store) List(ctx context.Context, f llmlog.Filter) ([]llmlog.Call, error) {
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 200
	}
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	if !f.Since.IsZero() {
		add("at >= ?", f.Since)
	}
	if f.Purpose != "" {
		add("purpose = ?", f.Purpose)
	}
	if f.Model != "" {
		add("model = ?", f.Model)
	}
	if f.Outcome != "" {
		add("outcome = ?", f.Outcome)
	}
	if f.ProjectID != "" {
		add("project_id = ?", f.ProjectID)
	}
	if f.JobID != "" {
		add("job_id = ?", f.JobID)
	}
	if f.User != "" {
		add("user_email = ?", f.User)
	}
	q := `SELECT ` + columns + ` FROM llm_calls`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	args = append(args, f.Limit)
	q += " ORDER BY at DESC LIMIT $" + strconv.Itoa(len(args))
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []llmlog.Call{}
	for rows.Next() {
		var c llmlog.Call
		if err := rows.Scan(scanTargets(&c)...); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Stats aggregates calls since the given time by model and task.
func (s *Store) Stats(ctx context.Context, since time.Time) ([]llmlog.Stat, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT model, purpose, COUNT(*), COUNT(*) FILTER (WHERE outcome <> 'ok'),
		       COALESCE(AVG(duration_ms), 0)::bigint,
		       COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY duration_ms), 0)::bigint,
		       COALESCE(SUM(prompt_tokens + completion_tokens), 0)::bigint, COALESCE(SUM(cost_usd), 0)
		FROM llm_calls WHERE at >= $1
		GROUP BY model, purpose ORDER BY COUNT(*) DESC`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []llmlog.Stat{}
	for rows.Next() {
		var st llmlog.Stat
		if err := rows.Scan(&st.Model, &st.Purpose, &st.Calls, &st.Errors, &st.AvgMs, &st.P95Ms, &st.Tokens, &st.CostUSD); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// spendColumn maps a spend dimension to its column; the map keeps the
// column name out of user input.
var spendColumn = map[llmlog.SpendBy]string{
	llmlog.SpendByProject: "project_id",
	llmlog.SpendByUser:    "user_email",
	llmlog.SpendByJob:     "job_id",
}

// Spend aggregates the cost since the given time by project, user or job.
func (s *Store) Spend(ctx context.Context, since time.Time, by llmlog.SpendBy) ([]llmlog.Spend, error) {
	col, ok := spendColumn[by]
	if !ok {
		col = spendColumn[llmlog.SpendByProject]
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+col+`, COUNT(*), COALESCE(SUM(prompt_tokens + completion_tokens), 0)::bigint, COALESCE(SUM(cost_usd), 0),
		       COUNT(*) FILTER (WHERE outcome = 'ok' AND cost_usd = 0 AND prompt_tokens + completion_tokens > 0)
		FROM llm_calls WHERE at >= $1
		GROUP BY `+col+` ORDER BY SUM(cost_usd) DESC, COUNT(*) DESC LIMIT 200`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []llmlog.Spend{}
	for rows.Next() {
		var sp llmlog.Spend
		if err := rows.Scan(&sp.Key, &sp.Calls, &sp.Tokens, &sp.CostUSD, &sp.ZeroCost); err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}
