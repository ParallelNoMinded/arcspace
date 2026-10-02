package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"arcspace/backend/internal/observability"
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

func parseC4Response(ctx context.Context, raw string) *C4Diagram {
	cleaned := cleanAIJSON(raw)

	// Спан c4.parse: здесь видно, вернул ли модель валидный JSON/YAML/PlantUML
	// — главная точка диагностики «почему не сгенерировалось».
	var span trace.Span
	if rt := observability.Global(); rt != nil && rt.Tracer != nil {
		ctx, span = rt.Tracer.Start(ctx, "c4.parse")
		defer func() {
			if span != nil {
				span.End()
			}
		}()
	}
	logger := observability.FromContext(ctx)

	var parsed struct {
		PumlCode      string `json:"pumlCode"`
		OpenAPISpec string `json:"openapiSpec"`
		Summary     string `json:"summary"`
	}
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		// Lenient recovery: модели иногда кладут PlantUML с РЕАЛЬНЫМИ
		// переводами строк внутрь JSON-строки (вместо \n) — стандартный
		// Unmarshal такое отвергает ("invalid character '\n' in string
		// literal"). Извлекаем значения терпимым сканером.
		if rec, ok := parseC4Lenient(cleaned); ok {
			if span != nil {
				span.SetAttributes(attribute.String("parse.result", "lenient_multiline"))
			}
			logger.WarnContext(ctx, "parseC4Response: recovered multiline JSON",
				"puml_len", len(rec.PumlCode))
			if strings.TrimSpace(rec.PumlCode) == "" && strings.TrimSpace(rec.OpenAPISpec) == "" {
				return nil
			}
			return finishC4Diagram(rec.PumlCode, rec.OpenAPISpec, rec.Summary)
		}
		// Some models return bare PlantUML instead of JSON — accept it as pumlCode.
		if strings.HasPrefix(cleaned, "@startuml") {
			puml := cleanPumlCode(cleaned)
			// Возможен OpenAPI YAML, завёрнутый моделью в @startuml/@enduml.
			if unwrapped := stripPumlWrapping(puml); looksLikeOpenAPIYAML(unwrapped) {
				if span != nil {
					span.SetAttributes(attribute.String("parse.result", "bare_yaml_in_startuml"))
				}
				return &C4Diagram{OpenAPISpec: unwrapped}
			}
			if span != nil {
				span.SetAttributes(attribute.String("parse.result", "bare_plantuml"))
			}
			out := &C4Diagram{PumlCode: puml}
			out.PumlCode = ensurePumlWrapping(out.PumlCode)
			return out
		}
		// API Map: модели могут вернуть голый OpenAPI YAML без JSON-обёртки —
		// принимаем его как openapiSpec, иначе генерация теряется целиком.
		if looksLikeOpenAPIYAML(cleaned) {
			if span != nil {
				span.SetAttributes(attribute.String("parse.result", "bare_yaml"))
			}
			return &C4Diagram{OpenAPISpec: strings.TrimSpace(cleaned)}
		}
		// Truncate-aware recovery: если JSON оборван на max_tokens,
		// он начинается с '{' но не имеет закрывающего '}'.
		// В этом случае пытаемся извлечь openapiSpec из середины обрезанного текста.
		if strings.HasPrefix(cleaned, "{") && !strings.HasSuffix(cleaned, "}") {
			if yamlStart := strings.Index(cleaned, `"openapiSpec"`); yamlStart >= 0 {
				quotePos := strings.Index(cleaned[yamlStart:], `"`) + yamlStart + 1
				if quotePos > yamlStart {
					yamlValue := cleaned[quotePos:]
					if len(yamlValue) > 0 {
						var extractedYAML string
						if strings.HasPrefix(yamlValue, `"`) {
							extractedYAML = yamlValue[1:]
							if endIdx := strings.Index(extractedYAML, `"`); endIdx >= 0 {
								extractedYAML = extractedYAML[:endIdx]
							}
							extractedYAML = strings.ReplaceAll(extractedYAML, `\"`, `"`)
							extractedYAML = strings.ReplaceAll(extractedYAML, `\\`, `\`)
						} else {
							extractedYAML = yamlValue
						}
						extractedYAML = strings.TrimSpace(extractedYAML)
						if looksLikeOpenAPIYAML(extractedYAML) {
							if span != nil {
								span.SetAttributes(attribute.String("parse.result", "truncated_json_recovered"))
							}
							logger.WarnContext(ctx, "parseC4Response: recovered truncated JSON",
								"yaml_len", len(extractedYAML))
							return &C4Diagram{OpenAPISpec: extractedYAML}
						}
					}
				}
			}
		}

		if span != nil {
			span.SetStatus(codes.Error, "unparseable AI response")
			span.SetAttributes(attribute.String("parse.result", "unparseable"))
		}
		logger.WarnContext(ctx, "parseC4Response failed",
			"error", err, "raw_preview", truncate(raw, 200))
		return nil
	}
	if parsed.PumlCode == "" && parsed.OpenAPISpec == "" {
		if span != nil {
			span.SetStatus(codes.Error, "empty AI response")
			span.SetAttributes(attribute.String("parse.result", "empty"))
		}
		logger.WarnContext(ctx, "parseC4Response empty content", "raw", truncate(raw, 300))
		return nil
	}

	out := &C4Diagram{PumlCode: parsed.PumlCode, OpenAPISpec: parsed.OpenAPISpec, Summary: parsed.Summary}

	// Clean pumlCode: trim whitespace, strip any inner code fences
	out.PumlCode = cleanPumlCode(out.PumlCode)

	// API Map: модели иногда кладут OpenAPI YAML в pumlCode вместо openapiSpec
	// (в том числе завёрнутым в @startuml/@enduml или ```-фенсы). Сначала снимаем
	// обёртку, затем распознаём YAML — и переносим его в OpenAPISpec, чтобы в
	// Swagger-редактор попала валидная спецификация.
	if out.OpenAPISpec == "" {
		if unwrapped := stripPumlWrapping(out.PumlCode); looksLikeOpenAPIYAML(unwrapped) {
			out.OpenAPISpec = unwrapped
			out.PumlCode = ""
		}
	} else {
		out.OpenAPISpec = stripPumlWrapping(out.OpenAPISpec)
	}

	// Ensure @startuml/@enduml wrapping (только для PlantUML-кода)
	if out.PumlCode != "" {
		out.PumlCode = ensurePumlWrapping(out.PumlCode)
	}

	return out
}

// c4Fields — поля диаграммы, извлечённые терпимым сканером.
type c4Fields struct {
	PumlCode    string
	OpenAPISpec string
	Summary     string
}

// parseC4Lenient извлекает pumlCode/openapiSpec/summary из сырого текста,
// терпя сырые переводы строк внутри JSON-строковых значений.
func parseC4Lenient(raw string) (c4Fields, bool) {
	var out c4Fields
	found := false
	if v, ok := extractJSONStringLenient(raw, "pumlCode"); ok {
		out.PumlCode = v
		found = true
	}
	if v, ok := extractJSONStringLenient(raw, "openapiSpec"); ok {
		out.OpenAPISpec = v
		found = true
	}
	if v, ok := extractJSONStringLenient(raw, "summary"); ok {
		out.Summary = v
		found = true
	}
	return out, found
}

// extractJSONStringLenient находит `"key": "value"` и возвращает value,
// превращая сырые переводы строк внутри значения в \n. Стандартные
// escape-последовательности разбирает strconv.Unquote. Без точного
// закрывающего терминатора (оборванный JSON) возвращает false.
func extractJSONStringLenient(raw, key string) (string, bool) {
	idx := strings.Index(raw, `"`+key+`"`)
	if idx < 0 {
		return "", false
	}
	i := idx + len(key) + 2
	skipWS := func() {
		for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t' || raw[i] == '\n' || raw[i] == '\r') {
			i++
		}
	}
	skipWS()
	if i >= len(raw) || raw[i] != ':' {
		return "", false
	}
	i++
	skipWS()
	if i >= len(raw) || raw[i] != '"' {
		return "", false
	}
	i++
	var sb strings.Builder
	for ; i < len(raw); i++ {
		ch := raw[i]
		if ch == '\\' && i+1 < len(raw) {
			sb.WriteByte(ch)
			i++
			sb.WriteByte(raw[i])
			continue
		}
		if ch == '"' {
			s, err := strconv.Unquote(`"` + sb.String() + `"`)
			if err != nil {
				return "", false
			}
			return s, true
		}
		if ch == '\n' || ch == '\r' {
			sb.WriteString("\\n")
			if ch == '\r' && i+1 < len(raw) && raw[i+1] == '\n' {
				i++
			}
			continue
		}
		sb.WriteByte(ch)
	}
	return "", false
}

// finishC4Diagram — общая постобработка извлечённых полей:
// чистка puml, детект YAML в pumlCode, @startuml/@enduml.
func finishC4Diagram(puml, spec, summary string) *C4Diagram {
	out := &C4Diagram{PumlCode: puml, OpenAPISpec: spec, Summary: summary}
	out.PumlCode = cleanPumlCode(out.PumlCode)
	if out.OpenAPISpec == "" {
		if unwrapped := stripPumlWrapping(out.PumlCode); looksLikeOpenAPIYAML(unwrapped) {
			out.OpenAPISpec = unwrapped
			out.PumlCode = ""
		}
	} else {
		out.OpenAPISpec = stripPumlWrapping(out.OpenAPISpec)
	}
	if out.PumlCode != "" {
		out.PumlCode = ensurePumlWrapping(out.PumlCode)
	}
	return out
}

// looksLikeOpenAPIYAML проверяет, что строка начинается с YAML-ключа "openapi:"
// (пропуская пустые строки, комментарии и маркер документа "---").
func looksLikeOpenAPIYAML(s string) bool {
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || t == "---" || strings.HasPrefix(t, "#") {
			continue
		}
		return strings.HasPrefix(strings.ToLower(t), "openapi:")
	}
	return false
}

// stripPumlWrapping снимает markdown-фенсы и обёртку @startuml/@enduml,
// если модель завернула YAML-спеку в PlantUML-код.
func stripPumlWrapping(s string) string {
	s = cleanPumlCode(s)
	if strings.HasPrefix(s, "@startuml") {
		idx := strings.IndexByte(s, '\n')
		if idx < 0 {
			return ""
		}
		s = s[idx+1:]
	}
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "@enduml") {
		s = strings.TrimSpace(strings.TrimSuffix(s, "@enduml"))
	}
	return cleanPumlCode(s)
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
	// OpenAPI YAML — не PlantUML: не оборачиваем его в @startuml/@enduml.
	if looksLikeOpenAPIYAML(code) {
		return code
	}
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
