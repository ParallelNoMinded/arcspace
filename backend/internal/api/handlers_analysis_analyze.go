package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/db"
)

func AnalyzeHandler(router *ai.Router, queue *ai.RequestQueue, dbConn *db.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req AnalyzeReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Requirements == "" {
			JSONError(w, "requirements required", http.StatusBadRequest)
			return
		}

		req.Requirements = strings.TrimSpace(req.Requirements)
		if len(req.Requirements) > MaxRequirementsLength {
			JSONError(w, "requirements too long (max "+strconv.Itoa(MaxRequirementsLength)+" bytes)", http.StatusBadRequest)
			return
		}

		if queue.IsFull() {
			JSONError(w, "server busy, try again later", http.StatusServiceUnavailable)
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

		runPipeline(ctx, queue, router, req.Requirements, pr, nil, req.Provider)
		runPostProcessing(ctx, dbConn, queue, router, pr, req.Provider)

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}
}
