package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"arcspace/backend/internal/ai"
	dbLib "arcspace/backend/internal/db"
)

func ReAnalyzeHandler(router *ai.Router, queue *ai.RequestQueue, dbConn *dbLib.Client) http.HandlerFunc {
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

		rePrompt := prompt(req.Requirements) + `

Дополнительные инструкции по маппингу технологий:

Новые нормативы (добавлены в каталог):
` + normContext + `
Эти технологии переведены в риски клиента (добавь на D2-схему узел с shape: hexagon, technology: "RISK"):
` + riskContext + `

Учти эти маппинги при перегенерации архитектуры.`

		ctx, cancel := context.WithTimeout(r.Context(), ReAnalyzeTimeout)
		defer cancel()

		resp, err := router.CompleteWithQueue(ctx, queue, ai.CompletionRequest{
			Messages:    []ai.Message{{Role: "user", Content: rePrompt}},
			Temperature: DefaultTemperature,
			MaxTokens:   DefaultMaxTokens,
		})

		w.Header().Set("Content-Type", "application/json")

		if err == nil {
			parsed, parseErr := ValidateAIResponse(resp.Content)
			if parseErr == nil {
				if dbConn != nil && parsed.D2Code != "" {
					enrichWithMatchedTasks(ctx, dbConn.Pool, parsed)
				}
				json.NewEncoder(w).Encode(parsed)
				return
			}
			slog.Warn("re-analyze validation failed", "error", parseErr)
		} else {
			slog.Warn("re-analyze fallback", "error", err)
		}

		def := DefaultAnalysis()
		if dbConn != nil && def.D2Code != "" {
			enrichWithMatchedTasks(ctx, dbConn.Pool, def)
		}
		json.NewEncoder(w).Encode(def)
	}
}
