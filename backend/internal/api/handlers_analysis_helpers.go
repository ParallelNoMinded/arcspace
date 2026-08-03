package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
)

func cleanAIJSON(raw string) string {
	s := strings.TrimSpace(raw)
	// Strip <thinking>...</thinking> wrapper some AI models add
	if start := strings.Index(s, "<thinking>"); start != -1 {
		if end := strings.Index(s, "</thinking>"); end != -1 {
			s = strings.TrimSpace(s[end+len("</thinking>"):])
		}
	}
	// Strip ```json / ```puml / ```plantuml / ``` code fences
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```puml")
	s = strings.TrimPrefix(s, "```plantuml")
	s = strings.TrimPrefix(s, "```text")
	s = strings.TrimPrefix(s, "```yaml")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

func parseC4Response(raw string) *C4Diagram {
	cleaned := cleanAIJSON(raw)

	var parsed struct {
		PumlCode      string `json:"pumlCode"`
		OpenAPISpec string `json:"openapiSpec"`
		Summary     string `json:"summary"`
	}
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		// Some models return bare PlantUML instead of JSON — accept it as pumlCode.
		if strings.HasPrefix(cleaned, "@startuml") {
			out := &C4Diagram{PumlCode: cleanPumlCode(cleaned)}
			out.PumlCode = ensurePumlWrapping(out.PumlCode)
			return out
		}
		slog.Warn("parseC4Response failed", "error", err, "raw_preview", truncate(raw, 200))
		return nil
	}
	if parsed.PumlCode == "" && parsed.OpenAPISpec == "" {
		slog.Warn("parseC4Response empty content", "raw", truncate(raw, 300))
		return nil
	}

	out := &C4Diagram{PumlCode: parsed.PumlCode, OpenAPISpec: parsed.OpenAPISpec, Summary: parsed.Summary}

	// Clean pumlCode: trim whitespace, strip any inner code fences
	out.PumlCode = cleanPumlCode(out.PumlCode)
	// Ensure @startuml/@enduml wrapping
	out.PumlCode = ensurePumlWrapping(out.PumlCode)

	return out
}

// cleanPumlCode trims whitespace and strips markdown code fences that
// some models embed inside the pumlCode JSON string value.
func cleanPumlCode(code string) string {
	code = strings.TrimSpace(code)
	code = strings.TrimPrefix(code, "```puml")
	code = strings.TrimPrefix(code, "```plantuml")
	code = strings.TrimPrefix(code, "```")
	code = strings.TrimSuffix(code, "```")
	return strings.TrimSpace(code)
}

// ensurePumlWrapping adds @startuml/@enduml if missing, and strips
// any stray markdown code fences that survived JSON-level cleaning.
func ensurePumlWrapping(code string) string {
	code = strings.TrimSpace(code)
	code = strings.TrimPrefix(code, "```puml")
	code = strings.TrimPrefix(code, "```plantuml")
	code = strings.TrimPrefix(code, "```")
	code = strings.TrimSuffix(code, "```")
	code = strings.TrimSpace(code)

	if !strings.HasPrefix(code, "@startuml") {
		code = "@startuml\n" + code
	}
	if !strings.HasSuffix(code, "@enduml") {
		code = code + "\n@enduml"
	}
	return code
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "..."
}

func parseArrayResponse[T any](raw string, key string) []T {
	cleaned := cleanAIJSON(raw)

	var parsed map[string]json.RawMessage
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		slog.Warn("parseArrayResponse: failed to parse JSON, trying raw extraction", "key", key, "error", err, "raw_preview", truncate(raw, 300))
		slog.Debug("parseArrayResponse: full raw", "key", key, "raw", raw)
		// Try bare array before parseArrayRaw (covers models returning [{...}] without key wrapper)
		if result := tryBareArray[T](cleaned); result != nil {
			slog.Info("parseArrayResponse: recovered bare array on map-parse failure", "key", key, "count", len(result))
			return result
		}
		return parseArrayRaw[T](cleaned, key)
	}
	rawArr, ok := parsed[key]
	if !ok {
		var rawResult []T
		if err := json.Unmarshal([]byte(cleaned), &rawResult); err == nil && len(rawResult) > 0 {
			slog.Info("parseArrayResponse: recovered from raw array (no key wrapper)", "key", key, "count", len(rawResult))
			return rawResult
		}
		slog.Warn("parseArrayResponse: key not found in response", "key", key, "available_keys", fmt.Sprintf("%v", getKeys(parsed)))
		return nil
	}
	var result []T
	if err := json.Unmarshal(rawArr, &result); err != nil {
		slog.Warn("parseArrayResponse: failed to unmarshal array", "key", key, "error", err, "raw_preview", truncate(string(rawArr), 300))
		return nil
	}
	if len(result) == 0 {
		slog.Warn("parseArrayResponse: empty array", "key", key)
	}
	return result
}

