package archmodel

import (
	"log/slog"
	"regexp"
	"strings"

	"arcspace/backend/internal/c4puml"
)

var compNameKeyRe = regexp.MustCompile(`[^\p{L}\p{N}]+`)

func CompNameKey(s string) string { return compNameKeyRe.ReplaceAllString(strings.ToLower(s), "") }

// DropContainerClones убирает «компоненты», которые на деле — другие
// контейнеры или внешние системы модели (совпадение id или названия): C3
// декомпозирует один контейнер, а не перерисовывает C2. Связи с таким
// компонентом переводятся на настоящий контейнер.
func DropContainerClones(m *Model, target Container, comps []Component, rels []Rel) ([]Component, []Rel) {
	byID, byName := map[string]string{}, map[string]string{}
	add := func(id, name string) {
		if id == target.ID {
			return
		}
		byID[id] = id
		if k := CompNameKey(name); k != "" {
			byName[k] = id
		}
	}
	for _, c := range m.Containers {
		add(c.ID, c.Name)
	}
	for _, e := range m.Externals {
		add(e.ID, e.Name)
	}
	remap := map[string]string{}
	var kept []Component
	for _, c := range comps {
		id := c4puml.CanonID(c.ID)
		if real, ok := byID[id]; ok {
			remap[id] = real
			continue
		}
		if real, ok := byName[CompNameKey(c.Name)]; ok {
			remap[id] = real
			continue
		}
		kept = append(kept, c)
	}
	if len(remap) == 0 {
		return comps, rels
	}
	slog.Warn("arch components: dropped C2 elements returned as components", "container", target.ID, "dropped", len(remap))
	out := make([]Rel, 0, len(rels))
	for _, r := range rels {
		if to, ok := remap[c4puml.CanonID(r.From)]; ok {
			r.From = to
		}
		if to, ok := remap[c4puml.CanonID(r.To)]; ok {
			r.To = to
		}
		out = append(out, r)
	}
	return kept, out
}

var relFullRe = regexp.MustCompile(`(?m)^\s*(?:Bi)?Rel\w*\(\s*([A-Za-z0-9_]+)\s*,\s*([A-Za-z0-9_]+)\s*(?:,\s*"([^"]*)")?(?:\s*,\s*"([^"]*)")?`)

// AbsorbDiagramEdits втягивает в модель элементы и связи, которые архитектор
// добавил вручную в PlantUML схем, нарисованных из модели (tab → код). Код,
// совпадающий с отрисовкой, пропускается. Удаления не втягиваются: отсутствие
// элемента на одной схеме — не повод убрать его из всей архитектуры.
// Возвращает true, если модель изменилась.
func AbsorbDiagramEdits(m *Model, diagrams map[string]string) bool {
	before := m.Clone()
	known := map[string]bool{m.System.ID: true}
	for _, a := range m.Actors {
		known[a.ID] = true
	}
	for _, e := range m.Externals {
		known[e.ID] = true
	}
	for _, c := range m.Containers {
		known[c.ID] = true
	}
	for _, c := range m.Components {
		known[c.ID] = true
	}
	for _, tab := range []string{"c1", "c2", "c3", "deploy"} {
		code := diagrams[tab]
		if strings.TrimSpace(code) == "" {
			continue
		}
		if d := RenderTab(m, tab); d != nil && code == d.PumlCode {
			continue
		}
		d := c4puml.ParseC4(code)
		boundary := ""
		for _, e := range d.Elems {
			if e.ContainerBoundary {
				boundary = c4puml.CanonID(e.ID)
			}
		}
		for _, e := range d.Elems {
			id := c4puml.CanonID(e.ID)
			if id == "" || known[id] {
				continue
			}
			switch e.Kind {
			case c4puml.KindActor:
				m.Actors = append(m.Actors, Node{ID: id, Name: e.Label})
			case c4puml.KindExternal:
				m.Externals = append(m.Externals, Node{ID: id, Name: e.Label})
			case c4puml.KindContainer:
				c := Container{ID: id, Name: e.Label, Tech: e.Tech}
				switch {
				case e.DB:
					c.Kind = KindDB
				case e.Queue:
					c.Kind = InferContainerKind(c)
					if c.Kind != KindCache {
						c.Kind = KindQueue
					}
				}
				m.Containers = append(m.Containers, c)
			case c4puml.KindComponent:
				parent := c4puml.CanonID(e.Parent)
				if parent == "" {
					parent = boundary
				}
				m.Components = append(m.Components, Component{ID: id, ContainerID: parent, Name: e.Label, Tech: e.Tech})
			default:
				continue
			}
			known[id] = true
		}
		for _, r := range relFullRe.FindAllStringSubmatch(code, -1) {
			rel := Rel{From: c4puml.CanonID(r[1]), To: c4puml.CanonID(r[2]), Label: r[3], Protocol: r[4]}
			if tab == "c3" {
				m.ComponentRelations = append(m.ComponentRelations, rel)
			} else if tab != "c1" {
				m.Relations = append(m.Relations, rel)
			}
		}
	}
	// ERD без таблиц в модели (LLM-путь) втягивается целиком.
	erRendered := ""
	if d := RenderTab(m, "er"); d != nil {
		erRendered = d.PumlCode
	}
	if code := diagrams["er"]; strings.TrimSpace(code) != "" && code != erRendered {
		have := map[string]bool{}
		for _, t := range m.Tables {
			have[t.ID] = true
		}
		for _, t := range c4puml.ParseER(code).Tables {
			id := c4puml.CanonID(t.ID)
			if id == "" || have[id] {
				continue
			}
			nt := Table{ID: id, Name: t.Label}
			for _, f := range t.Fields {
				nt.Fields = append(nt.Fields, Field{Name: f, Type: "TEXT"})
			}
			m.Tables = append(m.Tables, nt)
			have[id] = true
		}
	}
	// Sequence: ручные правки сценариев возвращаются в модель.
	if code := diagrams["sequence"]; strings.TrimSpace(code) != "" {
		if d := RenderTab(m, "sequence"); d == nil || code != d.PumlCode {
			if sc := parseSequenceScenarios(m, code); len(sc) > 0 {
				m.Scenarios = sc
			}
		}
	}
	m.Normalize()
	return !m.Equal(before)
}
