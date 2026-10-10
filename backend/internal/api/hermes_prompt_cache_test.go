package api

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPromptCacheApplies(t *testing.T) {
	for _, c := range []struct {
		base, model string
		want        bool
	}{
		{"https://openrouter.ai/api/v1", "anthropic/claude-sonnet-4.6", true},
		{"https://openrouter.ai/api/v1", "openai/gpt-5.1", false},
		{"https://api.anthropic.com/v1", "claude-haiku-5-5", false},
	} {
		if got := promptCacheApplies(c.base, c.model); got != c.want {
			t.Errorf("%s %s: %v", c.base, c.model, got)
		}
	}
}

// Метки: системный промпт и три последних сообщения с текстом; пустой ход
// ассистента (только вызов инструмента) метку не несёт; не больше 4.
func TestWithPromptCache(t *testing.T) {
	body := `{"model":"anthropic/claude-sonnet-4.6","stream":true,"messages":[
		{"role":"system","content":"Ты — агент оценки"},
		{"role":"user","content":"Сгенерируй WBS"},
		{"role":"assistant","content":"Читаю PRD"},
		{"role":"assistant","content":"","tool_calls":[{"id":"c1","type":"function","function":{"name":"get_prd","arguments":"{}"}}]},
		{"role":"tool","tool_call_id":"c1","content":"PRD текст"},
		{"role":"user","content":[{"type":"text","text":"a"},{"type":"text","text":"b"}]}
	]}`
	out := withPromptCache([]byte(body))
	var req struct {
		Model    string           `json:"model"`
		Stream   bool             `json:"stream"`
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(out, &req); err != nil {
		t.Fatal(err)
	}
	if req.Model != "anthropic/claude-sonnet-4.6" || !req.Stream || len(req.Messages) != 6 {
		t.Fatalf("request changed: %s", out)
	}
	marked := func(i int) bool {
		parts, ok := req.Messages[i]["content"].([]any)
		if !ok || len(parts) == 0 {
			return false
		}
		_, has := parts[len(parts)-1].(map[string]any)["cache_control"]
		return has
	}
	want := map[int]bool{0: true, 1: false, 2: true, 3: false, 4: true, 5: true}
	for i, w := range want {
		if marked(i) != w {
			t.Errorf("message %d marked=%v want %v: %v", i, marked(i), w, req.Messages[i])
		}
	}
	if n := strings.Count(string(out), `"cache_control"`); n != 4 {
		t.Errorf("markers = %d", n)
	}
	if req.Messages[3]["tool_calls"] == nil {
		t.Error("tool_calls lost")
	}

	// Метки уже есть — тело не трогаем.
	pre := `{"model":"x","messages":[{"role":"system","content":[{"type":"text","text":"s","cache_control":{"type":"ephemeral"}}]}]}`
	if got := string(withPromptCache([]byte(pre))); got != pre {
		t.Errorf("pre-marked body changed: %s", got)
	}
}
