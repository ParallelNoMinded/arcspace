package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"arcspace/backend/internal/ai"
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
		plan := PlanTokens(promptText)

		resp, err := callAI(ctx, queue, router, promptText, plan.MaxTokens)
		if err != nil {
			slog.Warn("diagram generation failed", "type", diagramType, "error", err)
			JSONError(w, "AI generation failed", http.StatusServiceUnavailable)
			return
		}

		d := parseC4Response(resp.Content)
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