// parseArrayRaw извлекает массив по ключу из сырого JSON с помощью
// балансировки скобок, что позволяет пережить локальные дефекты JSON.
func parseArrayRaw[T any](raw string, key string) []T {
	arr := extractRawArray(raw, key)
	if arr == "" || arr == "[]" {
		return nil
	}
	var result []T
	if err := json.Unmarshal([]byte(arr), &result); err != nil {
		slog.Warn("parseArrayRaw: failed, trying loose parse", "key", key, "error", err, "preview", truncate(arr, 200))
		return looseParseArray[T](arr)
	}
	return result
}

// looseParseArray парсит JSON-массив объектов, извлекая каждый {…} объект
// через балансировку скобок, и пропуская битые элементы.
func looseParseArray[T any](raw string) []T {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "[") {
		return nil
	}
	var result []T
	i := 0
	for i < len(raw) {
		// Пропускаем до следующей {
		braceIdx := strings.IndexByte(raw[i:], '{')
		if braceIdx < 0 {
			break
		}
		i += braceIdx

		// Ищем закрывающую } с учётом вложенности и строк
		depth := 0
		inStr := false
		end := -1
		for j := i; j < len(raw); j++ {
			ch := raw[j]
			if inStr {
				if ch == '\\' {
					j++
					continue
				}
				if ch == '"' {
					inStr = false
				}
				continue
			}
			if ch == '"' {
				inStr = true
				continue
			}
			if ch == '{' {
				depth++
				continue
			}
			if ch == '}' {
				depth--
				if depth == 0 {
					end = j + 1
					break
				}
			}
		}
		if end < 0 {
			break
		}
		item := raw[i:end]
		i = end

		var v T
		if err := json.Unmarshal([]byte(item), &v); err != nil {
			slog.Debug("looseParseArray: skipping item", "error", err, "preview", truncate(item, 100))
			continue
		}
		result = append(result, v)
	}
	return result
}

// tryBareArray tries to parse the entire cleaned string as a raw JSON array []T.
// Some AI models return [{...}] without a {"key": [...]} wrapper.
func tryBareArray[T any](raw string) []T {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "[") {
		return nil
	}
	var result []T
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil
	}
	return result
}

// extractRawArray находит в тексте "[...]" для заданного ключа,
// корректно обрабатывая вложенные строки и escape-символы.
// Если массив не закрыт (обрезанный JSON), возвращает найденную часть.
func extractRawArray(raw string, key string) string {
	search := `"` + key + `":`
	idx := strings.Index(raw, search)
	if idx < 0 {
		return ""
	}
	rest := raw[idx+len(search):]
	bracketIdx := strings.IndexByte(rest, '[')
	if bracketIdx < 0 {
		return ""
	}
	start := idx + len(search) + bracketIdx

	depth := 0
	inString := false
	for i := start; i < len(raw); i++ {
		ch := raw[i]
		if inString {
			if ch == '\\' {
				i++
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			continue
		}
		if ch == '[' {
			depth++
			continue
		}
		if ch == ']' {
			depth--
			if depth == 0 {
				return raw[start : i+1]
			}
		}
	}
	// Обрезанный JSON — возвращаем что успели найти
	if depth > 0 {
		slog.Warn("extractRawArray: truncated array", "key", key)
		s := raw[start:len(raw)]
		s = strings.TrimRight(s, " \t\n\r,")
		return s + "]"
	}
	return ""
}

func getKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
