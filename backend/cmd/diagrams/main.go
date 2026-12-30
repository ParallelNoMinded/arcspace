// Command diagrams serves either diagrams or Radar in separate processes.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/api"
	"arcspace/backend/internal/archmodel"
	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/plantuml"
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
	radar := flag.Bool("radar", false, "serve only DS estimation")
	flag.Parse()
	key := "DIAGRAMS_TOKEN"
	if *radar {
		key = "RADAR_TOKEN"
	}
	token := strings.TrimSpace(os.Getenv(key))
	if token == "" {
		log.Fatal(key + " required")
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
	var handler http.Handler
	if *radar {
		handler = radarHandler(token, processors)
	} else {
		handler = newHandler(token, processors.GenerateDiagrams, plantuml.Render)
	}
	srv := http.Server{
		Addr:              ":8080",
		Handler:           handler,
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
}

func newHandler(token string, generate generator, render renderer) http.Handler {
	s := &service{generate: generate, render: render}
	return asyncHandler(token, "/v1/diagrams", (*request).valid, s.diagrams)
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

func (s *service) diagrams(ctx context.Context, id string, q request) (data []byte) {
	deadline, _ := ctx.Deadline()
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
	return
}
