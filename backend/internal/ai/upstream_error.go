package ai

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
)

// keyLast4 — последние 4 символа ключа для диагностики (значение не раскрывается).
func keyLast4(key string) string {
	if len(key) <= 4 {
		return "****"
	}
	return key[len(key)-4:]
}

// upstreamErrorHint — короткая причина от провайдера (ТЗ п.2): тело ошибки
// OpenRouter/OpenAI содержит реальную причину (недостаточно кредитов, лимит,
// неизвестная модель). Поддерживает {"error": {...}} и plain text.
func upstreamErrorHint(body []byte) string {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return ""
	}
	var envelope struct {
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal([]byte(trimmed), &envelope); err == nil && len(envelope.Error) > 0 {
		var obj struct {
			Message  string `json:"message"`
			Code     any    `json:"code"`
			Metadata struct {
				Raw string `json:"raw"`
			} `json:"metadata"`
		}
		if err2 := json.Unmarshal(envelope.Error, &obj); err2 == nil && obj.Message != "" {
			trimmed = obj.Message
			if obj.Metadata.Raw != "" {
				trimmed += "; raw: " + obj.Metadata.Raw
			}
		} else {
			trimmed = string(envelope.Error)
		}
	}
	trimmed = strings.Join(strings.Fields(trimmed), " ")
	if runes := []rune(trimmed); len(runes) > 300 {
		trimmed = string(runes[:300]) + "..."
	}
	return trimmed
}

// writeUpstreamError — единый формат ошибки прокси (ТЗ п.2): код провайдера,
// фактические провайдер/модель, источник ключа и короткая причина из тела.
func writeUpstreamError(w http.ResponseWriter, status int, req *anthropicRequest, body []byte) {
	resp := map[string]string{
		"error":    fmt.Sprintf("upstream error: %d", status),
		"provider": req.provider,
		"model":    req.model,
	}
	if req.keySource != "" {
		resp["keySource"] = req.keySource
	}
	if hint := upstreamErrorHint(body); hint != "" {
		resp["hint"] = hint
	}
	slog.Error("anthropic proxy upstream error",
		"code", status, "provider", req.provider,
		"model", req.model, "keySource", req.keySource,
		"body", string(body))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadGateway)
	json.NewEncoder(w).Encode(resp)
}
