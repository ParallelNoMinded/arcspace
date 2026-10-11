package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeStore — in-memory реализация Store для тестов менеджера.
type fakeStore struct {
	mu      sync.Mutex
	nextSeq int64
	jobs    map[string]*Job
	events  map[string][]JobEvent
	created []*Job
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		jobs:   make(map[string]*Job),
		events: make(map[string][]JobEvent),
	}
}

func (f *fakeStore) Create(ctx context.Context, typ JobType, author, projectName string, payload []byte) (*Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	job := &Job{
		ID:          "job-" + string(rune(97+len(f.jobs))),
		Type:        typ,
		Author:      author,
		Status:      StatusQueued,
		Payload:     payload,
		ProjectName: projectName,
	}
	f.jobs[job.ID] = job
	f.created = append(f.created, job)
	return job, nil
}

func (f *fakeStore) ClaimNext(ctx context.Context) (*Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, j := range f.jobs {
		if j.Status == StatusQueued {
			j.Status = StatusRunning
			return j, nil
		}
	}
	return nil, ErrNoJobs
}

func (f *fakeStore) MarkRunning(ctx context.Context, id string) error { return nil }

func (f *fakeStore) TouchHeartbeat(ctx context.Context, id string) error { return nil }

func (f *fakeStore) AppendEvent(ctx context.Context, jobID string, name string, data []byte) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextSeq++
	f.events[jobID] = append(f.events[jobID], JobEvent{Seq: f.nextSeq, Name: name, Data: data})
	return f.nextSeq, nil
}

