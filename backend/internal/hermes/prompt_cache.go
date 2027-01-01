package hermes

import (
	"encoding/json"
	"net/url"
	"strings"
)

// Кеш промпта для Hermes через прокси (ADR-037). Hermes включает кеш Claude
// (cache_control), только когда сам ходит на openrouter.ai; через прокси
// ArcSpace он видит неизвестный адрес и шлёт запросы без меток — каждый ход
// агента заново оплачивал весь накопленный контекст. Прокси ставит метки сам,
// по той же схеме, что Hermes для OpenRouter: системный промпт и три последних
// сообщения, способных нести метку (всего 4 — предел Anthropic).

const maxCacheBreakpoints = 4

// PromptCacheApplies — Claude через OpenRouter (envelope-метки в OpenAI-формате).
func PromptCacheApplies(baseURL, model string) bool {
	u, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	return strings.HasSuffix(strings.ToLower(u.Hostname()), "openrouter.ai") &&
		strings.Contains(strings.ToLower(model), "claude")
}

// RequestModel — модель из тела запроса.
func RequestModel(body []byte) string {
	var m struct {
		Model string `json:"model"`
	}
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(body, &m)
	return m.Model
}

// WithPromptCache — тело запроса с метками кеша; если меток уже есть
// (Hermes поставил сам) или формат неожиданный — без изменений.
func WithPromptCache(body []byte) []byte {
	if strings.Contains(string(body), `"cache_control"`) {
		return body
	}
	var req map[string]json.RawMessage
	if json.Unmarshal(body, &req) != nil {
		return body
	}
	var msgs []map[string]json.RawMessage
	if raw, ok := req["messages"]; !ok || json.Unmarshal(raw, &msgs) != nil || len(msgs) == 0 {
		return body
	}
	marker := json.RawMessage(`{"type":"ephemeral"}`)
	used := 0
	if roleOf(msgs[0]) == "system" && markMessage(msgs[0], marker) {
		used++
	}
	for i := len(msgs) - 1; i > 0 && used < maxCacheBreakpoints; i-- {
		if roleOf(msgs[i]) != "system" && markMessage(msgs[i], marker) {
			used++
		}
	}
	if used == 0 {
		return body
	}
	raw, err := json.Marshal(msgs)
	if err != nil {
		return body
	}
	req["messages"] = raw
	out, err := json.Marshal(req)
	if err != nil {
		return body
	}
	return out
}

func roleOf(m map[string]json.RawMessage) string {
	var r string
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(m["role"], &r)
	return r
}

// markMessage ставит метку на последнюю текстовую часть сообщения. Пустые
// сообщения (вызовы инструментов без текста) метку не несут — OpenRouter её
// там игнорирует или отклоняет.
func markMessage(m map[string]json.RawMessage, marker json.RawMessage) bool {
	raw, ok := m["content"]
	if !ok {
		return false
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if strings.TrimSpace(s) == "" {
			return false
		}
		parts, _ := json.Marshal([]map[string]any{{"type": "text", "text": s, "cache_control": marker}})
		m["content"] = parts
		return true
	}
	var parts []map[string]json.RawMessage
	if json.Unmarshal(raw, &parts) != nil || len(parts) == 0 {
		return false
	}
	parts[len(parts)-1]["cache_control"] = marker
	out, err := json.Marshal(parts)
	if err != nil {
		return false
	}
	m["content"] = out
	return true
}

// WithModel — тело запроса с моделью провайдера вместо модели Hermes.
func WithModel(body []byte, model string) []byte {
	var m map[string]json.RawMessage
	if model == "" || json.Unmarshal(body, &m) != nil {
		return body
	}
	if _, ok := m["model"]; !ok {
		return body
	}
	// осознанно игнорируем: маршалинг простой структуры не может упасть.
	m["model"], _ = json.Marshal(model)
	out, err := json.Marshal(m)
	if err != nil {
		return body
	}
	return out
}

// KeyHint — последние символы ключа для логов (сам ключ не пишем).
func KeyHint(key string) string {
	if len(key) <= 4 {
		return "…"
	}
	return "…" + key[len(key)-4:]
}
