// Package pumltext — чистка и разбор текста ответа модели: PlantUML-обёртки,
// markdown-фенсы, детект OpenAPI YAML, терпимое извлечение JSON-строк.
// Вынесено из internal/api (ADR-068, B1 MR-13).
package pumltext

import (
	"strconv"
	"strings"
)

// LooksLikeOpenAPIYAML проверяет, что строка начинается с YAML-ключа "openapi:"
// (пропуская пустые строки, комментарии и маркер документа "---").
func LooksLikeOpenAPIYAML(s string) bool {
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || t == "---" || strings.HasPrefix(t, "#") {
			continue
		}
		return strings.HasPrefix(strings.ToLower(t), "openapi:")
	}
	return false
}

// StripPumlWrapping снимает markdown-фенсы и обёртку @startuml/@enduml,
// если модель завернула YAML-спеку в PlantUML-код.
func StripPumlWrapping(s string) string {
	s = CleanPumlCode(s)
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
	return CleanPumlCode(s)
}

// CleanPumlCode trims whitespace and strips markdown code fences that
// some models embed inside the pumlCode JSON string value.
func CleanPumlCode(code string) string {
	code = strings.TrimSpace(code)
	code = strings.TrimPrefix(code, "```puml")
	code = strings.TrimPrefix(code, "```plantuml")
	code = strings.TrimPrefix(code, "```")
	code = strings.TrimSuffix(code, "```")
	return strings.TrimSpace(code)
}

// EnsurePumlWrapping adds @startuml/@enduml if missing, and strips
// any stray markdown code fences that survived JSON-level cleaning.
func EnsurePumlWrapping(code string) string {
	code = strings.TrimSpace(code)
	// OpenAPI YAML — не PlantUML: не оборачиваем его в @startuml/@enduml.
	if LooksLikeOpenAPIYAML(code) {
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

// C4Fields — поля диаграммы, извлечённые терпимым сканером.
type C4Fields struct {
	PumlCode    string
	OpenAPISpec string
	Summary     string
}

// ParseC4Lenient извлекает pumlCode/openapiSpec/summary из сырого текста,
// терпя сырые переводы строк внутри JSON-строковых значений.
func ParseC4Lenient(raw string) (C4Fields, bool) {
	var out C4Fields
	found := false
	if v, ok := ExtractJSONStringLenient(raw, "pumlCode"); ok {
		out.PumlCode = v
		found = true
	}
	if v, ok := ExtractJSONStringLenient(raw, "openapiSpec"); ok {
		out.OpenAPISpec = v
		found = true
	}
	if v, ok := ExtractJSONStringLenient(raw, "summary"); ok {
		out.Summary = v
		found = true
	}
	return out, found
}

// ExtractJSONStringLenient находит `"key": "value"` и возвращает value,
// превращая сырые переводы строк внутри значения в \n. Стандартные
// escape-последовательности разбирает strconv.Unquote. Без точного
// закрывающего терминатора (оборванный JSON) возвращает false.
func ExtractJSONStringLenient(raw, key string) (string, bool) {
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
