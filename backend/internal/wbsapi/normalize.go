package wbsapi

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Нормализация ответов моделей: снятие обёрток и приведение типов полей WBS.
// Вынесено из internal/api (ADR-068, MR-4).

// wbsIDFields — поля-ссылки, которые приводятся к строке.
var wbsIDFields = []string{"id", "phaseId", "epicId", "storyId", "normId"}

// wbsTextFields — текстовые поля: модели присылают их списком строк
// (["критерий 1", "критерий 2"]), а в структурах это строка.
var wbsTextFields = []string{"name", "description", "acceptanceCriteria", "constraints", "businessValue", "assumptions", "roleName", "complexityLabel"}

// wbsFloatFields — числовые поля задач, которые модели присылают строкой.
var wbsFloatFields = []string{"estimatedHours", "riskMultiplier", "dailyHours", "customRate"}

func CleanAIJSON(raw string) string {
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


// CoerceWBSJSON приводит в массивах phases/epics/stories/tasks ответа модели
// поля-ссылки к строкам, orderIndex к целому, числовые поля задач к числу,
// а текстовые поля-списки склеивает в строку. Если ответ не
// разбирается как JSON-объект, возвращается без изменений (дальше сработают
// фолбэки parseArrayResponse).
func CoerceWBSJSON(raw string) string {
	cleaned := CleanAIJSON(raw)
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(cleaned), &obj); err != nil {
		return raw
	}
	changed := false
	for _, key := range []string{"phases", "epics", "stories", "tasks"} {
		arrRaw, ok := obj[key]
		if !ok {
			continue
		}
		var items []map[string]any
		if err := json.Unmarshal(arrRaw, &items); err != nil {
			continue
		}
		for _, it := range items {
			for _, f := range wbsIDFields {
				if v, ok := it[f]; ok {
					it[f] = FlexString(v)
				}
			}
			if v, ok := it["orderIndex"]; ok {
				it["orderIndex"] = FlexInt(v)
			}
			for _, f := range wbsTextFields {
				if v, ok := it[f]; ok {
					it[f] = FlexTextJoin(v)
				}
			}
			for _, f := range wbsFloatFields {
				if v, ok := it[f]; ok && v != nil {
					it[f] = FlexFloat(v)
				}
			}
		}
		b, err := json.Marshal(items)
		if err != nil {
			continue
		}
		obj[key] = b
		changed = true
	}
	if !changed {
		return raw
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return string(out)
}

func FlexString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(x)
	case float64:
		if x == math.Trunc(x) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return strings.TrimSpace(fmt.Sprint(x))
	}
}

func FlexTextJoin(v any) string {
	if arr, ok := v.([]any); ok {
		parts := make([]string, 0, len(arr))
		for _, x := range arr {
			if t := FlexString(x); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "\n")
	}
	return FlexString(v)
}

func FlexFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		t := strings.TrimSpace(strings.ReplaceAll(x, ",", "."))
		// "8h", "8 ч" — берём числовой префикс.
		end := 0
		for end < len(t) && (t[end] >= '0' && t[end] <= '9' || t[end] == '.') {
			end++
		}
		if f, err := strconv.ParseFloat(t[:end], 64); err == nil {
			return f
		}
	}
	return 0
}

func FlexInt(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
			return int(f)
		}
	}
	return 0
}


