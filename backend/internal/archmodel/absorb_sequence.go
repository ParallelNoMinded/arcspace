package archmodel

import (
	"regexp"
	"strings"
)

var (
	// seqHeaderRe — заголовок раздела сценария: «== Сценарий 1: Название (ST-1) ==».
	seqHeaderRe = regexp.MustCompile(`^\s*==\s*(.+?)\s*==\s*$`)
	// seqStepRe — сообщение Sequence: «from -> to: подпись».
	seqStepRe = regexp.MustCompile(`^\s*([A-Za-z0-9_]+)\s*-{1,2}>{1,2}\s*([A-Za-z0-9_]+)\s*:\s*(.*)$`)
	// seqNumPrefixRe — нумерация раздела: «Сценарий 1: ».
	seqNumPrefixRe = regexp.MustCompile(`(?i)^сценарий\s+\d+\s*:\s*`)
	// seqStorySuffixRe — история в конце названия: « (ST-1)».
	seqStorySuffixRe = regexp.MustCompile(`\s*\(([A-Za-z]{1,3}-?\d+)\)\s*$`)
)

// AbsorbSequenceEdits втягивает в модель ручные правки Sequence: разделы
// сценариев и шаги, которые архитектор добавил или изменил в PlantUML.
// Код, совпадающий с отрисовкой модели, пропускается. Сценарии заменяются
// целиком (в отличие от схем C4, где удаления не втягиваются): Sequence —
// это и есть сценарии модели. Возвращает true, если модель изменилась.
func AbsorbSequenceEdits(m *Model, code string) bool {
	if strings.TrimSpace(code) == "" {
		return false
	}
	if d := RenderTab(m, "sequence"); d != nil && code == d.PumlCode {
		return false
	}
	scenarios := parseSequenceScenarios(m, code)
	if len(scenarios) == 0 {
		return false
	}
	before := m.Clone()
	m.Scenarios = scenarios
	m.Normalize()
	return !m.Equal(before)
}

// parseSequenceScenarios разбирает PlantUML Sequence обратно в сценарии:
// разделы «== … ==» — сценарии, строки «from -> to: подпись» — шаги.
func parseSequenceScenarios(m *Model, code string) []Scenario {
	ops := map[string]Operation{}
	for _, op := range m.Operations {
		ops[op.ID] = op
	}
	var out []Scenario
	var cur *Scenario
	for _, line := range strings.Split(code, "\n") {
		line = strings.TrimRight(line, "\r")
		if h := seqHeaderRe.FindStringSubmatch(line); h != nil {
			title := strings.TrimSpace(seqNumPrefixRe.ReplaceAllString(h[1], ""))
			sc := Scenario{Name: title}
			if sm := seqStorySuffixRe.FindStringSubmatch(title); sm != nil {
				sc.StoryID = sm[1]
				sc.Name = strings.TrimSpace(seqStorySuffixRe.ReplaceAllString(title, ""))
			}
			out = append(out, sc)
			cur = &out[len(out)-1]
			continue
		}
		if cur == nil {
			continue
		}
		st := seqStepRe.FindStringSubmatch(line)
		if st == nil {
			continue
		}
		step := Step{From: st[1], To: st[2], Label: strings.TrimSpace(st[3])}
		// Операция API — по префиксу подписи «METHOD /path».
		for _, op := range ops {
			call := op.Method + " " + op.Path
			if step.Label == call || strings.HasPrefix(step.Label, call+" ") || strings.HasPrefix(step.Label, call+"(") {
				step.OperationID = op.ID
				break
			}
		}
		cur.Steps = append(cur.Steps, step)
	}
	// Сценарий без шагов не нужен.
	kept := out[:0]
	for _, sc := range out {
		if len(sc.Steps) > 0 {
			kept = append(kept, sc)
		}
	}
	return kept
}
