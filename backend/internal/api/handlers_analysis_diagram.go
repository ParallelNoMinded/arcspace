package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/jobs"
)

func DiagramHandler(router *ai.Router, queue *ai.RequestQueue) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		diagramType := strings.TrimPrefix(r.URL.Path, "/api/diagram/")
		diagramType = strings.TrimSuffix(diagramType, "/")

		validTypes := map[string]PromptType{
			"c1":       PTC1Context,
			"c2":       PTC2Containers,
			"c3":       PTC3Components,
			"deploy":   PTDeploy,
			"sequence": PTSequence,
			"er":       PTER,
			"api":      PTAPIMap,
		}

		pt, ok := validTypes[diagramType]
		if !ok {
			JSONError(w, fmt.Sprintf("invalid diagram type: %s", diagramType), http.StatusBadRequest)
			return
		}

		var req DiagramReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Requirements == "" {
			JSONError(w, "requirements required", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), C4Timeout)
		defer cancel()

		promptText := BuildPrompt(pt, req.Requirements, req.Context)
		purpose := "diagram." + diagramType

		var resp *ai.CompletionResponse
		var err error

		if pt == PTAPIMap {
			// OpenAPI-спеки объёмные: увеличенный лимит токенов + json_object mode
			// заставляет модель гарантированно вернуть валидный JSON (обрезанный,
			// но синтаксически корректный — парсер справится).
			resp, err = callAIWithChunkingPurposeWithResponseFormat(
				ctx, queue, router, promptText, purpose,
				MaxAPIMapTokens,
				&ai.ResponseFormat{Type: ai.ResponseFormatJSONObject},
			)
		} else {
			resp, err = callAIWithChunkingPurpose(ctx, queue, router, promptText, purpose)
		}

		if err != nil {
			slog.Warn("diagram generation failed", "type", diagramType, "error", err)
			JSONError(w, "AI generation failed", http.StatusServiceUnavailable)
			return
		}

		d := parseC4Response(ctx, resp.Content)
		if d == nil {
			slog.Error("diagram parse failed",
				"type", diagramType,
				"resp_preview", truncate(resp.Content, 400),
			)
			JSONError(w, "failed to parse AI response", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(d)
	}
}

// EnqueueDiagramAllHandler

// EnqueueDiagramAllHandler создаёт job для batch-генерации всех 7 диаграмм.
func (h *JobHandlers) EnqueueDiagramAllHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req DiagramAllReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			JSONError(w, "invalid request", http.StatusBadRequest)
			return
		}
		req.Requirements = strings.TrimSpace(req.Requirements)
		if req.Requirements == "" {
			JSONError(w, "requirements required", http.StatusBadRequest)
			return
		}

		payload, err := json.Marshal(req)
		if err != nil {
			JSONError(w, "invalid payload", http.StatusInternalServerError)
			return
		}

		author := auth.ContextEmail(r.Context())

		job, err := h.mgr.Enqueue(r.Context(), jobs.JobDiagramAll, author, req.ProjectID, payload)
		if err != nil {
			slog.Warn("enqueue diagram_all failed", "error", err)
			JSONError(w, "failed to enqueue job", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"jobId":  job.ID,
			"status": "queued",
			"types":  req.Types,
		})
	}
}

