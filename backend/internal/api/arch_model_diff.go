package api

// Изменения модели архитектуры по элементам: что добавлено, убрано и
// изменено между двумя моделями, и слияние выбранных изменений. На этом
// построены предложенные ревизии (arch_proposal.go): архитектор принимает
// изменения поштучно.

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ModelChange — изменение одного элемента модели.
type ModelChange struct {
	ID     string `json:"id"`   // "<вид>:<ключ>"
	Kind   string `json:"kind"` // actor|external|container|table|relation|operation|component|scenario|c3
	Op     string `json:"op"`   // added|removed|changed
	Label  string `json:"label"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	// Baseline — элемент зафиксирован в базе (по умолчанию изменение не принимается).
	Baseline bool `json:"baseline,omitempty"`
}

// modelElems — элементы одного вида: ключ → (подпись, отпечаток содержимого).
type modelElems map[string][2]string

func fingerprint(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// elemsOf — элементы модели по видам.
func elemsOf(m *ArchModel) map[string]modelElems {
	out := map[string]modelElems{}
	add := func(kind, key, label string, v any) {
		if out[kind] == nil {
			out[kind] = modelElems{}
		}
		out[kind][key] = [2]string{label, fingerprint(v)}
	}
	for _, a := range m.Actors {
		add("actor", a.ID, a.Name, a)
	}
	for _, e := range m.Externals {
		add("external", e.ID, e.Name, e)
	}
	for _, c := range m.Containers {
		add("container", c.ID, c.Name+" ["+c.Tech+"]", c)
	}
	for _, t := range m.Tables {
		add("table", t.ID, t.Name, t)
	}
	for _, r := range m.Relations {
		add("relation", r.From+"->"+r.To, r.From+" → "+r.To+" ("+r.Protocol+")", r)
	}
	for _, op := range m.Operations {
		add("operation", op.Method+" "+op.Path, op.Method+" "+op.Path, op)
	}
	for _, c := range m.Components {
		add("component", c.ID, c.Name+" ("+c.ContainerID+")", c)
	}
	for _, sc := range m.Scenarios {
		add("scenario", sc.ID, sc.Name, sc)
	}
	if m.C3Container != "" {
		add("c3", "target", "C3: "+m.C3Container, m.C3Container)
	}
	return out
}

var kindOrder = []string{"container", "table", "relation", "operation", "actor", "external", "component", "scenario", "c3"}

// diffModels — изменения от old к next; baseline — id элементов базы.
func diffModels(old, next *ArchModel, baseline map[string]bool) []ModelChange {
	a, b := elemsOf(old), elemsOf(next)
	var out []ModelChange
	for _, kind := range kindOrder {
		keys := map[string]bool{}
		for k := range a[kind] {
			keys[k] = true
		}
		for k := range b[kind] {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			before, inA := a[kind][k]
			after, inB := b[kind][k]
			ch := ModelChange{ID: kind + ":" + k, Kind: kind, Baseline: baseline[k]}
			switch {
			case !inA:
				ch.Op, ch.Label, ch.After = "added", after[0], after[0]
			case !inB:
				ch.Op, ch.Label, ch.Before = "removed", before[0], before[0]
			case before[1] != after[1]:
				ch.Op, ch.Label, ch.Before, ch.After = "changed", after[0], before[0], after[0]
			default:
				continue
			}
			out = append(out, ch)
		}
	}
	return out
}

// mergeModels — old с принятыми изменениями из next. Остальное — как в old.
func mergeModels(old, next *ArchModel, accepted map[string]bool) *ArchModel {
	out := old.clone()
	nextElems := elemsOf(next)
	take := func(kind, key string) (bool, bool) { // (принято, есть в next)
		if !accepted[kind+":"+key] {
			return false, false
		}
		_, inNext := nextElems[kind][key]
		return true, inNext
	}
	// Узлы: actor, external.
	mergeNodes := func(kind string, cur, nxt []ArchNode) []ArchNode {
		res := map[string]ArchNode{}
		for _, n := range cur {
			res[n.ID] = n
		}
		for _, n := range nxt {
			if ok, _ := take(kind, n.ID); ok {
				res[n.ID] = n
			}
		}
		for id := range res {
			if ok, inNext := take(kind, id); ok && !inNext {
				delete(res, id)
			}
		}
		var list []ArchNode
		for _, n := range res {
			list = append(list, n)
		}
		return list
	}
	out.Actors = mergeNodes("actor", out.Actors, next.Actors)
	out.Externals = mergeNodes("external", out.Externals, next.Externals)

	conts := map[string]ArchContainer{}
	for _, c := range out.Containers {
		conts[c.ID] = c
	}
	for _, c := range next.Containers {
		if ok, _ := take("container", c.ID); ok {
			conts[c.ID] = c
		}
	}
	tables := map[string]ArchTable{}
	for _, t := range out.Tables {
		tables[t.ID] = t
	}
	for _, t := range next.Tables {
		if ok, _ := take("table", t.ID); ok {
			tables[t.ID] = t
		}
	}
	rels := map[string]ArchRel{}
	for _, r := range out.Relations {
		rels[r.From+"->"+r.To] = r
	}
	for _, r := range next.Relations {
		if ok, _ := take("relation", r.From+"->"+r.To); ok {
			rels[r.From+"->"+r.To] = r
		}
	}
	ops := map[string]ArchOperation{}
	for _, op := range out.Operations {
		ops[op.Method+" "+op.Path] = op
	}
	for _, op := range next.Operations {
		if ok, _ := take("operation", op.Method+" "+op.Path); ok {
			ops[op.Method+" "+op.Path] = op
		}
	}
	comps := map[string]ArchComponent{}
	for _, c := range out.Components {
		comps[c.ID] = c
	}
	for _, c := range next.Components {
		if ok, _ := take("component", c.ID); ok {
			comps[c.ID] = c
		}
	}
	scens := map[string]ArchScenario{}
	for _, sc := range out.Scenarios {
		scens[sc.ID] = sc
	}
	for _, sc := range next.Scenarios {
		if ok, _ := take("scenario", sc.ID); ok {
			scens[sc.ID] = sc
		}
	}
	// Удаления.
	for id := range accepted {
		kind, key, _ := strings.Cut(id, ":")
		if _, inNext := nextElems[kind][key]; inNext {
			continue
		}
		switch kind {
		case "container":
			delete(conts, key)
		case "table":
			delete(tables, key)
		case "relation":
			delete(rels, key)
		case "operation":
			delete(ops, key)
		case "component":
			delete(comps, key)
		case "scenario":
			delete(scens, key)
		}
	}
	out.Containers, out.Tables, out.Relations, out.Operations, out.Components, out.Scenarios = nil, nil, nil, nil, nil, nil
	for _, c := range conts {
		out.Containers = append(out.Containers, c)
	}
	for _, t := range tables {
		out.Tables = append(out.Tables, t)
	}
	for _, r := range rels {
		out.Relations = append(out.Relations, r)
	}
	for _, op := range ops {
		out.Operations = append(out.Operations, op)
	}
	for _, c := range comps {
		out.Components = append(out.Components, c)
	}
	for _, sc := range scens {
		out.Scenarios = append(out.Scenarios, sc)
	}
	// Связи компонентов — из той модели, чьи компоненты остались.
	if anyAccepted(accepted, "component") {
		out.ComponentRelations = next.ComponentRelations
	}
	if accepted["c3:target"] {
		out.C3Container = next.C3Container
	}
	if anyAccepted(accepted, "container") || anyAccepted(accepted, "actor") {
		out.System = next.System
	}
	out.Normalize() // висячие связи, шаги и компоненты удалённых элементов отпадают
	return out
}

func anyAccepted(accepted map[string]bool, kind string) bool {
	for id, ok := range accepted {
		if ok && strings.HasPrefix(id, kind+":") {
			return true
		}
	}
	return false
}

// summarizeChanges — «+2 контейнера, −1 таблица, ~3 связи».
func summarizeChanges(chs []ModelChange) string {
	count := map[string]int{}
	for _, c := range chs {
		count[c.Op]++
	}
	return fmt.Sprintf("добавлено %d, убрано %d, изменено %d", count["added"], count["removed"], count["changed"])
}
