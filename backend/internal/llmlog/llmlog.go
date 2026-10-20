// Package llmlog keeps a per-call history of LLM requests: provider, model,
// task, prompt version, latency, tokens, cost and outcome. Prometheus has the
// aggregates; this history answers "which call failed, with which prompt
// version" and feeds alert rules. The AI client records into a Sink set at
// startup; without one recording is a no-op.
package llmlog

import (
	"context"
	"sync/atomic"
	"time"
)

// Call is one LLM request.
type Call struct {
	At               time.Time `json:"at"`
	Provider         string    `json:"provider"`
	Model            string    `json:"model"`
	Purpose          string    `json:"purpose,omitempty"`
	PromptVersion    string    `json:"promptVersion,omitempty"`
	Outcome          string    `json:"outcome"` // ok | error
	Error            string    `json:"error,omitempty"`
	DurationMs       int64     `json:"durationMs"`
	PromptTokens     int       `json:"promptTokens"`
	CompletionTokens int       `json:"completionTokens"`
	CostUSD          float64   `json:"costUsd"`
	ProjectID        string    `json:"projectId,omitempty"`
	User             string    `json:"user,omitempty"`
	JobID            string    `json:"jobId,omitempty"`
}

// Attribution names who the call was spent on. Callers up the stack (HTTP
// middleware, job runner) put it into the context; RecordContext copies it
// into the call.
type Attribution struct {
	ProjectID string
	User      string
	JobID     string
}

type attributionKey struct{}

// WithAttribution adds the non-empty fields of a to the attribution already
// in ctx: a job keeps the user set by the request that started it.
func WithAttribution(ctx context.Context, a Attribution) context.Context {
	cur := AttributionFrom(ctx)
	if a.ProjectID != "" {
		cur.ProjectID = a.ProjectID
	}
	if a.User != "" {
		cur.User = a.User
	}
	if a.JobID != "" {
		cur.JobID = a.JobID
	}
	return context.WithValue(ctx, attributionKey{}, cur)
}

// AttributionFrom returns the attribution of ctx (zero when none).
func AttributionFrom(ctx context.Context) Attribution {
	if ctx == nil {
		return Attribution{}
	}
	a, _ := ctx.Value(attributionKey{}).(Attribution)
	return a
}

// Sink receives calls. Record must not block the caller.
type Sink interface{ Record(Call) }

// Filter selects calls of the history.
type Filter struct {
	Since     time.Time
	Purpose   string
	Model     string
	Outcome   string
	ProjectID string
	JobID     string
	User      string
	Limit     int
}

// Spend aggregates the cost of one project (or job) since a time.
type Spend struct {
	Key      string  `json:"key"`
	Calls    int     `json:"calls"`
	Tokens   int64   `json:"tokens"`
	CostUSD  float64 `json:"costUsd"`
	ZeroCost int     `json:"zeroCost"` // calls with tokens at $0: free or unpriced models
}

// Stat aggregates calls of one model and task.
type Stat struct {
	Model   string  `json:"model"`
	Purpose string  `json:"purpose"`
	Calls   int     `json:"calls"`
	Errors  int     `json:"errors"`
	AvgMs   int64   `json:"avgMs"`
	P95Ms   int64   `json:"p95Ms"`
	Tokens  int64   `json:"tokens"`
	CostUSD float64 `json:"costUsd"`
}

// Store is a sink with queries.
type Store interface {
	Sink
	List(ctx context.Context, f Filter) ([]Call, error)
	Stats(ctx context.Context, since time.Time) ([]Stat, error)
	// Spend groups the cost since a time by a SpendBy dimension, most
	// expensive first. Calls without the dimension group under "".
	Spend(ctx context.Context, since time.Time, by SpendBy) ([]Spend, error)
}

// SpendBy is the dimension of a spend report.
type SpendBy string

const (
	SpendByProject SpendBy = "project"
	SpendByUser    SpendBy = "user"
	SpendByJob     SpendBy = "job"
)

type holder struct{ s Sink }

var current atomic.Value // holder

// SetSink installs the sink for Record (nil disables recording).
func SetSink(s Sink) { current.Store(holder{s}) }

// RecordContext records the call with the attribution of ctx; fields already
// set on the call win.
func RecordContext(ctx context.Context, c Call) {
	a := AttributionFrom(ctx)
	if c.ProjectID == "" {
		c.ProjectID = a.ProjectID
	}
	if c.User == "" {
		c.User = a.User
	}
	if c.JobID == "" {
		c.JobID = a.JobID
	}
	Record(c)
}

// Record sends the call to the installed sink.
func Record(c Call) {
	h, _ := current.Load().(holder)
	if h.s == nil {
		return
	}
	if c.At.IsZero() {
		c.At = time.Now()
	}
	if len(c.Error) > maxError {
		c.Error = c.Error[:maxError]
	}
	h.s.Record(c)
}

const maxError = 500
