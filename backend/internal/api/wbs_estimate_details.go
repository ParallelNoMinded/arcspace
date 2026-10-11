package api

import (
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Структурированное обоснование оценки задачи (ADR-027, «качество обоснования»).
// Помимо краткого вывода (estimateRationale) модель отдаёт: декомпозицию полной
// оценки по работам, факторы сложности относительно норматива, допущения
// (границы работ), что ускоряет AI-разработка и уверенность в оценке.
// Код приводит декомпозицию к итоговым часам задачи (норматив × коэффициент),
// чтобы цифры в обосновании не расходились с оценкой.

// EstimateItem — одна работа в декомпозиции полной оценки.
type EstimateItem struct {
	Work  string  `json:"work"`
	Hours float64 `json:"hours"`
}

// EstimateDetails — подробное обоснование оценки задачи.
type EstimateDetails struct {
	Breakdown   []EstimateItem `json:"breakdown,omitempty"`
	Drivers     []string       `json:"drivers,omitempty"`
	Assumptions string         `json:"assumptions,omitempty"`
	AIRationale string         `json:"aiRationale,omitempty"`
	// Confidence — "high" | "medium" | "low".
	Confidence string `json:"confidence,omitempty"`
	// BreakdownAdjusted — разбивка модели не сходилась с итоговыми часами и была
	// пропорционально приведена к ним (часы задачи считает норматив, не модель).
	BreakdownAdjusted bool `json:"breakdownAdjusted,omitempty"`
}

var listSplitRe = regexp.MustCompile(`[\n;]+`)

// aiStringList — список строк из ответа модели: массив или одна строка
// (разбивается по переносам строк и «;»).
type aiStringList []string

func (l *aiStringList) UnmarshalJSON(b []byte) error {
	var arr []aiText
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
	var s aiText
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

// aiEstimateItem — элемент декомпозиции из ответа модели: {work|item|name|title, hours}.
type aiEstimateItem struct {
	Work  string
	Hours float64
}

func (it *aiEstimateItem) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		var s aiText
		if json.Unmarshal(b, &s) == nil {
			it.Work = string(s)
		}
		return nil
	}
	for _, k := range []string{"work", "item", "name", "title", "task", "description"} {
		if v, ok := raw[k]; ok {
			var s aiText
			if json.Unmarshal(v, &s) == nil && s != "" {
				it.Work = string(s)
				break
			}
		}
	}
	for _, k := range []string{"hours", "h", "estimatedHours", "time"} {
		if v, ok := raw[k]; ok {
			var n aiNumber
			if json.Unmarshal(v, &n) == nil {
				it.Hours = float64(n)
				break
			}
		}
	}
	return nil
}

// normalizeConfidence приводит уверенность к high|medium|low ("" — не указана).
func normalizeConfidence(s string) string {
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

// estimateDetails собирает подробное обоснование из ответа модели (nil — пусто).
func (t AIGeneratedTask) estimateDetails() *EstimateDetails {
	d := &EstimateDetails{
		Drivers:     []string(t.EstimateDrivers),
		Assumptions: strings.TrimSpace(string(t.EstimateAssumptions)),
		AIRationale: strings.TrimSpace(string(t.AIRationale)),
		Confidence:  normalizeConfidence(string(t.EstimateConfidence)),
	}
	for _, it := range t.EstimateBreakdown {
		w := strings.TrimSpace(it.Work)
		if w == "" || it.Hours <= 0 || math.IsNaN(it.Hours) || math.IsInf(it.Hours, 0) {
			continue
		}
		d.Breakdown = append(d.Breakdown, EstimateItem{Work: w, Hours: it.Hours})
	}
	if len(d.Breakdown) == 0 && len(d.Drivers) == 0 && d.Assumptions == "" && d.AIRationale == "" && d.Confidence == "" {
		return nil
	}
	return d
}

// fitBreakdown приводит сумму декомпозиции к итоговым часам задачи: пропорционально,
// с шагом 0.5 ч (не меньше 0.5), остаток — на самую крупную работу. Идемпотентна:
// уже сходящаяся разбивка не меняется.
func fitBreakdown(d *EstimateDetails, total float64) {
	if d == nil || len(d.Breakdown) == 0 || total <= 0 {
		return
	}
	sum := 0.0
	for _, it := range d.Breakdown {
		sum += it.Hours
	}
	if sum <= 0 || math.Abs(sum-total) < 0.05 {
		return
	}
	k := total / sum
	biggest, acc := 0, 0.0
	for i := range d.Breakdown {
		h := math.Max(0.5, math.Round(d.Breakdown[i].Hours*k*2)/2)
		d.Breakdown[i].Hours = h
		acc += h
		if h > d.Breakdown[biggest].Hours {
			biggest = i
		}
	}
	rest := roundHours(d.Breakdown[biggest].Hours + total - acc)
	if rest > 0 {
		d.Breakdown[biggest].Hours = rest
	}
	d.BreakdownAdjusted = true
}

// truncateRunes обрезает строку до n символов (для контекста промпта).
func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// taskProjectContext — краткий контекст проекта для промпта генерации задач:
// сводка анализа, иначе начало требований. Без него модель обосновывает часы
// общими словами — не видит стек, интеграции и нефункциональные требования.
func taskProjectContext(summary, requirements string) string {
	if s := strings.TrimSpace(summary); s != "" {
		return truncateRunes(s, 1500)
	}
	return truncateRunes(strings.TrimSpace(requirements), 1500)
}
