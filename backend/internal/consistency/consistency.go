// Package consistency — типы и детерминированный скоринг отчёта проверки
// консистентности артефактов проекта: находки, веса категорий, вердикт
// pass/fail, разбор WBS-элементов из JSON. Вынесено из internal/api
// (ADR-068, B1 MR-22).
package consistency

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// Severity — важность находки.
type Severity string

const (
	SevBlocker Severity = "blocker"
	SevMajor   Severity = "major"
	SevMinor   Severity = "minor"
)

// Finding — одна находка проверки.
type Finding struct {
	Category   string `json:"category"` // structure|api|data|stack|estimate|security
	Severity   string `json:"severity"` // blocker|major|minor
	Message    string `json:"message"`
	Location   string `json:"location,omitempty"`
	Suggestion string `json:"suggestion,omitempty"`
}

// Report — отчёт проверки: скор 0..100, вердикт и находки.
type Report struct {
	Score    int       `json:"score"`
	Verdict  string    `json:"verdict"` // pass|fail
	Findings []Finding `json:"findings"`
}

// Weights — веса категорий метрики (сумма 100). Порог приёмки: >=85 без блокеров.
var Weights = map[string]int{
	"structure": 30,
	"api":       25,
	"data":      20,
	"stack":     15,
	"estimate":  10,
}

// Bucket — security схлопывается в structure-бакет скора (блокеры всё равно
// валят вердикт).
func Bucket(cat string) string {
	if cat == "security" {
		return "structure"
	}
	return cat
}

const (
	penaltyBlocker = 25
	penaltyMajor   = 5
	penaltyMinor   = 1
)

// ScoreReport считает скор 0..100 и вердикт pass/fail.
func ScoreReport(findings []Finding) Report {
	pen := map[string]int{}
	blockers := 0
	for _, f := range findings {
		switch Severity(f.Severity) {
		case SevBlocker:
			blockers++
			pen[Bucket(f.Category)] += penaltyBlocker
		case SevMajor:
			pen[Bucket(f.Category)] += penaltyMajor
		default:
			pen[Bucket(f.Category)] += penaltyMinor
		}
	}
	score := 100
	for cat, w := range Weights {
		if pen[cat] > w {
			pen[cat] = w
		}
		score -= pen[cat]
	}
	if score < 0 {
		score = 0
	}
	verdict := "pass"
	if score < 85 || blockers > 0 {
		verdict = "fail"
	}
	if findings == nil {
		findings = []Finding{}
	}
	return Report{Score: score, Verdict: verdict, Findings: findings}
}

// SeverityRank — порядок важности для сортировки (blocker → major → minor).
var SeverityRank = map[string]int{string(SevBlocker): 0, string(SevMajor): 1, string(SevMinor): 2}

// SortFindings — стабильный порядок находок, чтобы обрезка до лимита не
// зависела от порядка обхода map.
func SortFindings(fs []Finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if SeverityRank[a.Severity] != SeverityRank[b.Severity] {
			return SeverityRank[a.Severity] < SeverityRank[b.Severity]
		}
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		if a.Location != b.Location {
			return a.Location < b.Location
		}
		return a.Message < b.Message
	})
}

// WBSItem — элемент WBS, разобранный из JSON (фаза, эпик, история, задача).
type WBSItem struct {
	ID       string
	Name     string
	ParentID string
	Hours    float64
	RoleName string
}

// GetStr — первое строковое значение из map по одному из ключей.
func GetStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

// GetFloat — первое числовое значение из map по одному из ключей (число или
// строка с числом).
func GetFloat(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch n := v.(type) {
			case float64:
				return n, true
			case int:
				return float64(n), true
			case string:
				if f, err := strconv.ParseFloat(strings.TrimSpace(n), 64); err == nil {
					return f, true
				}
			}
		}
	}
	return 0, false
}

// ParseWBSItems — разбор массива WBS-элементов из JSON. parentKeys — ключи
// родителя по порядку приоритета. Часы: если поля нет — −1 (отдельная
// проверка не требуется).
func ParseWBSItems(raw json.RawMessage, parentKeys ...string) []WBSItem {
	var arr []map[string]any
	if err := json.Unmarshal(raw, &arr); err != nil || arr == nil {
		return nil
	}
	out := make([]WBSItem, 0, len(arr))
	for _, m := range arr {
		it := WBSItem{ID: GetStr(m, "id"), Name: GetStr(m, "name")}
		for _, k := range parentKeys {
			if v := GetStr(m, k); v != "" {
				it.ParentID = v
				break
			}
		}
		if h, ok := GetFloat(m, "estimatedHours", "hours"); ok {
			it.Hours = h
		} else {
			it.Hours = -1 // часов нет вообще — отдельная проверка не требуется
		}
		it.RoleName = GetStr(m, "roleName", "role")
		out = append(out, it)
	}
	return out
}