func (f *fakeStore) EventsSince(ctx context.Context, jobID string, afterSeq int64) ([]JobEvent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []JobEvent
	for _, e := range f.events[jobID] {
		if e.Seq > afterSeq {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *fakeStore) Get(ctx context.Context, id string) (*Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	j, ok := f.jobs[id]
	if !ok {
		return nil, ErrJobNotFound
	}
	cp := *j
	return &cp, nil
}

func (f *fakeStore) GetPosition(ctx context.Context, id string) (int, error) {
	return 1, nil
}

func (f *fakeStore) Finish(ctx context.Context, id string, status Status, result []byte, errMsg, projectID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	j, ok := f.jobs[id]
	if !ok {
		return ErrJobNotFound
	}
	j.Status = status
	j.Result = result
	j.Error = errMsg
	if projectID != "" {
		j.ProjectID = projectID
	}
	return nil
}

func (f *fakeStore) RequeueStale(ctx context.Context, ttlSeconds int) (int, error) {
	return 0, nil
}

func (f *fakeStore) RequeueExpired(ctx context.Context, maxDurationSeconds int, onlyTypes, excludeTypes []JobType) (int, error) {
	return 0, nil
}

func (f *fakeStore) SetTraceID(ctx context.Context, id, traceID string) error { return nil }

func (f *fakeStore) ListRecent(ctx context.Context, limit int) ([]*Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*Job
	for _, j := range f.jobs {
		cp := *j
		out = append(out, &cp)
	}
	return out, nil
}

// okProcessor завершает job успешно и возвращает projectID.
func okProcessor(projectID string) Processor {
	return func(ctx context.Context, job *Job, emit func(string, interface{})) ([]byte, string, error) {
		emit("progress", map[string]string{"pct": "50"})
		return []byte(`{"ok":true}`), projectID, nil
	}
}

func failProcessor(ctx context.Context, job *Job, emit func(string, interface{})) ([]byte, string, error) {
	return nil, "", errors.New("boom")
}

func TestManagerEnqueueAndRun(t *testing.T) {
	store := newFakeStore()
	mgr := NewManager(store, map[JobType]Processor{JobAnalyze: okProcessor("proj-1")})
	mgr.Start(context.Background(), 2)

	job, err := mgr.Enqueue(context.Background(), JobAnalyze, "alice", "test project", []byte(`{"requirements":"x"}`))
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if job.ID == "" {
		t.Fatal("expected non-empty job id")
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := mgr.Get(context.Background(), job.ID)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if got.Status == StatusDone {
			if got.ProjectID != "proj-1" {
				t.Fatalf("expected projectID proj-1, got %q", got.ProjectID)
			}
			if string(got.Result) != `{"ok":true}` {
				t.Fatalf("unexpected result %s", got.Result)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish in time, status=%s", got.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestManagerFailMarksFailed(t *testing.T) {
	store := newFakeStore()
	mgr := NewManager(store, map[JobType]Processor{JobReanalyze: failProcessor})
	mgr.Start(context.Background(), 1)

	job, err := mgr.Enqueue(context.Background(), JobReanalyze, "bob", "", []byte(`{}`))
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		got, _ := mgr.Get(context.Background(), job.ID)
		if got.Status == StatusFailed {
			if got.Error != "boom" {
				t.Fatalf("expected error boom, got %q", got.Error)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not fail in time, status=%s", got.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestManagerSubscribeStreamsEvents(t *testing.T) {
	store := newFakeStore()
	mgr := NewManager(store, map[JobType]Processor{JobDiagram: okProcessor("")})
	mgr.Start(context.Background(), 1)

	job, _ := mgr.Enqueue(context.Background(), JobDiagram, "carol", "", []byte(`{}`))

	ch, unsub, err := mgr.Subscribe(context.Background(), job.ID)
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer unsub()

	var names []string
	deadline := time.After(5 * time.Second)
	for {
		select {
		case e := <-ch:
			names = append(names, e.Name)
			if e.Name == "done" {
				// done-событие не персистится, но приходит подписчикам
				if len(names) == 0 {
					t.Fatal("no events received")
				}
				return
			}
		case <-deadline:
			t.Fatalf("timeout waiting for done, got %v", names)
		}
	}
}

func TestManagerCancelQueued(t *testing.T) {
	store := newFakeStore()
	mgr := NewManager(store, map[JobType]Processor{JobAnalyze: okProcessor("")})

	job, _ := mgr.Enqueue(context.Background(), JobAnalyze, "dave", "", []byte(`{}`))
	if err := mgr.Cancel(context.Background(), job.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	got, _ := mgr.Get(context.Background(), job.ID)
	if got.Status != StatusCanceled {
		t.Fatalf("expected canceled, got %s", got.Status)
	}
}

func TestEnqueueStoresAuthorAndName(t *testing.T) {
	store := newFakeStore()
	mgr := NewManager(store, map[JobType]Processor{})
	job, err := mgr.Enqueue(context.Background(), JobAnalyze, "eve@example.com", "my project", []byte(`{"a":1}`))
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if job.Author != "eve@example.com" {
		t.Fatalf("author mismatch: %s", job.Author)
	}
	if job.ProjectName != "my project" {
		t.Fatalf("project name mismatch: %s", job.ProjectName)
	}
	var payload map[string]int
	if err := json.Unmarshal(job.Payload, &payload); err != nil || payload["a"] != 1 {
		t.Fatalf("payload mismatch: %s", job.Payload)
	}
}

func TestManagerJobTimeout(t *testing.T) {
	store := newFakeStore()
	// Процессор игнорирует отмену контекста и не возвращается — должен
	// быть прерван жёстким дедлайном менеджера.
	stuck := func(ctx context.Context, job *Job, emit func(string, interface{})) ([]byte, string, error) {
		select {
		case <-ctx.Done():
			return nil, "", ctx.Err()
		case <-time.After(30 * time.Second):
			return []byte(`{"ok":true}`), "proj-1", nil
		}
	}
	mgr := NewManager(store, map[JobType]Processor{JobAnalyze: stuck},
		WithMaxJobDuration(50*time.Millisecond))
	mgr.Start(context.Background(), 1)

	job, _ := mgr.Enqueue(context.Background(), JobAnalyze, "timeout-user", "", []byte(`{}`))

	deadline := time.Now().Add(5 * time.Second)
	for {
		got, _ := mgr.Get(context.Background(), job.ID)
		if IsTerminal(got.Status) {
			if got.Status != StatusFailed {
				t.Fatalf("expected failed on timeout, got %s", got.Status)
			}
			if !strings.Contains(got.Error, "job timeout") {
				t.Fatalf("expected job timeout error, got %q", got.Error)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not time out, status=%s", got.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
