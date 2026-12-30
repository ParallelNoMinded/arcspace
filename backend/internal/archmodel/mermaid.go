package archmodel

import (
	"fmt"
	"strings"
)

// Mermaid-рендер и alt-text для всех вкладок схем (F2).
//
// Mermaid — второй формат вывода того же графа, что и PlantUML: удобно
// вставлять в Markdown, тикеты и документацию без рендера PlantUML.
// Alt-text — словесное описание схемы для доступности (screen readers,
// подписи к картинкам).

// RenderTabMermaid — Mermaid-код вкладки из модели; пусто — вкладка не из модели.
func RenderTabMermaid(m *Model, tab string) string {
	if m == nil {
		return ""
	}
	switch tab {
	case "c1":
		return m.renderC1Mermaid()
	case "c2":
		return m.renderC2Mermaid()
	case "c3":
		return m.renderC3Mermaid()
	case "deploy":
		return m.renderDeployMermaid()
	case "er":
		if len(m.Tables) == 0 {
			return ""
		}
		return m.renderERMermaid()
	case "sequence":
		if len(m.Scenarios) == 0 {
			return ""
		}
		return m.renderSequenceMermaid()
	case "dataflow":
		return m.RenderDataflowMermaid()
	default:
		return ""
	}
}

// TabAltText — словесное описание схемы вкладки для доступности.
func TabAltText(m *Model, tab string) string {
	if m == nil {
		return ""
	}
	switch tab {
	case "c1":
		return m.c1AltText()
	case "c2":
		return m.c2AltText()
	case "c3":
		return m.c3AltText()
	case "deploy":
		return m.deployAltText()
	case "er":
		return m.erAltText()
	case "sequence":
		return m.sequenceAltText()
	case "dataflow":
		return m.DataflowAltText()
	default:
		return ""
	}
}

// ─── C1: контекст системы ────────────────────────────────────────────────────

func (m *Model) renderC1Mermaid() string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for _, a := range m.Actors {
		b.WriteString(fmt.Sprintf("  %s[%s]\n", mermaidID(a.ID), mermaidText(a.Name)))
	}
	b.WriteString(fmt.Sprintf("  %s[%s]\n", mermaidID(m.System.ID), mermaidText(m.System.Name)))
	for _, e := range m.Externals {
		b.WriteString(fmt.Sprintf("  %s[%s]\n", mermaidID(e.ID), mermaidText(e.Name)))
	}
	// Связи контейнеров поднимаются до уровня системы (как в PlantUML).
	contIDs := map[string]bool{}
	for _, c := range m.Containers {
		contIDs[c.ID] = true
	}
	lift := func(id string) string {
		if contIDs[id] {
			return m.System.ID
		}
		return id
	}
	c1IDs := map[string]bool{m.System.ID: true}
	for _, a := range m.Actors {
		c1IDs[a.ID] = true
	}
	for _, e := range m.Externals {
		c1IDs[e.ID] = true
	}
	seen := map[string]bool{}
	for _, r := range m.Relations {
		from, to := lift(r.From), lift(r.To)
		if from == to || !c1IDs[from] || !c1IDs[to] || seen[from+"->"+to] {
			continue
		}
		seen[from+"->"+to] = true
		writeMermaidEdge(&b, mermaidID(from), mermaidID(to), r.Label, r.Protocol)
	}
	return b.String()
}

func (m *Model) c1AltText() string {
	var b strings.Builder
	b.WriteString("Схема контекста системы (C1) — " + CleanText(m.System.Name) + ". ")
	b.WriteString(fmt.Sprintf("Акторов: %d", len(m.Actors)))
	if len(m.Actors) > 0 {
		names := make([]string, 0, len(m.Actors))
		for _, a := range m.Actors {
			names = append(names, CleanText(a.Name))
		}
		b.WriteString(" (" + strings.Join(names, ", ") + ")")
	}
	b.WriteString(fmt.Sprintf(", внешних систем: %d", len(m.Externals)))
	if len(m.Externals) > 0 {
		names := make([]string, 0, len(m.Externals))
		for _, e := range m.Externals {
			names = append(names, CleanText(e.Name))
		}
		b.WriteString(" (" + strings.Join(names, ", ") + ")")
	}
	b.WriteString(".")
	return b.String()
}

