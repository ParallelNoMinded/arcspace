package passport

import (
	"encoding/json"
	"fmt"
	"strings"
)

const maxPRDChars = 60000

// numberedPRD prefixes each heading with its citation id, so the model can
// name sections the way the passport cites them.
func numberedPRD(prd string) string {
	sections := ParseSections(prd)
	byLine := map[int]string{}
	for _, s := range sections {
		byLine[s.StartLine] = s.ID
	}
	lines := strings.Split(prd, "\n")
	var b strings.Builder
	for i, l := range lines {
		if id, ok := byLine[i+1]; ok {
			b.WriteString("[" + id + "] ")
		}
		b.WriteString(strings.TrimRight(l, "\r"))
		b.WriteString("\n")
		if b.Len() > maxPRDChars {
			b.WriteString("\n[… PRD обрезан …]\n")
			break
		}
	}
	return b.String()
}

func dimensionList() string {
	var parts []string
	for _, d := range Dimensions {
		parts = append(parts, d+" ("+DimensionLabels[d]+")")
	}
	return strings.Join(parts, ", ")
}

func extractPrompt(prd string) string {
	return `Ты — системный архитектор. Составь архитектурный паспорт PRD: факты, которые PRD задаёт, и пробелы — решения, которые архитектуре нужны, а PRD их не принимает.

Измерения (поле dim): ` + dimensionList() + `.

Правила фактов:
- Факт — только то, что прямо написано в PRD. quote — дословная цитата из PRD (от 8 символов, одна строка), по ней факт проверяется; факт без точной цитаты будет отброшен.
- section — id раздела в квадратных скобках перед заголовком.
- Не выводи следствий и не добавляй версий, которых нет в тексте.

Правила пробелов:
- Пробел — выбор, без которого нельзя нарисовать схемы или оценить работы: технология хранилища, способ изоляции, очередь, оркестрация, IaC и CI/CD, наблюдаемость LLM, протоколы между сервисами, способ авторизации и т.п.
- Пробелом является и место, где PRD прямо оставляет выбор архитектору.
- На каждый пробел — НЕ МЕНЬШЕ 3 альтернатив. У каждой: name, summary, pros, cons, prdConflict (пусто, если не противоречит PRD; иначе — какому пункту и почему), hoursDelta (влияние на трудоёмкость, часы, может быть отрицательным), risk (low|medium|high), affects (какие контейнеры, хранилища, контуры, пайплайны она добавляет или убирает), recommended (true ровно у одной).
- escalate: true — если выбор меняет платформу, контуры безопасности или стоимость больше чем на 40 часов.
- Альтернативы — реальные технологии и подходы, совместимые с ограничениями PRD (облако, разрешённые сервисы). Версии не указывай.

Верни ТОЛЬКО JSON без markdown:
{"facts":[{"dim":"platform","key":"Облачный провайдер","value":"Cloud.ru","section":"§7.1","quote":"дословная строка"}],
 "gaps":[{"dim":"stores","title":"Поиск по базе знаний","why":"почему это пробел","section":"§6.5","escalate":true,
   "alternatives":[{"name":"…","summary":"…","pros":["…"],"cons":["…"],"prdConflict":"","hoursDelta":8,"risk":"low","affects":["…"],"recommended":true}]}]}

## PRD
` + numberedPRD(prd)
}

func alternativesPrompt(prd string, g Gap) string {
	have, _ := json.Marshal(g.Alternatives)
	return fmt.Sprintf(`Ты — системный архитектор. Для пробела архитектурного паспорта нужно не меньше %d альтернатив, сейчас их %d.
Пробел: %s (%s). %s
Уже есть: %s

Добавь недостающие альтернативы — другие технологии или подходы, совместимые с ограничениями PRD. Поля: name, summary, pros, cons, prdConflict, hoursDelta, risk (low|medium|high), affects, recommended (false).
Верни ТОЛЬКО JSON без markdown: {"alternatives":[...]}

## PRD (фрагмент)
%s`, MinAlternatives, len(g.Alternatives), g.Title, DimensionLabels[g.Dim], g.Why, string(have), truncateRunes(numberedPRD(prd), 20000))
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
