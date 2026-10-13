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
}

// Sink receives calls. Record must not block the caller.
type Sink interface{ Record(Call) }

// Filter selects calls of the history.
type Filter struct {
	Since   time.Time
	Purpose string
	Model   string
	Outcome string
	Limit   int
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
}

type holder struct{ s Sink }

var current atomic.Value // holder

// SetSink installs the sink for Record (nil disables recording).
func SetSink(s Sink) { current.Store(holder{s}) }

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