// ─── C2: контейнеры ──────────────────────────────────────────────────────────

func (m *Model) renderC2Mermaid() string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for _, a := range m.Actors {
		b.WriteString(fmt.Sprintf("  %s[%s]\n", mermaidID(a.ID), mermaidText(a.Name)))
	}
	for _, e := range m.Externals {
		b.WriteString(fmt.Sprintf("  %s[%s]\n", mermaidID(e.ID), mermaidText(e.Name)))
	}
	b.WriteString(fmt.Sprintf("  subgraph %s[%s]\n", mermaidID(m.System.ID), mermaidText(m.System.Name)))
	for _, c := range m.Containers {
		label := c.Name
		if c.Tech != "" {
			label += " — " + c.Tech
		}
		b.WriteString(fmt.Sprintf("    %s[%s]\n", mermaidID(c.ID), mermaidText(label)))
	}
	b.WriteString("  end\n")
	for _, r := range m.Relations {
		writeMermaidEdge(&b, mermaidID(r.From), mermaidID(r.To), r.Label, r.Protocol)
	}
	return b.String()
}

func (m *Model) c2AltText() string {
	var b strings.Builder
	b.WriteString("Схема контейнеров (C2) — " + CleanText(m.System.Name) + ". ")
	b.WriteString(fmt.Sprintf("Контейнеров: %d", len(m.Containers)))
	if len(m.Containers) > 0 {
		names := make([]string, 0, len(m.Containers))
		for _, c := range m.Containers {
			n := CleanText(c.Name)
			if c.Tech != "" {
				n += " (" + CleanText(c.Tech) + ")"
			}
			names = append(names, n)
		}
		b.WriteString(": " + strings.Join(names, ", "))
	}
	b.WriteString(fmt.Sprintf(". Связей: %d.", len(m.Relations)))
	return b.String()
}

// ─── C3: компоненты контейнера ───────────────────────────────────────────────

func (m *Model) renderC3Mermaid() string {
	target, ok := m.C3Target()
	if !ok {
		return ""
	}
	comps := m.ComponentsOf(target.ID)
	compIDs := map[string]bool{}
	for _, c := range comps {
		compIDs[c.ID] = true
	}
	var neighbours []string
	isNeighbour := map[string]bool{}
	for _, r := range m.Relations {
		other := ""
		switch target.ID {
		case r.From:
			other = r.To
		case r.To:
			other = r.From
		}
		if other != "" && !isNeighbour[other] {
			isNeighbour[other] = true
			neighbours = append(neighbours, other)
		}
	}
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	for _, n := range neighbours {
		b.WriteString(fmt.Sprintf("  %s[%s]\n", mermaidID(n), mermaidText(m.nodeName(n))))
	}
	b.WriteString(fmt.Sprintf("  subgraph %s[%s]\n", mermaidID(target.ID), mermaidText(target.Name)))
	for _, c := range comps {
		label := c.Name
		if c.Tech != "" {
			label += " — " + c.Tech
		}
		b.WriteString(fmt.Sprintf("    %s[%s]\n", mermaidID(c.ID), mermaidText(label)))
	}
	b.WriteString("  end\n")
	linked := map[string]bool{}
	for _, r := range m.ComponentRelations {
		inside := compIDs[r.From] || compIDs[r.To]
		if !inside || !(compIDs[r.From] || isNeighbour[r.From]) || !(compIDs[r.To] || isNeighbour[r.To]) {
			continue
		}
		linked[r.From], linked[r.To] = true, true
		writeMermaidEdge(&b, mermaidID(r.From), mermaidID(r.To), r.Label, r.Protocol)
	}
	if len(comps) > 0 {
		for _, r := range m.Relations {
			switch {
			case r.From == target.ID && !linked[r.To]:
				linked[r.To] = true
				writeMermaidEdge(&b, mermaidID(comps[0].ID), mermaidID(r.To), r.Label, r.Protocol)
			case r.To == target.ID && !linked[r.From]:
				linked[r.From] = true
				writeMermaidEdge(&b, mermaidID(r.From), mermaidID(comps[0].ID), r.Label, r.Protocol)
			}
		}
	}
	return b.String()
}

