// Package graphstat — связность графа архитектуры: доля наибольшей компоненты
// связности и доля узлов без связей. Узлы одного элемента разных схем
// склеиваются по каноническому id/label. Вынесено из internal/api
// (ADR-068, B1 MR-21).
package graphstat

import (
	"sort"

	"arcspace/backend/internal/c4puml"
)

// UnionFind — система непересекающихся множеств с детерминированным корнем.
type UnionFind map[string]string

// Find — корень множества (с сжатием путей).
func (u UnionFind) Find(x string) string {
	for u[x] != x {
		u[x] = u[u[x]]
		x = u[x]
	}
	return x
}

// Add — добавить элемент, если его ещё нет.
func (u UnionFind) Add(x string) {
	if _, ok := u[x]; !ok {
		u[x] = x
	}
}

// Union — объединить множества a и b; корень — лексикографически меньший.
func (u UnionFind) Union(a, b string) {
	ra, rb := u.Find(a), u.Find(b)
	if ra == rb {
		return
	}
	if ra < rb { // детерминированный корень
		u[rb] = ra
	} else {
		u[ra] = rb
	}
}

// Keys — отсортированные ключи множества.
func (u UnionFind) Keys() []string {
	out := make([]string, 0, len(u))
	for k := range u {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Node — узел графа: id и название (для сообщений о сиротах).
type Node struct {
	ID    string
	Label string
}

// Stats — доля наибольшей компоненты связности, доля узлов без связей,
// число узлов и отсортированный список сирот.
func Stats(nodes []Node, edges [][2]string) (lcc, orphanFree float64, n int, orphans []string) {
	ident := UnionFind{}
	labelOwner := map[string]string{}
	name := map[string]string{}
	for _, e := range nodes {
		k := c4puml.CanonID(e.ID)
		if k == "" {
			continue
		}
		ident.Add(k)
		if _, ok := name[k]; !ok {
			name[k] = nodeName(e)
		}
		if l := c4puml.CanonID(e.Label); l != "" {
			if o, ok := labelOwner[l]; ok {
				ident.Union(o, k)
			} else {
				labelOwner[l] = k
			}
			// label одного элемента = id другого (Sequence ↔ C4)
			if _, ok := ident[l]; ok {
				ident.Union(l, k)
			}
		}
	}
	for _, k := range ident.Keys() {
		if o, ok := labelOwner[k]; ok {
			ident.Union(o, k)
		}
	}
	conn := UnionFind{}
	deg := map[string]int{}
	for _, k := range ident.Keys() {
		conn.Add(ident.Find(k))
	}
	for _, e := range edges {
		a, b := c4puml.CanonID(e[0]), c4puml.CanonID(e[1])
		if _, ok := ident[a]; !ok {
			continue
		}
		if _, ok := ident[b]; !ok {
			continue
		}
		ra, rb := ident.Find(a), ident.Find(b)
		if ra == rb {
			continue
		}
		deg[ra]++
		deg[rb]++
		conn.Union(ra, rb)
	}
	size := map[string]int{}
	for _, r := range conn.Keys() {
		n++
		size[conn.Find(r)]++
		if deg[r] == 0 {
			orphans = append(orphans, name[r])
		}
	}
	if n == 0 {
		return 0, 0, 0, nil
	}
	if n == 1 {
		return 1, 1, 1, nil
	}
	maxSize := 0
	for _, s := range size {
		if s > maxSize {
			maxSize = s
		}
	}
	sort.Strings(orphans)
	return float64(maxSize) / float64(n), 1 - float64(len(orphans))/float64(n), n, orphans
}

// nodeName — имя узла для сообщений: «id «label»», иначе id.
func nodeName(e Node) string {
	if e.Label != "" && c4puml.CanonID(e.Label) != c4puml.CanonID(e.ID) {
		return e.ID + " «" + e.Label + "»"
	}
	return e.ID
}
