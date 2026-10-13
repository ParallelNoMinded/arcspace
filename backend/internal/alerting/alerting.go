// Package alerting evaluates alert rules and keeps alert state: an alert
// fires when a rule reports a signal, stays open while the signal repeats and
// resolves when the rule no longer reports it. Admins acknowledge alerts in
// the UI. Rules are plain functions over whatever source they need (LLM call
// history, jobs, drift), so sources and storage can change independently.
package alerting

import (
	"context"
	"log/slog"
	"sort"
	"sync"
	"time"
)

// Severity of an alert.
const (
	SevCritical = "critical"
	SevHigh     = "high"
	SevMedium   = "medium"
)

// Signal is a firing condition. Key identifies the alert across evaluations
// (rule id plus subject, e.g. "llm_error_rate:glm-5").
type Signal struct {
	Key      string `json:"key"`
	RuleID   string `json:"ruleId"`
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Detail   string `json:"detail,omitempty"`
	Link     string `json:"link,omitempty"` // UI target: "monitoring:<tab>" | "project:<id>:<section>"
}

// Alert is a signal with state.
type Alert struct {
	ID         int64      `json:"id"`
	Signal                // embedded fields
	Status     string     `json:"status"` // firing | resolved
	FiredAt    time.Time  `json:"firedAt"`
	LastSeenAt time.Time  `json:"lastSeenAt"`
	ResolvedAt *time.Time `json:"resolvedAt,omitempty"`
	AckBy      string     `json:"ackBy,omitempty"`
	AckAt      *time.Time `json:"ackAt,omitempty"`
}

// Status values.
const (
	StatusFiring   = "firing"
	StatusResolved = "resolved"
)

// Result of a rule evaluation. Covers tells which open alerts of the rule
// this evaluation speaks for; nil — all of them. A rule that knows only part
// of its subjects (e.g. drift of projects seen since restart) must not
// resolve alerts of the others.
type Result struct {
	Signals []Signal
	Covers  func(key string) bool
}

// Rule is one alert rule.
type Rule struct {
	ID       string
	Evaluate func(ctx context.Context) (Result, error)
}

// Store keeps alerts.
type Store interface {
	// Fire opens the alert of the signal or refreshes the open one.
	Fire(ctx context.Context, s Signal, at time.Time) error
	// Resolve closes the open alert with the key.
	Resolve(ctx context.Context, key string, at time.Time) error
	Ack(ctx context.Context, id int64, by string, at time.Time) error
	// List returns open alerts, then recent resolved ones (up to limit).
	List(ctx context.Context, limit int, withResolved bool) ([]Alert, error)
}

// Engine evaluates rules against the store.
type Engine struct {
	store Store
	rules []Rule
	now   func() time.Time
	mu    sync.Mutex
}

// NewEngine creates the engine.
func NewEngine(store Store, rules ...Rule) *Engine {
	return &Engine{store: store, rules: rules, now: time.Now}
}

// Tick evaluates every rule once. A failing rule is skipped: its alerts
// keep their state until it evaluates again.
func (e *Engine) Tick(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	open, err := e.store.List(ctx, 0, false)
	if err != nil {
		return err
	}
	now := e.now()
	for _, r := range e.rules {
		res, err := r.Evaluate(ctx)
		if err != nil {
			slog.Warn("alerting: rule failed", "rule", r.ID, "error", err)
			continue
		}
		seen := map[string]bool{}
		for _, s := range res.Signals {
			s.RuleID = r.ID
			seen[s.Key] = true
			if err := e.store.Fire(ctx, s, now); err != nil {
				return err
			}
		}
		for _, a := range open {
			if a.RuleID != r.ID || seen[a.Key] || (res.Covers != nil && !res.Covers(a.Key)) {
				continue
			}
			if err := e.store.Resolve(ctx, a.Key, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// Run ticks every interval until ctx is done.
func (e *Engine) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := e.Tick(ctx); err != nil {
			slog.Warn("alerting: tick failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// StateRule is a rule fed from outside (push): callers Set the signals of a
// scope (e.g. a project) when they learn its state; evaluation reports the
// union and covers only scopes it was told about.
type StateRule struct {
	id     string
	mu     sync.Mutex
	scopes map[string][]Signal
}

// NewStateRule creates a push rule.
func NewStateRule(id string) *StateRule {
	return &StateRule{id: id, scopes: map[string][]Signal{}}
}

// Set replaces the signals of a scope (empty — the scope is healthy).
func (r *StateRule) Set(scope string, signals []Signal) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.scopes[scope] = signals
}

// Rule exposes the push rule to the engine. Keys must be built by ScopeKey:
// alerts of a scope resolve only once the scope is known (after a restart,
// when it is Set again).
func (r *StateRule) Rule() Rule {
	return Rule{ID: r.id, Evaluate: func(context.Context) (Result, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		var out []Signal
		scopes := make([]string, 0, len(r.scopes))
		for sc := range r.scopes {
			scopes = append(scopes, sc)
		}
		sort.Strings(scopes)
		for _, sc := range scopes {
			out = append(out, r.scopes[sc]...)
		}
		known := map[string]bool{}
		for sc := range r.scopes {
			known[sc] = true
		}
		return Result{Signals: out, Covers: func(key string) bool { return known[ScopeOfKey(r.id, key)] }}, nil
	}}
}

// ScopeKey builds a signal key of a push rule: "<rule>:<scope>:<subject>".
func ScopeKey(rule, scope, subject string) string { return rule + ":" + scope + ":" + subject }

// ScopeOfKey returns the scope part of a key built by ScopeKey.
func ScopeOfKey(rule, key string) string {
	rest := key
	if len(rest) > len(rule)+1 && rest[:len(rule)+1] == rule+":" {
		rest = rest[len(rule)+1:]
	} else {
		return ""
	}
	for i := 0; i < len(rest); i++ {
		if rest[i] == ':' {
			return rest[:i]
		}
	}
	return rest
}
