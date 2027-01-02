package c4puml

import (
	"sort"
	"strings"
)

// Реестр архитектуры для промптов (ADR-040): каждая следующая схема получает
// идентификаторы уже готовых элементов, а не summary предыдущей. Выбор
// контейнера для C3 и истории для Sequence делает код, детерминированно,
// а не модель. Вынесено из internal/api (ADR-068, B1 MR-19).

// DiagramOrder — порядок генерации: каждая схема опирается на предыдущие.
var DiagramOrder = []string{"c1", "c2", "c3", "deploy", "er", "api", "sequence"}

// OrderDiagramTypes — типы в порядке DiagramOrder (неизвестные — в конце, как были).
func OrderDiagramTypes(types []string) []string {
	rank := map[string]int{}
	for i, t := range DiagramOrder {
		rank[t] = i
	}
	out := append([]string{}, types...)
	sort.SliceStable(out, func(i, j int) bool {
		ri, iok := rank[out[i]]
		rj, jok := rank[out[j]]
		if !iok || !jok {
			return iok && !jok
		}
		return ri < rj
	})
	return out
}

// RegistryLine — строка реестра: «- id «label» [tech]».
func RegistryLine(e Elem) string {
	s := "- " + e.ID
	if e.Label != "" {
		s += " «" + e.Label + "»"
	}
	if e.Tech != "" {
		s += " [" + e.Tech + "]"
	}
	return s
}

// RegistrySection — раздел реестра с уникальными элементами; пусто — нет элементов.
func RegistrySection(title string, es []Elem) string {
	es = UniqElems(es)
	if len(es) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n" + title + ":\n")
	for _, e := range es {
		b.WriteString(RegistryLine(e) + "\n")
	}
	return b.String()
}

// UniqElems — уникальные элементы по каноническому id (первый встреченный).
func UniqElems(es []Elem) []Elem {
	seen := map[string]bool{}
	var out []Elem
	for _, e := range es {
		k := CanonID(e.ID)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, e)
	}
	return out
}

// C3TargetContainer — контейнер C2 для C3: сервис (не БД и не очередь) с
// наибольшим числом связей; при равенстве — первый по id.
func C3TargetContainer(c2 Diagram) (Elem, bool) {
	deg := map[string]int{}
	for _, r := range c2.Rels {
		deg[CanonID(r[0])]++
		deg[CanonID(r[1])]++
	}
	var best Elem
	found := false
	for _, e := range ElemsOfKind(c2.Elems, KindContainer) {
		if e.DB || e.Queue {
			continue
		}
		k := CanonID(e.ID)
		if !found || deg[k] > deg[CanonID(best.ID)] || (deg[k] == deg[CanonID(best.ID)] && k < CanonID(best.ID)) {
			best, found = e, true
		}
	}
	return best, found
}

// Neighbours — элементы схемы, связанные Rel с id (без boundary).
func Neighbours(d Diagram, id string) []Elem {
	k := CanonID(id)
	ids := map[string]bool{}
	for _, r := range d.Rels {
		a, b := CanonID(r[0]), CanonID(r[1])
		if a == k {
			ids[b] = true
		}
		if b == k {
			ids[a] = true
		}
	}
	var out []Elem
	for _, e := range d.Elems {
		if ids[CanonID(e.ID)] && e.Kind != KindBoundary {
			out = append(out, e)
		}
	}
	return out
}