func (m *Model) c3AltText() string {
	target, ok := m.C3Target()
	if !ok {
		return "Схема компонентов (C3): контейнер не выбран."
	}
	comps := m.ComponentsOf(target.ID)
	var b strings.Builder
	b.WriteString("Схема компонентов (C3) контейнера " + CleanText(target.Name) + ". ")
	b.WriteString(fmt.Sprintf("Компонентов: %d", len(comps)))
	if len(comps) > 0 {
		names := make([]string, 0, len(comps))
		for _, c := range comps {
			names = append(names, CleanText(c.Name))
		}
		b.WriteString(": " + strings.Join(names, ", "))
	}
	b.WriteString(".")
	return b.String()
}

// ─── Deploy ──────────────────────────────────────────────────────────────────

func (m *Model) renderDeployMermaid() string {
	p := deployPlatform(m)
	plat := platformName(p)
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	b.WriteString(fmt.Sprintf("  subgraph dn_cloud[%s]\n", mermaidText(plat)))
	for _, c := range m.Containers {
		b.WriteString(fmt.Sprintf("    %s[%s]\n", mermaidID(c.ID), mermaidText(c.Name)))
	}
	b.WriteString("  end\n")
	for _, r := range m.Relations {
		writeMermaidEdge(&b, mermaidID(r.From), mermaidID(r.To), r.Label, r.Protocol)
	}
	return b.String()
}

func (m *Model) deployAltText() string {
	p := deployPlatform(m)
	var b strings.Builder
	b.WriteString("Схема развёртывания (Deploy) — " + CleanText(m.System.Name) + ". ")
	b.WriteString("Площадка: " + CleanText(platformName(p)) + ". ")
	b.WriteString(fmt.Sprintf("Контейнеров: %d", len(m.Containers)))
	if len(m.Containers) > 0 {
		names := make([]string, 0, len(m.Containers))
		for _, c := range m.Containers {
			names = append(names, CleanText(c.Name))
		}
		b.WriteString(": " + strings.Join(names, ", "))
	}
	b.WriteString(".")
	return b.String()
}

// ─── ER ──────────────────────────────────────────────────────────────────────

func (m *Model) renderERMermaid() string {
	var b strings.Builder
	b.WriteString("erDiagram\n")
	for _, t := range m.Tables {
		b.WriteString(fmt.Sprintf("  %s {\n", mermaidID(t.ID)))
		for _, f := range t.Fields {
			typ := f.Type
			if len(f.Enum) > 0 {
				typ = "enum"
			}
			key := ""
			if f.PK {
				key = " PK"
			} else if f.FK != "" {
				key = " FK"
			}
			b.WriteString(fmt.Sprintf("    %s %s%s\n", mermaidID(f.Name), mermaidText(typ), key))
		}
		b.WriteString("  }\n")
	}
	seen := map[string]bool{}
	for _, t := range m.Tables {
		for _, f := range t.Fields {
			if f.FK == "" {
				continue
			}
			k := f.FK + "->" + t.ID
			if seen[k] {
				continue
			}
			seen[k] = true
			b.WriteString(fmt.Sprintf("  %s ||--o{ %s : \"%s\"\n", mermaidID(f.FK), mermaidID(t.ID), mermaidText(f.Name)))
		}
	}
	return b.String()
}

