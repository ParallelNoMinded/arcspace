package ai

import (
	"encoding/json"
	"fmt"
	"strings"

	"arcspace/backend/internal/mcp"
)

func (mr *ModelRouter) convertMessages(areq *anthropicMsgReq) []openaiMsg {
	msgs := make([]openaiMsg, 0, len(areq.Messages)+1)

	if areq.System != nil {
		var sysStr string
		if err := json.Unmarshal(areq.System, &sysStr); err == nil && sysStr != "" {
			msgs = append(msgs, openaiMsg{Role: "system", Content: sysStr})
		}
	}

	for _, m := range areq.Messages {
		if m.Role == "assistant" {
			content := ""
			var toolCalls []openaiToolCall
			switch v := m.Content.(type) {
			case string:
				content = v
			case []interface{}:
				for _, block := range v {
					if b, ok := block.(map[string]interface{}); ok {
						switch b["type"] {
						case "text":
							if t, ok := b["text"].(string); ok {
								content += t
							}
						case "tool_use":
							tc := openaiToolCall{
								ID:   getString(b, "id"),
								Type: "function",
								Function: openaiFuncCall{
									Name:      getString(b, "name"),
									Arguments: toJSON(b["input"]),
								},
							}
							toolCalls = append(toolCalls, tc)
						}
					}
				}
			}
			msg := openaiMsg{Role: "assistant", Content: content}
			if len(toolCalls) > 0 {
				msg.ToolCalls = toolCalls
			}
			msgs = append(msgs, msg)
		} else if m.Role == "user" {
			content := ""
			switch v := m.Content.(type) {
			case string:
				content = v
			case []interface{}:
				for _, block := range v {
					if b, ok := block.(map[string]interface{}); ok {
						if b["type"] == "text" {
							if t, ok := b["text"].(string); ok {
								content += t
							}
						} else if b["type"] == "tool_result" {
							msgs = append(msgs, openaiMsg{
								Role:       "tool",
								ToolCallID: getString(b, "tool_use_id"),
								Content:    getString(b, "content"),
							})
						}
					}
				}
				continue
			}
			msgs = append(msgs, openaiMsg{Role: "user", Content: content})
		}
	}
	return msgs
}

func convertTools(anthropicTools []anthropicTool, mcpHost *mcp.MCPHost) []openaiTool {
	var tools []openaiTool

	if mcpHost != nil {
		for _, t := range mcpHost.AllTools() {
			params := t.Tool.InputSchema
			paramsRaw, _ := json.Marshal(params)
			tools = append(tools, openaiTool{
				Type: "function",
				Function: openaiFunction{
					Name:        fmt.Sprintf("%s__%s", t.SkillName, t.Tool.Name),
					Description: t.Tool.Description,
					Parameters:  paramsRaw,
				},
			})
		}
	}

	for _, t := range anthropicTools {
		tools = append(tools, openaiTool{
			Type: "function",
			Function: openaiFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.InputSchema,
			},
		})
	}

	return tools
}

func getString(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func parseToolName(name string) (skillName, toolName string) {
	if idx := strings.Index(name, "__"); idx > 0 {
		return name[:idx], name[idx+2:]
	}
	return "arcspace-mcp", name
}

func toJSON(v interface{}) string {
	if v == nil {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}
