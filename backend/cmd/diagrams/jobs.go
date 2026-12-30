package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Each process owns a bounded queue and exposes just one authenticated job type.
type jobs[T any] struct {
	path     string
	valid    func(*T) bool
	generate func(context.Context, string, T) []byte
	slots    chan struct{}
	mu       sync.Mutex
	jobs     map[string][]byte
}

func asyncHandler[T any](token, path string, valid func(*T) bool, generate func(context.Context, string, T) []byte) http.Handler {
	s := &jobs[T]{path: path, valid: valid, generate: generate, slots: make(chan struct{}, 2), jobs: make(map[string][]byte)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	routes := http.NewServeMux()
	routes.HandleFunc("POST "+path, s.submit)
	routes.HandleFunc("GET "+path+"/{id}", s.get)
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

func (s *jobs[T]) submit(w http.ResponseWriter, r *http.Request) {
	var q T
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err != nil || dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF || !s.valid(&q) {
		http.Error(w, "invalid request", 400)
		return
	}
	id := uuid.NewString()
	if !s.reserve(id) {
		w.Header().Set("Retry-After", "30")
		http.Error(w, "busy", http.StatusTooManyRequests)
		return
	}
	go s.run(id, q)
	w.Header().Set("Location", s.path+"/"+id)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{"id": id, "status": "running"})
}

func (s *jobs[T]) reserve(id string) bool {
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

func (s *jobs[T]) get(w http.ResponseWriter, r *http.Request) {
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

func (s *jobs[T]) run(id string, q T) {
	deadline := time.Now().Add(30 * time.Minute)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	var data []byte
	defer func() {
		if recover() != nil {
			log.Printf("generation job %s panicked", id)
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
	data = s.generate(ctx, id, q)
}