func (m *Model) erAltText() string {
	var b strings.Builder
	b.WriteString("Схема данных (ER) — " + CleanText(m.System.Name) + ". ")
	b.WriteString(fmt.Sprintf("Таблиц: %d", len(m.Tables)))
	if len(m.Tables) > 0 {
		names := make([]string, 0, len(m.Tables))
		for _, t := range m.Tables {
			names = append(names, CleanText(t.Name))
		}
		b.WriteString(": " + strings.Join(names, ", "))
	}
	rels := 0
	seen := map[string]bool{}
	for _, t := range m.Tables {
		for _, f := range t.Fields {
			if f.FK == "" {
				continue
			}
			k := f.FK + "->" + t.ID
			if !seen[k] {
				seen[k] = true
				rels++
			}
		}
	}
	b.WriteString(fmt.Sprintf(". Связей по внешним ключам: %d.", rels))
	return b.String()
}

// ─── Sequence ────────────────────────────────────────────────────────────────

func (m *Model) renderSequenceMermaid() string {
	var b strings.Builder
	b.WriteString("sequenceDiagram\n")
	declared := map[string]bool{}
	for _, sc := range m.Scenarios {
		for _, st := range sc.Steps {
			for _, p := range []string{st.From, st.To} {
				if !declared[p] {
					declared[p] = true
					b.WriteString(fmt.Sprintf("  participant %s as %s\n", mermaidID(p), mermaidText(m.nodeName(p))))
				}
			}
		}
	}
	for i, sc := range m.Scenarios {
		title := sc.Name
		if sc.StoryID != "" {
			title += " (" + sc.StoryID + ")"
		}
		b.WriteString(fmt.Sprintf("  Note over %s: Сценарий %d: %s\n", mermaidID(firstParticipant(sc)), i+1, mermaidText(title)))
		for _, st := range sc.Steps {
			b.WriteString(fmt.Sprintf("  %s->>%s: %s\n", mermaidID(st.From), mermaidID(st.To), mermaidText(st.Label)))
		}
	}
	return b.String()
}

func firstParticipant(sc Scenario) string {
	if len(sc.Steps) > 0 {
		return sc.Steps[0].From
	}
	return ""
}

func (m *Model) sequenceAltText() string {
	var b strings.Builder
	b.WriteString("Диаграмма последовательности — " + CleanText(m.System.Name) + ". ")
	b.WriteString(fmt.Sprintf("Сценариев: %d", len(m.Scenarios)))
	if len(m.Scenarios) > 0 {
		names := make([]string, 0, len(m.Scenarios))
		for _, sc := range m.Scenarios {
			names = append(names, CleanText(sc.Name))
		}
		b.WriteString(": " + strings.Join(names, ", "))
	}
	b.WriteString(".")
	return b.String()
}

// ─── Общее ───────────────────────────────────────────────────────────────────

// writeMermaidEdge — стрелка с подписью и протоколом.
func writeMermaidEdge(b *strings.Builder, from, to, label, protocol string) {
	if from == "" || to == "" {
		return
	}
	l := strings.TrimSpace(label)
	if protocol != "" {
		l = strings.TrimSpace(l + " [" + protocol + "]")
	}
	if l != "" {
		b.WriteString(fmt.Sprintf("  %s -->|%s| %s\n", from, mermaidText(l), to))
	} else {
		b.WriteString(fmt.Sprintf("  %s --> %s\n", from, to))
	}
}

// mermaidID — безопасный идентификатор узла Mermaid: только буквы, цифры и _.
func mermaidID(s string) string {
	s = canon(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := b.String()
	if out == "" {
		return "n"
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "n" + out
	}
	return out
}

// platformName — имя площадки для Deploy-схемы.
func platformName(p Platform) string {
	name := strings.TrimSpace(p.Provider)
	if name == "" {
		return "Площадка не задана"
	}
	return name
}
