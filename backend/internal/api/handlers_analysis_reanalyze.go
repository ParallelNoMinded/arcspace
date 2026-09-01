package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/db"
)

func ReAnalyzeHandler(router *ai.Router, queue *ai.RequestQueue, dbConn *db.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req ReAnalyzeReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			JSONError(w, "invalid request", http.StatusBadRequest)
			return
		}

		req.Requirements = strings.TrimSpace(req.Requirements)
		if len(req.Requirements) > MaxRequirementsLength {
			JSONError(w, fmt.Sprintf("requirements too long (max %d bytes)", MaxRequirementsLength), http.StatusBadRequest)
			return
		}

		var normContext, riskContext string
		for _, m := range req.TechMappings {
			if m.Action == "norm" && m.NewNorm != nil {
				normContext += "- " + m.Tech + " -> новый норматив: " + m.NewNorm.Title + " (" + m.NewNorm.Category + ")\n"
			} else if m.Action == "client_risk" {
				riskContext += "- " + m.Tech + " -> риск клиента\n"
			}
		}
		feedbackBlock := "\n\nДополнительные инструкции по маппингу технологий:\n\n"
		if normContext != "" {
			feedbackBlock += "Новые нормативы (добавлены в каталог):\n" + normContext + "\n"
		}
		if riskContext != "" {
			feedbackBlock += "Эти технологии переведены в риски клиента (добавь на диаграмму компонент с тегом technology: \"RISK\"):\n" + riskContext + "\n"
		}
		feedbackBlock += "Учти эти маппинги при перегенерации архитектуры."

		ctx, cancel := context.WithTimeout(r.Context(), ReAnalyzeTimeout)
		defer cancel()

		// Phase 1: C1 (System Context) — separate AI call
		var c1Diagram *C4Diagram
		c1Prompt := BuildPrompt(PTC1Context, req.Requirements, "") + feedbackBlock
		if resp, err := callAIWithChunkingPurpose(ctx, queue, router, c1Prompt, "diagram.c1"); err == nil {
			c1Diagram = parseC4Response(ctx, resp.Content)
			if c1Diagram == nil {
				slog.Warn("C1 re-gen parse failed", "preview", truncate(resp.Content, 200))
			}
		} else {
			slog.Warn("C1 re-gen failed", "error", err)
		}

		// Phase 2: C2 (Containers) — passes C1 output as context
		var c2Diagram *C4Diagram
		c1PumlCode := ""
		if c1Diagram != nil {
			c1PumlCode = c1Diagram.PumlCode
		}
		c2Prompt := BuildPrompt(PTC2Containers, req.Requirements, c1PumlCode) + feedbackBlock
		if resp, err := callAIWithChunkingPurpose(ctx, queue, router, c2Prompt, "diagram.c2"); err == nil {
			c2Diagram = parseC4Response(ctx, resp.Content)
			if c2Diagram == nil {
				slog.Warn("C2 re-gen parse failed", "preview", truncate(resp.Content, 200))
			}
		} else {
			slog.Warn("C2 re-gen failed", "error", err)
		}

		// Build response with separate C1/C2 diagrams
		w.Header().Set("Content-Type", "application/json")

		parsed := &AnalysisResponse{
			Thoughts: []string{"Re-analysis complete"},
		}

		if c1Diagram != nil {
			parsed.C1Context = c1Diagram
		}
		if c2Diagram != nil {
			parsed.C2Containers = c2Diagram
			parsed.PumlCode = c2Diagram.PumlCode
			parsed.AnalysisSummary = c2Diagram.Summary
		} else if c1Diagram != nil {
			parsed.PumlCode = c1Diagram.PumlCode
			parsed.AnalysisSummary = c1Diagram.Summary
		}

		if parsed.PumlCode != "" {
			if dbConn != nil {
				enrichWithMatchedTasks(ctx, dbConn.Pool, parsed)
				parsed.PumlCode = injectNormativeAnnotations(parsed.PumlCode, parsed.MatchedTasks)
			}
			json.NewEncoder(w).Encode(parsed)
			return
		}

		slog.Warn("re-analyze: both C1 and C2 failed, returning empty")
		parsed.Thoughts = append(parsed.Thoughts, "Не удалось сгенерировать C1 и C2. Проверьте AI-провайдер.")
		json.NewEncoder(w).Encode(parsed)
	}
}
