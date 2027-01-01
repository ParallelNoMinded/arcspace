package api

import (
	"math"
	"strings"
	"unicode/utf8"

	"arcspace/backend/internal/aijson"
)

// Структурированное обоснование оценки задачи (ADR-027, «качество обоснования»).
// Помимо краткого вывода (estimateRationale) модель отдаёт: декомпозицию полной
// оценки по работам, факторы сложности относительно норматива, допущения
// (границы работ), что ускоряет AI-разработка и уверенность в оценке.
// Код приводит декомпозицию к итоговым часам задачи (норматив × коэффициент),
// чтобы цифры в обосновании не расходились с оценкой.

// EstimateItem и EstimateDetails — алиасы на internal/wbsapi (ADR-068, MR-4).

// aiStringList, aiEstimateItem, normalizeConfidence — адаптеры ответа модели
// (вынесены в aijson, B1 MR-15).
type aiStringList = aijson.StringList

type aiEstimateItem = aijson.EstimateItem

func normalizeConfidence(s string) string { return aijson.NormalizeConfidence(s) }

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
