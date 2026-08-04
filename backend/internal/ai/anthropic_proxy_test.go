package ai

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/db"
	"arcspace/backend/internal/mcp"
)

// TestNonStreaming_FallbackOnLaterRound проверяет, что фолбэк на model2
// срабатывает на поздних раундах tool-цикла (503 на round>0), а не только
// на первом запросе.
func TestNonStreaming_FallbackOnLaterRound(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	requestModels := []string{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		call := calls
		var reqBody struct {
			Model string `json:"model"`
		}
		json.NewDecoder(r.Body).Decode(&reqBody)
		requestModels = append(requestModels, reqBody.Model)
		mu.Unlock()

		switch call {
		case 1:
			// Раунд 0: модель вызывает инструмент.
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"choices": []map[string]interface{}{{
					"message": map[string]interface{}{
						"content": "",
						"tool_calls": []map[string]interface{}{{
							"id":   "call_1",
							"type": "function",
							"function": map[string]interface{}{
								"name":      "builtin/list_dir",
								"arguments": "{}",
							},
						}},
					},
					"finish_reason": "tool_calls",
				}},
				"usage": map[string]interface{}{"prompt_tokens": 100, "completion_tokens": 20},
			})
		case 2:
			// Раунд 1 (после результатов инструмента): upstream перегружен.
			http.Error(w, `{"error":{"message":"ResourceExhausted","code":503}}`, http.StatusServiceUnavailable)
		case 3:
			// Фолбэк на model2: нормальный текстовый ответ.
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]interface{}{
				"choices": []map[string]interface{}{{
					"message": map[string]interface{}{"content": "fallback ok"},
				}},
				"usage": map[string]interface{}{"prompt_tokens": 100, "completion_tokens": 10},
			})
		}
	}))
	defer srv.Close()

	req := &anthropicRequest{
		areq:    &anthropicMsgReq{MaxTokens: 64},
		client:  &http.Client{Timeout: 5 * time.Second},
		baseURL: srv.URL,
		apiKey:  "test",
		model:   "primary",
		model2:  "fallback",
		msgs:    []openaiMsg{{Role: "user", Content: "hi"}},
		mcpHost: mcp.NewMCPHost(mcp.EmptySkillStore()),
		role:    auth.RoleAdmin,
	}

	rec := httptest.NewRecorder()
	handleAnthropicNonStreaming(rec, &http.Request{}, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp anthropicMsgResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(resp.Content) == 0 || resp.Content[0].Text != "fallback ok" {
		t.Errorf("expected 'fallback ok', got %+v", resp.Content)
	}
	if calls != 3 {
		t.Errorf("expected 3 upstream calls, got %d", calls)
	}
	if !strings.Contains(strings.Join(requestModels, ","), "fallback") {
		t.Errorf("expected fallback model in requests, got %v", requestModels)
	}
}

// TestNonStreaming_RetryOnModel2 проверяет, что при retryable-ошибке на
// запасной модели (502/503) запрос повторяется на той же модели, а не
// уходит клиенту с ошибкой.
func TestNonStreaming_RetryOnModel2(t *testing.T) {
	var mu sync.Mutex
	calls := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		call := calls
		mu.Unlock()

		if call == 1 {
			http.Error(w, `{"error":{"message":"ResourceExhausted","code":503}}`, http.StatusServiceUnavailable)
			return
		}
		if call == 2 {
			http.Error(w, `{"error":"Bad Gateway"}`, http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{{
				"message": map[string]interface{}{"content": "recovered"},
			}},
			"usage": map[string]interface{}{"prompt_tokens": 10, "completion_tokens": 5},
		})
	}))
	defer srv.Close()

	req := &anthropicRequest{
		areq:    &anthropicMsgReq{MaxTokens: 64},
		client:  &http.Client{Timeout: 5 * time.Second},
		baseURL: srv.URL,
		apiKey:  "test",
		model:   "primary",
		model2:  "fallback",
		msgs:    []openaiMsg{{Role: "user", Content: "hi"}},
		mcpHost: mcp.NewMCPHost(mcp.EmptySkillStore()),
		role:    auth.RoleAdmin,
	}

	rec := httptest.NewRecorder()
	handleAnthropicNonStreaming(rec, &http.Request{}, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp anthropicMsgResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(resp.Content) == 0 || resp.Content[0].Text != "recovered" {
		t.Errorf("expected 'recovered', got %+v", resp.Content)
	}
	if calls != 3 {
		t.Errorf("expected 3 upstream calls (fallback + retry), got %d", calls)
	}
}

