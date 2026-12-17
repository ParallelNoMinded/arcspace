// Command diagrams exposes only the project-free architecture pipeline.
package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/api"
	"arcspace/backend/internal/archmodel"
	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/plantuml"
	"github.com/google/uuid"
)

func validProviderURL(base string) bool {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(base, "?#") {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return false
		}
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

func diagramRouter() (*ai.Router, error) {
	store := mcp.ProvidersFromEnv()
	for _, p := range store.List() {
		if p.Enabled && !validProviderURL(p.BaseURL) {
			return nil, errors.New("invalid AI provider base URL: " + p.Name)
		}
	}
	router := ai.NewRouter(store)
	if len(router.ListProviders()) == 0 {
		return nil, errors.New("AI provider key and model required")
	}
	return router, nil
}

// Не пишем в журнал тела ошибок провайдера и данные из сгенерированной модели.
func diagramLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == "error" || a.Key == "container" {
			return slog.Attr{}
		}
		return a
	}}))
}

func main() {
	slog.SetDefault(diagramLogger(os.Stderr))
	token := strings.TrimSpace(os.Getenv("DIAGRAMS_TOKEN"))
	if token == "" {
		log.Fatal("DIAGRAMS_TOKEN required")
	}
	// PlantUML may use the bundled C4 macros but must not access the network or local files.
	if err := os.Setenv("PLANTUML_SECURITY_PROFILE", "SANDBOX"); err != nil {
		log.Fatal(err)
	}
	router, err := diagramRouter()
	if err != nil {
		log.Fatal(err)
	}
	processors := &api.JobProcessorSet{Router: router, Queue: ai.NewRequestQueueFromEnv()}
	srv := http.Server{
		Addr:              ":8080",
		Handler:           newHandler(token, processors.GenerateDiagrams, plantuml.Render),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	log.Fatal(srv.ListenAndServe())
}

type request struct {
	Requirements string   `json:"requirements"`
	Types        []string `json:"types,omitempty"`
	Production   bool     `json:"production,omitempty"`
}

type generator func(context.Context, string, string, []string, bool) (*api.DiagramBatch, error)
type renderer func(context.Context, string) (string, error)

type service struct {
	generate generator
	render   renderer
	slots    chan struct{}
	mu       sync.Mutex
	jobs     map[string][]byte
}

func newHandler(token string, generate generator, render renderer) http.Handler {
	s := &service{generate: generate, render: render, slots: make(chan struct{}, 2), jobs: make(map[string][]byte)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	routes := http.NewServeMux()
	routes.HandleFunc("POST /v1/diagrams", s.submit)
	routes.HandleFunc("GET /v1/diagrams/{id}", s.get)
	mux.HandleFunc("/v1/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		routes.ServeHTTP(w, r)
	})
	return mux
}

func (q *request) valid() bool {
	q.Requirements = strings.TrimSpace(q.Requirements)
	if q.Requirements == "" {
		return false
	}
	if len(q.Types) == 0 {
		q.Types = archmodel.Tabs
	}
	seen := map[string]bool{}
	for _, t := range q.Types {
		if !archmodel.IsTab(t) || seen[t] {
			return false
		}
		seen[t] = true
	}
	return true
}

func (s *service) submit(w http.ResponseWriter, r *http.Request) {
	var q request
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		http.Error(w, "request too large", 413)
		return
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err != nil || dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF || !q.valid() {
		http.Error(w, "invalid requirements or types", 400)
		return
	}
	id := uuid.NewString()
	if !s.reserve(id) {
		w.Header().Set("Retry-After", "30")
		http.Error(w, "busy", 429)
		return
	}
	go s.run(id, q)
	w.Header().Set("Location", "/v1/diagrams/"+id)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{"id": id, "status": "running"})
}

func (s *service) reserve(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.jobs) >= 32 {
		return false
	}
	select {
	case s.slots <- struct{}{}:
		s.jobs[id] = []byte(`{"status":"running"}`)
		return true
	default:
		return false
	}
}

func (s *service) get(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	data, ok := s.jobs[r.PathValue("id")]
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

func (s *service) run(id string, q request) {
	deadline := time.Now().Add(10 * time.Minute)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	var data []byte
	defer func() {
		if recover() != nil {
			log.Printf("diagram job %s panicked", id)
			data = nil
		}

		if len(data) == 0 {
			data = []byte(`{"status":"failed","error":"generation_failed"}`)
		}
		if len(data) > 4<<20 {
			data = []byte(`{"status":"failed","error":"result_too_large"}`)
		}
		s.mu.Lock()
		s.jobs[id] = data
		<-s.slots
		s.mu.Unlock()
		time.AfterFunc(10*time.Minute, func() { s.mu.Lock(); delete(s.jobs, id); s.mu.Unlock() })
	}()
	// Оставляем минуту на SVG, даже если доработка модели исчерпала свой срок.
	modelCtx, stopModel := context.WithDeadline(ctx, deadline.Add(-time.Minute))
	defer stopModel()
	batch, err := s.generate(modelCtx, id, q.Requirements, q.Types, q.Production)
	if (err != nil || batch == nil || len(batch.Tabs) == 0) && errors.Is(modelCtx.Err(), context.DeadlineExceeded) {
		data = []byte(`{"status":"failed","error":"timeout"}`)
		return
	}
	if err != nil || batch == nil {
		code := "generation_failed"
		switch {
		case errors.Is(err, api.ErrInvalidArchModel):
			code = "invalid_model"
		case errors.Is(err, ai.ErrAllProvidersFailed), errors.Is(err, ai.ErrProviderRequestFailed), errors.Is(err, ai.ErrNoProviderConfigured):
			code = "provider_failed"
		}
		slog.Warn("diagram generation failed", "job", id, "reason", code)
		data, _ = json.Marshal(map[string]string{"status": "failed", "error": code})
		return
	}
	data, _ = json.Marshal(s.result(ctx, batch))
}
