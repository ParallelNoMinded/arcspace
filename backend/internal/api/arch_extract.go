package api

// Разбор артефактов проекта в нормализованные элементы архитектуры для меры
// качества (quality_metric.go) и метрики дрейфа (drift.go): C4-макросы с
// вложенностью и связями, участники и сообщения Sequence, таблицы и связи ERD,
// эндпоинты OpenAPI. Только regex/построчный разбор, без LLM: один вход —
// один результат.

import (
	"sort"
)

// archFacts — разобранные артефакты проекта.
type archFacts struct {
	C1, C2, C3, Deploy pumlDiagram
	Seq                seqDiagram
	ER                 erDiagram
	API                apiSpec
}

func extractArchFacts(in CheckInput) archFacts {
	return archFacts{
		C1:     parseC4(in.Diagrams["c1"]),
		C2:     parseC4(in.Diagrams["c2"]),
		C3:     parseC4(in.Diagrams["c3"]),
		Deploy: parseC4(in.Diagrams["deploy"]),
		Seq:    parseSequence(in.Diagrams["sequence"]),
		ER:     parseER(in.Diagrams["er"]),
		API:    parseOpenAPI(in.Spec),
	}
}

// presentCount — сколько из 7 артефактов есть.
func (f archFacts) presentCount() int {
	n := 0
	for _, p := range []bool{f.C1.Present, f.C2.Present, f.C3.Present, f.Deploy.Present, f.Seq.Present, f.ER.Present, f.API.Present} {
		if p {
			n++
		}
	}
	return n
}

func elemsOfKind(es []archElem, kinds ...string) []archElem {
	var out []archElem
	for _, e := range es {
		for _, k := range kinds {
			if e.Kind == k {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// elemMatch — один и тот же элемент: совпал канонический id или канонический label.
func elemMatch(a, b archElem) bool {
	if ca := canonID(a.ID); ca != "" && ca == canonID(b.ID) {
		return true
	}
	la, lb := canonID(a.Label), canonID(b.Label)
	if la != "" && la == lb {
		return true
	}
	// id одной схемы совпадает с label другой (Sequence: participant "API Gateway" as gw).
	return (la != "" && la == canonID(b.ID)) || (lb != "" && lb == canonID(a.ID))
}

func elemName(e archElem) string {
	if e.Label != "" && canonID(e.Label) != canonID(e.ID) {
		return e.ID + " «" + e.Label + "»"
	}
	return e.ID
}

// coverElems — сколько элементов src нашлось в dst; misses — ненайденные (отсортированы).
func coverElems(src, dst []archElem) (num, den int, misses []string) {
	seen := map[string]bool{}
	for _, s := range src {
		key := canonID(s.ID)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		den++
		found := false
		for _, d := range dst {
			if elemMatch(s, d) {
				found = true
				break
			}
		}
		if found {
			num++
		} else {
			misses = append(misses, elemName(s))
		}
	}
	sort.Strings(misses)
	return num, den, misses
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
