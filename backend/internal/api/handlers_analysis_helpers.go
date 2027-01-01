package api

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"arcspace/backend/internal/aijson"
	"arcspace/backend/internal/observability"
	"arcspace/backend/internal/wbsapi"
)


// cleanAIJSON — снятие обёрток ответа модели (вынесено в wbsapi).
func cleanAIJSON(raw string) string { return wbsapi.CleanAIJSON(raw) }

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

func truncate(s string, n int) string { return aijson.Truncate(s, n) }

func parseArrayResponse[T any](raw string, key string) []T {
	return aijson.ParseArrayResponse[T](raw, key)
}
