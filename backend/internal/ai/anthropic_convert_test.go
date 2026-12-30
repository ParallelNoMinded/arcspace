package ai

import (
	"encoding/json"
	"testing"
)

func TestGetString(t *testing.T) {
	m := map[string]interface{}{"name": "value", "num": 42, "nil": nil}
	if got := getString(m, "name"); got != "value" {
		t.Errorf("getString(name) = %q, want value", got)
	}
	if got := getString(m, "num"); got != "" {
		t.Errorf("getString(num) = %q, want empty (not a string)", got)
	}
	if got := getString(m, "missing"); got != "" {
		t.Errorf("getString(missing) = %q, want empty", got)
	}
	if got := getString(m, "nil"); got != "" {
		t.Errorf("getString(nil) = %q, want empty", got)
	}
}

func TestParseToolName(t *testing.T) {
	skill, tool := parseToolName("my-skill__my-tool")
	if skill != "my-skill" || tool != "my-tool" {
		t.Errorf("parseToolName = (%q, %q), want (my-skill, my-tool)", skill, tool)
	}
	// Без разделителя — скилл по умолчанию.
	skill, tool = parseToolName("plain-tool")
	if skill != "arcspace-mcp" || tool != "plain-tool" {
		t.Errorf("parseToolName(plain) = (%q, %q), want (arcspace-mcp, plain-tool)", skill, tool)
	}
	// Разделитель в начале — не считается (idx > 0).
	skill, tool = parseToolName("__leading")
	if skill != "arcspace-mcp" || tool != "__leading" {
		t.Errorf("parseToolName(__leading) = (%q, %q)", skill, tool)
	}
}

func TestToJSON(t *testing.T) {
	if got := toJSON(nil); got != "" {
		t.Errorf("toJSON(nil) = %q, want empty", got)
	}
	if got := toJSON(map[string]interface{}{"a": 1}); got != `{"a":1}` {
		t.Errorf("toJSON(map) = %q, want {\"a\":1}", got)
	}
	if got := toJSON("text"); got != `"text"` {
		t.Errorf("toJSON(string) = %q, want \"text\"", got)
	}
}

func TestConvertToolsAnthropicOnly(t *testing.T) {
	tools := convertTools([]anthropicTool{
		{Name: "tool_a", Description: "desc a", InputSchema: json.RawMessage(`{"type":"object"}`)},
		{Name: "tool_b", Description: "desc b", InputSchema: json.RawMessage(`{"type":"object"}`)},
	}, nil)
	if len(tools) != 2 {
		t.Fatalf("tools = %d, want 2", len(tools))
	}
	if tools[0].Function.Name != "tool_a" || tools[0].Function.Description != "desc a" {
		t.Errorf("tool[0] = %+v", tools[0].Function)
	}
	if tools[0].Type != "function" {
		t.Errorf("type = %q, want function", tools[0].Type)
	}
}

func TestConvertToolsEmpty(t *testing.T) {
	if tools := convertTools(nil, nil); len(tools) != 0 {
		t.Errorf("tools = %d, want 0", len(tools))
	}
}

// convertMessages: system-строка + user/assistant с текстом.
func TestConvertMessagesBasic(t *testing.T) {
	mr := &ModelRouter{}
	areq := &anthropicMsgReq{
		System: json.RawMessage(`"Ты архитектор"`),
		Messages: []anthropicMsg{
			{Role: "user", Content: "Привет"},
			{Role: "assistant", Content: "Здравствуйте"},
		},
	}
	msgs := mr.convertMessages(areq)
	if len(msgs) != 3 {
		t.Fatalf("messages = %d, want 3 (system + user + assistant)", len(msgs))
	}
	if msgs[0].Role != "system" || msgs[0].Content != "Ты архитектор" {
		t.Errorf("msgs[0] = %+v", msgs[0])
	}
	if msgs[1].Role != "user" || msgs[1].Content != "Привет" {
		t.Errorf("msgs[1] = %+v", msgs[1])
	}
	if msgs[2].Role != "assistant" || msgs[2].Content != "Здравствуйте" {
		t.Errorf("msgs[2] = %+v", msgs[2])
	}
}

// convertMessages: assistant с блоками text и tool_use.
func TestConvertMessagesAssistantBlocks(t *testing.T) {
	mr := &ModelRouter{}
	areq := &anthropicMsgReq{
		Messages: []anthropicMsg{
			{Role: "assistant", Content: []interface{}{
				map[string]interface{}{"type": "text", "text": "Сейчас вызову"},
				map[string]interface{}{"type": "tool_use", "id": "tu-1", "name": "my-skill__my-tool",
					"input": map[string]interface{}{"x": 1}},
			}},
		},
	}
	msgs := mr.convertMessages(areq)
	if len(msgs) != 1 {
		t.Fatalf("messages = %d, want 1", len(msgs))
	}
	if msgs[0].Content != "Сейчас вызову" {
		t.Errorf("content = %q, want Сейчас вызову", msgs[0].Content)
	}
	if len(msgs[0].ToolCalls) != 1 {
		t.Fatalf("toolCalls = %d, want 1", len(msgs[0].ToolCalls))
	}
	tc := msgs[0].ToolCalls[0]
	if tc.ID != "tu-1" || tc.Function.Name != "my-skill__my-tool" {
		t.Errorf("toolCall = %+v", tc)
	}
	if tc.Function.Arguments != `{"x":1}` {
		t.Errorf("arguments = %q, want {\"x\":1}", tc.Function.Arguments)
	}
}

// convertMessages: user с блоками text и tool_result.
func TestConvertMessagesUserToolResult(t *testing.T) {
	mr := &ModelRouter{}
	areq := &anthropicMsgReq{
		Messages: []anthropicMsg{
			{Role: "user", Content: []interface{}{
				map[string]interface{}{"type": "text", "text": "Результат:"},
				map[string]interface{}{"type": "tool_result", "tool_use_id": "tu-1", "content": "ok"},
			}},
		},
	}
	msgs := mr.convertMessages(areq)
	if len(msgs) < 1 {
		t.Fatal("messages must not be empty")
	}
	// Должно появиться сообщение роли tool с tool_call_id.
	found := false
	for _, m := range msgs {
		if m.Role == "tool" && m.ToolCallID == "tu-1" {
			found = true
		}
	}
	if !found {
		t.Errorf("no tool message with tool_call_id=tu-1 in %+v", msgs)
	}
}

// convertMessages: пустой system не добавляет сообщение.
func TestConvertMessagesEmptySystem(t *testing.T) {
	mr := &ModelRouter{}
	areq := &anthropicMsgReq{
		System:   json.RawMessage(`""`),
		Messages: []anthropicMsg{{Role: "user", Content: "hi"}},
	}
	msgs := mr.convertMessages(areq)
	if len(msgs) != 1 {
		t.Fatalf("messages = %d, want 1 (empty system skipped)", len(msgs))
	}
	if msgs[0].Role != "user" {
		t.Errorf("role = %q, want user", msgs[0].Role)
	}
}