// TestNonStreaming_FallbackOnGone проверяет, что 410 Gone (модель снята
// у провайдера) триггерит фолбэк на запасную модель model2, а не отдаёт
// ошибку клиенту.
func TestNonStreaming_FallbackOnGone(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	requestModels := []string{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		call := calls
		var reqBody struct {
			Model string `json:"model"`
		}
		json.NewDecoder(r.Body).Decode(&reqBody)
		requestModels = append(requestModels, reqBody.Model)
		mu.Unlock()

		if call == 1 {
			http.Error(w, `{"error":{"message":"Model Gone"}}`, http.StatusGone)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"choices": []map[string]interface{}{{
				"message": map[string]interface{}{"content": "fallback ok"},
			}},
			"usage": map[string]interface{}{"prompt_tokens": 10, "completion_tokens": 5},
		})
	}))
	defer srv.Close()

	req := &anthropicRequest{
		areq:    &anthropicMsgReq{MaxTokens: 64},
		client:  &http.Client{Timeout: 5 * time.Second},
		baseURL: srv.URL,
		apiKey:  "test",
		model:   "primary",
		model2:  "fallback",
		msgs:    []openaiMsg{{Role: "user", Content: "hi"}},
		mcpHost: mcp.NewMCPHost(mcp.EmptySkillStore()),
		role:    auth.RoleAdmin,
	}

	rec := httptest.NewRecorder()
	handleAnthropicNonStreaming(rec, &http.Request{}, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp anthropicMsgResp
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(resp.Content) == 0 || resp.Content[0].Text != "fallback ok" {
		t.Errorf("expected 'fallback ok', got %+v", resp.Content)
	}
	if calls != 2 {
		t.Errorf("expected 2 upstream calls (410 + fallback), got %d", calls)
	}
	if !strings.Contains(strings.Join(requestModels, ","), "fallback") {
		t.Errorf("expected fallback model in requests, got %v", requestModels)
	}
}

// TestAnthropicModelsHandler_IncludesModel2 проверяет, что список моделей
// включает model2 каждого провайдера.
func TestAnthropicModelsHandler_IncludesModel2(t *testing.T) {
	store := &mcp.ProviderStore{
		Providers: []mcp.AIProvider{
			{Name: "nvidia", Model: "550b", Model2: "120b", Enabled: true},
			{Name: "simple", Model: "m1", Enabled: true},
			{Name: "off", Model: "m2", Enabled: false},
		},
	}

	h := AnthropicModelsHandler(store)
	rec := httptest.NewRecorder()
	h(rec, &http.Request{Method: http.MethodGet})

	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	ids := map[string]bool{}
	for _, d := range resp.Data {
		ids[d.ID] = true
	}
	for _, want := range []string{"nvidia/550b", "nvidia/120b", "simple/m1"} {
		if !ids[want] {
			t.Errorf("expected model id %q in %v", want, resp.Data)
		}
	}
	if ids["off/m2"] {
		t.Errorf("disabled provider model should not be listed")
	}
}

// TestPersistAssistantMessage ensures persistence tolerates nil session.
func TestPersistAssistantMessage_NilSession(t *testing.T) {
	persistAssistantMessage(&anthropicRequest{}, "text", "m", 1, 1)
	persistAssistantMessage(&anthropicRequest{session: &db.AgentSession{ID: "x"}}, "text", "m", 1, 1)
	persistAssistantMessage(nil, "text", "m", 1, 1)
}
