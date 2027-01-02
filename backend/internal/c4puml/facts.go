package c4puml

import "sort"

// Facts — разобранные артефакты проекта: C4-схемы, Sequence, ERD, OpenAPI.
// Вынесено из internal/api (ADR-068, B1 MR-17).
type Facts struct {
	C1, C2, C3, Deploy Diagram
	Seq                SeqDiagram
	ER                 ERDiagram
	API                APISpec
}

// PresentCount — сколько из 7 артефактов есть.
func (f Facts) PresentCount() int {
	n := 0
	for _, p := range []bool{f.C1.Present, f.C2.Present, f.C3.Present, f.Deploy.Present, f.Seq.Present, f.ER.Present, f.API.Present} {
		if p {
			n++
		}
	}
	return n
}

// ElemsOfKind — элементы указанных видов.
func ElemsOfKind(es []Elem, kinds ...string) []Elem {
	var out []Elem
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

// ElemMatch — один и тот же элемент: совпал канонический id или канонический label.
func ElemMatch(a, b Elem) bool {
	if ca := CanonID(a.ID); ca != "" && ca == CanonID(b.ID) {
		return true
	}
	la, lb := CanonID(a.Label), CanonID(b.Label)
	if la != "" && la == lb {
		return true
	}
	// id одной схемы совпадает с label другой (Sequence: participant "API Gateway" as gw).
	return (la != "" && la == CanonID(b.ID)) || (lb != "" && lb == CanonID(a.ID))
}

// ElemName — имя элемента для сообщений: «id «label»».
func ElemName(e Elem) string {
	if e.Label != "" && CanonID(e.Label) != CanonID(e.ID) {
		return e.ID + " «" + e.Label + "»"
	}
	return e.ID
}

// CoverElems — сколько элементов src нашлось в dst; misses — ненайденные (отсортированы).
func CoverElems(src, dst []Elem) (num, den int, misses []string) {
	seen := map[string]bool{}
	for _, s := range src {
		key := CanonID(s.ID)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		den++
		found := false
		for _, d := range dst {
			if ElemMatch(s, d) {
				found = true
				break
			}
		}
		if found {
			num++
		} else {
			misses = append(misses, ElemName(s))
		}
	}
	sort.Strings(misses)
	return num, den, misses
}

// SortedKeys — отсортированные ключи множества.
func SortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
