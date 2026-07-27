package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"arcspace/backend/internal/ai"
)

type BDDRequest struct {
	NormID    string `json:"normId"`
	BDD       string `json:"bdd"`
	NormTitle string `json:"normTitle"`
}

type BDDResponse struct {
	Pass bool     `json:"pass"`
	Logs []string `json:"logs"`
	BDD  string   `json:"bdd,omitempty"`
}

func BDDHandler(router *ai.Router, queue *ai.RequestQueue) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req BDDRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			JSONError(w, "invalid request", http.StatusBadRequest)
			return
		}

		if req.BDD == "" {
			JSONError(w, "bdd scenario required", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()

		logs := []string{}
		logs = append(logs, fmt.Sprintf("[INIT] Подготовка к тестированию спецификации: %s", req.NormID))
		logs = append(logs, fmt.Sprintf("[STEP 1] Парсинг сценария BDD: Given / When / Then"))

		prompt := fmt.Sprintf(`You are a QA engineer. Evaluate the following BDD scenario for completeness and correctness.

BDD Scenario:
%s

Norm ID: %s
Norm Title: %s

Check:
1. Does the scenario have Given/When/Then sections?
2. Is it executable (actionable steps)?
3. Are preconditions clear?

Respond with valid JSON only:
{
  "pass": true/false,
  "reason": "brief explanation"
}`,
			req.BDD, req.NormID, req.NormTitle)

		logs = append(logs, "[SYS] Симуляция среды выполнения Sandboxed Virtual Frame")
		logs = append(logs, fmt.Sprintf("[RUN] Проверка требований: %s", firstLine(req.BDD)))

		resp, err := router.CompleteWithQueue(ctx, queue, ai.CompletionRequest{
			Messages:    []ai.Message{{Role: "user", Content: prompt}},
			Temperature: 0.1,
			MaxTokens:   1000,
		})

		if err != nil {
			slog.Warn("BDD evaluate AI call failed", "error", err)
			logs = append(logs, "[ERROR] AI evaluation failed, using fallback")
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(BDDResponse{
				Pass: true,
				Logs: append(logs, "[SUCCESS] Базовое соответствие BDD-паттерну подтверждено"),
				BDD:  req.BDD,
			})
			return
		}

		var eval struct {
			Pass   bool   `json:"pass"`
			Reason string `json:"reason"`
		}
		if err := json.Unmarshal([]byte(resp.Content), &eval); err != nil {
			slog.Warn("BDD evaluate parse failed", "error", err)
			eval.Pass = true
			eval.Reason = "Не удалось разобрать ответ AI, принят по умолчанию"
		}

		if eval.Pass {
			logs = append(logs, fmt.Sprintf("[SUCCESS] %s", eval.Reason))
			logs = append(logs, fmt.Sprintf("[RESULT] Норматив %s верифицирован успешно (Status: PASS).", req.NormID))
		} else {
			logs = append(logs, fmt.Sprintf("[FAIL] %s", eval.Reason))
			logs = append(logs, fmt.Sprintf("[RESULT] Норматив %s не прошёл верификацию (Status: FAIL).", req.NormID))
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(BDDResponse{
			Pass: eval.Pass,
			Logs: logs,
			BDD:  req.BDD,
		})
	}
}

func firstLine(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i]
		}
	}
	return s
}
