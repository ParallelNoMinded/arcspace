package alerting

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"
)

// ErrNotFound — no alert with the id.
var ErrNotFound = errors.New("alerting: alert not found")

// MemStore keeps alerts in memory (tests, runs without a database).
type MemStore struct {
	mu     sync.Mutex
	alerts []Alert
	next   int64
}

// NewMemStore creates an empty store.
func NewMemStore() *MemStore { return &MemStore{} }

func (m *MemStore) Fire(_ context.Context, s Signal, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.alerts {
		if a := &m.alerts[i]; a.Key == s.Key && a.Status == StatusFiring {
			a.Signal, a.LastSeenAt = s, at
			return nil
		}
	}
	m.next++
	m.alerts = append(m.alerts, Alert{ID: m.next, Signal: s, Status: StatusFiring, FiredAt: at, LastSeenAt: at})
	return nil
}

func (m *MemStore) Resolve(_ context.Context, key string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.alerts {
		if a := &m.alerts[i]; a.Key == key && a.Status == StatusFiring {
			t := at
			a.Status, a.ResolvedAt = StatusResolved, &t
		}
	}
	return nil
}

func (m *MemStore) Ack(_ context.Context, id int64, by string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.alerts {
		if a := &m.alerts[i]; a.ID == id {
			t := at
			a.AckBy, a.AckAt = by, &t
			return nil
		}
	}
	return ErrNotFound
}

func (m *MemStore) List(_ context.Context, limit int, withResolved bool) ([]Alert, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Alert
	for _, a := range m.alerts {
		if a.Status == StatusFiring || withResolved {
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Status == StatusFiring) != (out[j].Status == StatusFiring) {
			return out[i].Status == StatusFiring
		}
		return out[i].FiredAt.After(out[j].FiredAt)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
