package aijson

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Адаптеры полей ответа модели: модель присылает строку, число или массив
// вместо ожидаемого типа. Вынесено из internal/api (ADR-068, B1 MR-15).

// Text — текстовое поле ответа модели: строка, число или список строк.
type Text string

func (f *Text) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*f = Text(strings.TrimSpace(s))
		return nil
	}
	var arr []any
	if err := json.Unmarshal(b, &arr); err == nil {
		parts := make([]string, 0, len(arr))
		for _, v := range arr {
			if v == nil {
				continue
			}
			if t := strings.TrimSpace(fmt.Sprint(v)); t != "" {
				parts = append(parts, t)
			}
		}
		*f = Text(strings.Join(parts, "\n"))
		return nil
	}
	var v any
	if err := json.Unmarshal(b, &v); err == nil && v != nil {
		*f = Text(strings.TrimSpace(fmt.Sprint(v)))
	}
	return nil
}

// Number — число из ответа модели: число или строка («1.5», «1,5», «x1.5»).
type Number float64

func (n *Number) UnmarshalJSON(b []byte) error {
	var f float64
	if err := json.Unmarshal(b, &f); err == nil {
		*n = Number(f)
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		t := strings.TrimSpace(strings.ReplaceAll(strings.TrimLeft(strings.ToLower(s), "x×* "), ",", "."))
		end := 0
		for end < len(t) && (t[end] >= '0' && t[end] <= '9' || t[end] == '.') {
			end++
		}
		if v, err := strconv.ParseFloat(t[:end], 64); err == nil {
			*n = Number(v)
		}
	}
	return nil
}

var listSplitRe = regexp.MustCompile(`[\n;]+`)

// StringList — список строк из ответа модели: массив или одна строка
// (разбивается по переносам строк и «;»).
type StringList []string

func (l *StringList) UnmarshalJSON(b []byte) error {
	var arr []Text
	if err := json.Unmarshal(b, &arr); err == nil {
		out := make([]string, 0, len(arr))
		for _, v := range arr {
			if s := strings.TrimSpace(string(v)); s != "" {
				out = append(out, s)
			}
		}
		*l = out
		return nil
	}
	var s Text
	if err := json.Unmarshal(b, &s); err == nil {
		var out []string
		for _, part := range listSplitRe.Split(string(s), -1) {
			if p := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(part), "-•*")); p != "" {
				out = append(out, p)
			}
		}
		*l = out
	}
	return nil
}

// EstimateItem — элемент декомпозиции из ответа модели: {work|item|name|title, hours}.
type EstimateItem struct {
	Work  string
	Hours float64
}

func (it *EstimateItem) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		var s Text
		if json.Unmarshal(b, &s) == nil {
			it.Work = string(s)
		}
		return nil
	}
	for _, k := range []string{"work", "item", "name", "title", "task", "description"} {
		if v, ok := raw[k]; ok {
			var s Text
			if json.Unmarshal(v, &s) == nil && s != "" {
				it.Work = string(s)
				break
			}
		}
	}
	for _, k := range []string{"hours", "h", "estimatedHours", "time"} {
		if v, ok := raw[k]; ok {
			var n Number
			if json.Unmarshal(v, &n) == nil {
				it.Hours = float64(n)
				break
			}
		}
	}
	return nil
}

// NormalizeConfidence приводит уверенность к high|medium|low ("" — не указана).
func NormalizeConfidence(s string) string {
	t := strings.ToLower(strings.TrimSpace(s))
	switch {
	case t == "":
		return ""
	case strings.HasPrefix(t, "high"), strings.HasPrefix(t, "выс"):
		return "high"
	case strings.HasPrefix(t, "med"), strings.HasPrefix(t, "сред"):
		return "medium"
	case strings.HasPrefix(t, "low"), strings.HasPrefix(t, "низ"):
		return "low"
	}
	return ""
}
