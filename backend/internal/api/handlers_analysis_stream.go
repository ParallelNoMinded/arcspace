package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/db"
)

func writeSSE(w http.ResponseWriter, flusher http.Flusher, event string, data interface{}) bool {
	b, err := json.Marshal(data)
	if err != nil {
		slog.Error("sse marshal", "event", event, "error", err)
		return false
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, string(b)); err != nil {
		slog.Warn("sse write", "event", event, "error", err)
		return false
	}
	flusher.Flush()
	return true
}

func StreamAnalyzeHandler(router *ai.Router, queue *ai.RequestQueue, dbConn *db.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req AnalyzeReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Requirements == "" {
			JSONError(w, "requirements required", http.StatusBadRequest)
			return
		}

		req.Requirements = strings.TrimSpace(req.Requirements)
		if len(req.Requirements) > MaxRequirementsLength {
			JSONError(w, "requirements too long", http.StatusBadRequest)
			return
		}

		if queue.IsFull() {
			JSONError(w, "server busy", http.StatusServiceUnavailable)
			return
		}

		flusher, ok := w.(http.Flusher)
		if !ok {
			JSONError(w, "streaming not supported", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		// Send initial event so frontend knows it's connected
		if !writeSSE(w, flusher, "start", map[string]string{"status": "analyzing"}) {
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), AnalyzeTimeout)
		defer cancel()

		result := AnalysisResponse{
			Thoughts:           []string{},
			PresentationSlides: []Slide{},
			Risks:              []RiskItem{},
			UnrecognizedTech:   []string{},
			RecipeSteps:        []string{},
		}
		pr := newPhaseResult(&result)

		var sseMu sync.Mutex
		eventSink := func(event string, data interface{}) bool {
			sseMu.Lock()
			defer sseMu.Unlock()
			return writeSSE(w, flusher, event, data)
		}

		// Pipeline: runs C1→C2, Epics→Stories→Tasks, Other in dependency order
		runPipeline(ctx, queue, router, req.Requirements, pr, eventSink, req.Provider)

		// Post-processing (enrich, annotate, norms, task generation)
		runPostProcessing(ctx, dbConn, queue, router, pr, req.Provider)
		if !writeSSE(w, flusher, "done", result) {
			return
		}

	}
}
