// Package aijson — устойчивый разбор JSON-ответов моделей: массивы по ключу,
// голые массивы, битые элементы, обрезанный JSON. Вынесено из internal/api
// (ADR-068, B1 MR-12).
package aijson

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"arcspace/backend/internal/wbsapi"
)

// Truncate — обрезка строки для логов.
func Truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "..."
}

// ParseArrayResponse разбирает массив по ключу из ответа модели.
func ParseArrayResponse[T any](raw string, key string) []T {
	cleaned := wbsapi.CleanAIJSON(raw)

	var parsed map[string]json.RawMessage
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		slog.Warn("parseArrayResponse: failed to parse JSON, trying raw extraction", "key", key, "error", err, "raw_preview", Truncate(raw, 300))
		slog.Debug("parseArrayResponse: full raw", "key", key, "raw", raw)
		// Try bare array before ParseArrayRaw (covers models returning [{...}] without key wrapper)
		if result := TryBareArray[T](cleaned); result != nil {
			slog.Info("parseArrayResponse: recovered bare array on map-parse failure", "key", key, "count", len(result))
			return result
		}
		return ParseArrayRaw[T](cleaned, key)
	}
	rawArr, ok := parsed[key]
	if !ok {
		var rawResult []T
		if err := json.Unmarshal([]byte(cleaned), &rawResult); err == nil && len(rawResult) > 0 {
			slog.Info("parseArrayResponse: recovered from raw array (no key wrapper)", "key", key, "count", len(rawResult))
			return rawResult
		}
		slog.Warn("parseArrayResponse: key not found in response", "key", key, "available_keys", fmt.Sprintf("%v", GetKeys(parsed)))
		return nil
	}
	var result []T
	if err := json.Unmarshal(rawArr, &result); err != nil {
		slog.Warn("parseArrayResponse: failed to unmarshal array", "key", key, "error", err, "raw_preview", Truncate(string(rawArr), 300))
		return nil
	}
	if len(result) == 0 {
		slog.Warn("parseArrayResponse: empty array", "key", key)
	}
	return result
}

// ParseArrayRaw извлекает массив по ключу из сырого JSON с помощью
// балансировки скобок, что позволяет пережить локальные дефекты JSON.
func ParseArrayRaw[T any](raw string, key string) []T {
	arr := ExtractRawArray(raw, key)
	if arr == "" || arr == "[]" {
		return nil
	}
	var result []T
	if err := json.Unmarshal([]byte(arr), &result); err != nil {
		slog.Warn("parseArrayRaw: failed, trying loose parse", "key", key, "error", err, "preview", Truncate(arr, 200))
		return LooseParseArray[T](arr)
	}
	return result
}

// LooseParseArray парсит JSON-массив объектов, извлекая каждый {…} объект
// через балансировку скобок, и пропуская битые элементы.
func LooseParseArray[T any](raw string) []T {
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
			slog.Debug("looseParseArray: skipping item", "error", err, "preview", Truncate(item, 100))
			continue
		}
		result = append(result, v)
	}
	return result
}

// TryBareArray tries to parse the entire cleaned string as a raw JSON array []T.
// Some AI models return [{...}] without a {"key": [...]} wrapper.
func TryBareArray[T any](raw string) []T {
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

// ExtractRawArray находит в тексте "[...]" для заданного ключа,
// корректно обрабатывая вложенные строки и escape-символы.
// Если массив не закрыт (обрезанный JSON), возвращает найденную часть.
func ExtractRawArray(raw string, key string) string {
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
		s := raw[start:]
		s = strings.TrimRight(s, " \t\n\r,")
		return s + "]"
	}
	return ""
}

// GetKeys — ключи JSON-объекта.
func GetKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
