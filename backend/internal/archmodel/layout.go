package archmodel

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// LayoutIssue — замечание к раскладке схемы.
type LayoutIssue struct {
	Severity string `json:"severity"` // error | warning
	Code     string `json:"code"`     // unbalanced | duplicate-id | dangling-rel | empty
	Message  string `json:"message"`
}

// LayoutReport — результат валидации раскладки схемы.
type LayoutReport struct {
	OK     bool          `json:"ok"`
	Issues []LayoutIssue `json:"issues"`
}

// nodeDeclRe — объявление узла PlantUML: Container(id, ...), Deployment_Node(id, ...),
// Person(id, ...), System(id, ...), System_Ext(id, ...), ContainerDb(id, ...).
var nodeDeclRe = regexp.MustCompile(`(?m)^\s*(?:Container|ContainerDb|ContainerQueue|Component|Deployment_Node|Node|Person|System|System_Ext|Actor|Rectangle|rectangle|node|database|queue|participant|actor)\s*\(\s*([A-Za-z0-9_]+)\s*,`)

// relRe — связь PlantUML: Rel_D(from, to, ...) или a --> b.
var relRe = regexp.MustCompile(`(?m)^\s*Rel_[A-Za-z]*\s*\(\s*([A-Za-z0-9_]+)\s*,\s*([A-Za-z0-9_]+)\s*,`)

// arrowRelRe — стрелочная связь: from --> to (в т.ч. ..>, -[hidden]D->).
var arrowRelRe = regexp.MustCompile(`(?m)^\s*([A-Za-z0-9_]+)\s+(?:-+[.>A-Za-z\[\]]*->|\.+>)\s+([A-Za-z0-9_]+)`)

// ValidateLayout проверяет раскладку схемы: сбалансированность блоков,
// дубли идентификаторов и связи, ссылающиеся на необъявленные узлы.
//
// Проверка идёт по коду PlantUML, а не по картинке: пересечения
// прямоугольников считает сам PlantUML при рендере, а здесь ловятся
// структурные дефекты, из-за которых схема разваливается.
func ValidateLayout(puml string) LayoutReport {
	rep := LayoutReport{OK: true}
	add := func(sev, code, msg string) {
		rep.OK = false
		rep.Issues = append(rep.Issues, LayoutIssue{Severity: sev, Code: code, Message: msg})
	}

	if strings.TrimSpace(puml) == "" {
		add("error", "empty", "схема пуста")
		return rep
	}

	// 1. Сбалансированность фигурных скобок блоков.
	if depth, line := unbalancedBraces(puml); depth != 0 {
		add("error", "unbalanced", fmt.Sprintf("не закрыт блок (открыт на строке %d)", line))
	}

	// 2. Дубли идентификаторов узлов.
	declared := map[string]int{}
	for _, m := range nodeDeclRe.FindAllStringSubmatch(puml, -1) {
		id := m[1]
		declared[id]++
	}
	var dups []string
	for id, n := range declared {
		if n > 1 {
			dups = append(dups, id)
		}
	}
	sort.Strings(dups)
	for _, id := range dups {
		add("warning", "duplicate-id", fmt.Sprintf("идентификатор %q объявлен %d раз", id, declared[id]))
	}

	// 3. Связи на необъявленные узлы.
	seen := map[string]bool{}
	check := func(from, to string) {
		for _, id := range []string{from, to} {
			if declared[id] > 0 || seen[id] {
				continue
			}
			seen[id] = true
			add("warning", "dangling-rel", fmt.Sprintf("связь ссылается на необъявленный узел %q", id))
		}
	}
	for _, m := range relRe.FindAllStringSubmatch(puml, -1) {
		check(m[1], m[2])
	}
	for _, m := range arrowRelRe.FindAllStringSubmatch(puml, -1) {
		check(m[1], m[2])
	}

	return rep
}

// unbalancedBraces — глубина вложенности блоков и строка первого незакрытого.
func unbalancedBraces(puml string) (int, int) {
	depth, openLine := 0, 0
	for i, line := range strings.Split(puml, "\n") {
		// Комментарии и подписи в кавычках скобок не считают.
		clean := stripQuoted(line)
		for _, r := range clean {
			switch r {
			case '{':
				if depth == 0 {
					openLine = i + 1
				}
				depth++
			case '}':
				depth--
			}
		}
	}
	return depth, openLine
}

// stripQuoted убирает содержимое кавычек: подписи узлов могут содержать
// фигурные скобки и не должны влиять на баланс блоков.
func stripQuoted(line string) string {
	var b strings.Builder
	inQuote := false
	for _, r := range line {
		if r == '"' {
			inQuote = !inQuote
			continue
		}
		if !inQuote {
			b.WriteRune(r)
		}
	}
	return b.String()
}
