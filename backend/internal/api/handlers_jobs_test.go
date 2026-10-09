package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"arcspace/backend/internal/jobs"
)

// apiFakeStore — минимальная in-memory реализация jobs.Store для тестов API.
type apiFakeStore struct {
	mu      sync.Mutex
	nextSeq int64
	jobs    map[string]*jobs.Job
	events  map[string][]jobs.JobEvent
}

func newAPIFakeStore() *apiFakeStore {
	return &apiFakeStore{jobs: make(map[string]*jobs.Job), events: make(map[string][]jobs.JobEvent)}
}

func (f *apiFakeStore) Create(ctx context.Context, typ jobs.JobType, author, projectName string, payload []byte) (*jobs.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := "job-1"
	if len(f.jobs) > 0 {
		id = "job-" + string(rune('2'-0+len(f.jobs)))
	}
	job := &jobs.Job{ID: id, Type: typ, Author: author, Status: jobs.StatusQueued, Payload: payload, ProjectName: projectName}
	f.jobs[id] = job
	return job, nil
}

func (f *apiFakeStore) ClaimNext(ctx context.Context) (*jobs.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, j := range f.jobs {
		if j.Status == jobs.StatusQueued {
			j.Status = jobs.StatusRunning
			return j, nil
		}
	}
	return nil, jobs.ErrNoJobs
}

func (f *apiFakeStore) MarkRunning(ctx context.Context, id string) error { return nil }
func (f *apiFakeStore) TouchHeartbeat(ctx context.Context, id string) error {
	return nil
}

func (f *apiFakeStore) AppendEvent(ctx context.Context, jobID string, name string, data []byte) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextSeq++
	f.events[jobID] = append(f.events[jobID], jobs.JobEvent{Seq: f.nextSeq, Name: name, Data: data})
	return f.nextSeq, nil
}

func (f *apiFakeStore) EventsSince(ctx context.Context, jobID string, afterSeq int64) ([]jobs.JobEvent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []jobs.JobEvent
	for _, e := range f.events[jobID] {
		if e.Seq > afterSeq {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *apiFakeStore) Get(ctx context.Context, id string) (*jobs.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	j, ok := f.jobs[id]
	if !ok {
		return nil, jobs.ErrJobNotFound
	}
	cp := *j
	return &cp, nil
}

func (f *apiFakeStore) GetPosition(ctx context.Context, id string) (int, error) {
	return 1, nil
}

func (f *apiFakeStore) Finish(ctx context.Context, id string, status jobs.Status, result []byte, errMsg, projectID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	j, ok := f.jobs[id]
	if !ok {
		return jobs.ErrJobNotFound
	}
	j.Status = status
	j.Result = result
	j.Error = errMsg
	j.ProjectID = projectID
	return nil
}

func (f *apiFakeStore) RequeueStale(ctx context.Context, ttl int) (int, error) {
	return 0, nil
}

func (f *apiFakeStore) RequeueExpired(ctx context.Context, maxDurationSeconds int, onlyTypes, excludeTypes []jobs.JobType) (int, error) {
	return 0, nil
}

func (f *apiFakeStore) SetTraceID(ctx context.Context, id, traceID string) error { return nil }

func (f *apiFakeStore) ListRecent(ctx context.Context, limit int) ([]*jobs.Job, error) {
	return []*jobs.Job{}, nil
}

func newTestJobHandlers(t *testing.T, proc jobs.Processor) (*JobHandlers, *jobs.Manager) {
	t.Helper()
	store := newAPIFakeStore()
	mgr := jobs.NewManager(store, map[jobs.JobType]jobs.Processor{
		jobs.JobAnalyze: proc,
	})
	mgr.Start(context.Background(), 1)
	return NewJobHandlers(mgr), mgr
}

func TestEnqueueAnalysisHandler(t *testing.T) {
	jh, _ := newTestJobHandlers(t, func(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
		return []byte(`{"ok":true}`), "proj-1", nil
	})

	body := bytes.NewBufferString(`{"requirements":"build a system","projectName":"my project"}`)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/analyze/stream", body)
	EnqueueAnalysisHandler(jh)(w, r)

	if w.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if resp["jobId"] == "" {
		t.Fatal("expected jobId in response")
	}
	if resp["type"] != "analyze" {
		t.Fatalf("expected type analyze, got %v", resp["type"])
	}
}

func TestEnqueueAnalysisHandlerBadRequest(t *testing.T) {
	jh, _ := newTestJobHandlers(t, nil)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/analyze/stream", bytes.NewBufferString(`{"requirements":""}`))
	EnqueueAnalysisHandler(jh)(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestJobStatusAndStream(t *testing.T) {
	jh, _ := newTestJobHandlers(t, func(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
		emit("progress", map[string]string{"pct": "50"})
		return []byte(`{"pumlCode":"@startuml\n@enduml"}`), "proj-9", nil
	})

	// enqueue
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/analyze/stream", bytes.NewBufferString(`{"requirements":"x"}`))
	EnqueueAnalysisHandler(jh)(w, r)
	var enq map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &enq)
	jobID, _ := enq["jobId"].(string)
	if jobID == "" {
		t.Fatal("no jobId")
	}

	// wait until done
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := jh.mgr.Get(r.Context(), jobID)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if jobs.IsTerminal(got.Status) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("job did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}

	// GET status
	sw := httptest.NewRecorder()
	sr := httptest.NewRequest(http.MethodGet, "/api/jobs/"+jobID, nil)
	JobStatusHandler(jh)(sw, sr)
	if sw.Code != http.StatusOK {
		t.Fatalf("status expected 200, got %d", sw.Code)
	}
	var job jobs.Job
	if err := json.Unmarshal(sw.Body.Bytes(), &job); err != nil {
		t.Fatalf("status invalid json: %v", err)
	}
	if job.Status != jobs.StatusDone {
		t.Fatalf("expected done, got %s", job.Status)
	}
	if job.ProjectID != "proj-9" {
		t.Fatalf("expected projectID proj-9, got %q", job.ProjectID)
	}

	// SSE stream (terminal) — replay должен содержать done
	streamRec := httptest.NewRecorder()
	streamReq := httptest.NewRequest(http.MethodGet, "/api/jobs/"+jobID+"/stream", nil)
	JobStreamHandler(jh)(streamRec, streamReq)
	bodyStr := streamRec.Body.String()
	if !strings.Contains(bodyStr, "event: done") {
		t.Fatalf("expected done event in stream, got: %s", bodyStr)
	}
	if !strings.Contains(bodyStr, "proj-9") {
		t.Fatalf("expected projectId in stream, got: %s", bodyStr)
	}
}

func TestJobNotFound(t *testing.T) {
	jh, _ := newTestJobHandlers(t, nil)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/jobs/nonexistent", nil)
	JobStatusHandler(jh)(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}
}
