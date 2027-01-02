package textsim

import (
	"sort"

	"arcspace/backend/internal/c4puml"
)

// Жадное детерминированное сопоставление элементов двух множеств: по точному
// ключу, по каноническому названию, иначе по сходству основ слов; бонус за
// совпавшего родителя. Вынесено из internal/api (ADR-068, B1 MR-20).

// Item — сопоставляемый элемент: ключ (точное совпадение), название
// (нечёткое), родитель (бонус за совпавших родителей).
type Item struct {
	Key    string
	Label  string
	Parent string
	ID     string
}

const (
	// ParentBonus — бонус к сходству за совпавшего родителя.
	ParentBonus = 0.1
	// SimExactKey — сходство при совпадении ключа.
	SimExactKey = 2.0
	// SimExactLabel — сходство при совпадении канонического названия.
	SimExactLabel = 1.5
)

// MatchItems — детерминированное жадное сопоставление a↔b. parentMap —
// сопоставление родителей (id в A → id в B). exactOnly — только по ключу.
// Возвращает индекс в b для каждого a (−1 — нет пары).
func MatchItems(a, b []Item, threshold float64, exactOnly bool, parentMap map[string]string) []int {
	type cand struct {
		i, j int
		sim  float64
	}
	var cs []cand
	if exactOnly {
		byKey := map[string][]int{}
		for j := range b {
			byKey[b[j].Key] = append(byKey[b[j].Key], j)
		}
		for i := range a {
			if a[i].Key == "" {
				continue
			}
			for _, j := range byKey[a[i].Key] {
				cs = append(cs, cand{i, j, SimExactKey})
			}
		}
	} else {
		stemsB := make([]map[string]bool, len(b))
		labelB := make([]string, len(b))
		for j := range b {
			stemsB[j] = Stems(b[j].Label)
			labelB[j] = c4puml.CanonID(b[j].Label)
		}
		for i := range a {
			stemsA := Stems(a[i].Label)
			la := c4puml.CanonID(a[i].Label)
			pa, hasParent := "", false
			if a[i].Parent != "" && parentMap != nil {
				pa, hasParent = parentMap[a[i].Parent]
			}
			for j := range b {
				var sim float64
				switch {
				case a[i].Key != "" && a[i].Key == b[j].Key:
					sim = SimExactKey
				case la != "" && la == labelB[j]:
					sim = SimExactLabel
				default:
					sim = Similarity(stemsA, stemsB[j])
				}
				if hasParent && pa == b[j].Parent {
					sim += ParentBonus
				}
				if sim >= threshold {
					cs = append(cs, cand{i, j, sim})
				}
			}
		}
	}
	sort.SliceStable(cs, func(x, y int) bool {
		if cs[x].sim != cs[y].sim {
			return cs[x].sim > cs[y].sim
		}
		if cs[x].i != cs[y].i {
			return cs[x].i < cs[y].i
		}
		return cs[x].j < cs[y].j
	})
	res := make([]int, len(a))
	for i := range res {
		res[i] = -1
	}
	usedB := make([]bool, len(b))
	for _, c := range cs {
		if res[c.i] < 0 && !usedB[c.j] {
			res[c.i] = c.j
			usedB[c.j] = true
		}
	}
	return res
}

// ItemName — имя элемента для сообщений: label, иначе key.
func ItemName(it Item) string {
	if it.Label != "" {
		return it.Label
	}
	return it.Key
}
