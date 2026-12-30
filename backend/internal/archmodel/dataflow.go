package archmodel

import (
	"fmt"
	"sort"
	"strings"
)

// Зоны доверия dataflow: от публичной к данным. Порядок фиксирован —
// схема рисуется одинаково при одной и той же модели.
const (
	ZonePublic  = "public"  // акторы и внешние системы
	ZoneEdge    = "edge"    // UI, шлюзы, балансировщики
	ZonePrivate = "private" // сервисы и очереди
	ZoneData    = "data"    // хранилища
)

// zoneOrder — порядок зон на схеме (сверху вниз).
var zoneOrder = []string{ZonePublic, ZoneEdge, ZonePrivate, ZoneData}

// zoneTitles — человекочитаемые названия зон.
var zoneTitles = map[string]string{
	ZonePublic:  "Публичная зона",
	ZoneEdge:    "Периметр",
	ZonePrivate: "Приватная зона",
	ZoneData:    "Данные",
}

// Dataflow — поток данных через границы доверия.
type Dataflow struct {
	Zones []DataflowZone `json:"zones"`
	Flows []DataflowFlow `json:"flows"`
}

// DataflowZone — зона доверия с её участниками.
type DataflowZone struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Nodes []string `json:"nodes"` // id участников
}

// DataflowFlow — поток между участниками (ребро модели).
type DataflowFlow struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Label    string `json:"label"`
	Protocol string `json:"protocol,omitempty"`
	// Crosses — пересекает ли поток границу зон (поток наружу/внутрь).
	Crosses bool `json:"crosses"`
}

// ZoneOf — зона доверия участника модели.
func (m *Model) ZoneOf(id string) string {
	id = canon(id)
	for _, a := range m.Actors {
		if canon(a.ID) == id {
			return ZonePublic
		}
	}
	for _, e := range m.Externals {
		if canon(e.ID) == id {
			return ZonePublic
		}
	}
	for _, c := range m.Containers {
		if canon(c.ID) != id {
			continue
		}
		switch c.Kind {
		case KindDB:
			return ZoneData
		case KindUI:
			return ZoneEdge
		default: // service, queue, cache
			return ZonePrivate
		}
	}
	return ""
}

// BuildDataflow — dataflow модели: участники раскладываются по зонам доверия,
// потоки — рёбра модели с пометкой пересечения границ.
func (m *Model) BuildDataflow() Dataflow {
	zones := map[string][]string{}
	add := func(id string) {
		z := m.ZoneOf(id)
		if z == "" {
			return
		}
		zones[z] = append(zones[z], canon(id))
	}
	for _, a := range m.Actors {
		add(a.ID)
	}
	for _, e := range m.Externals {
		add(e.ID)
	}
	for _, c := range m.Containers {
		add(c.ID)
	}

	df := Dataflow{}
	for _, z := range zoneOrder {
		nodes := zones[z]
		if len(nodes) == 0 {
			continue
		}
		sort.Strings(nodes)
		df.Zones = append(df.Zones, DataflowZone{ID: z, Title: zoneTitles[z], Nodes: nodes})
	}

	seen := map[string]bool{}
	for _, r := range m.Relations {
		from, to := canon(r.From), canon(r.To)
		if from == "" || to == "" || from == to {
			continue
		}
		key := from + "->" + to
		if seen[key] {
			continue
		}
		seen[key] = true
		zf, zt := m.ZoneOf(from), m.ZoneOf(to)
		df.Flows = append(df.Flows, DataflowFlow{
			From:     from,
			To:       to,
			Label:    CleanText(r.Label),
			Protocol: CleanText(r.Protocol),
			Crosses:  zf != "" && zt != "" && zf != zt,
		})
	}
	sort.Slice(df.Flows, func(i, j int) bool {
		if df.Flows[i].From != df.Flows[j].From {
			return df.Flows[i].From < df.Flows[j].From
		}
		return df.Flows[i].To < df.Flows[j].To
	})
	return df
}

// RenderDataflow — PlantUML dataflow: зоны доверия как прямоугольники,
// потоки — стрелки с подписью и протоколом.
func (m *Model) RenderDataflow() string {
	df := m.BuildDataflow()
	var b strings.Builder
	b.WriteString("@startuml\n")
	b.WriteString("title " + CleanText("Потоки данных — "+m.System.Name) + "\n\n")

	for _, z := range df.Zones {
		b.WriteString(fmt.Sprintf("rectangle %s as zone_%s {\n", q(z.Title), z.ID))
		for _, id := range z.Nodes {
			b.WriteString(fmt.Sprintf("  node %s as %s\n", q(m.nodeName(id)), id))
		}
		b.WriteString("}\n\n")
	}

	for _, f := range df.Flows {
		label := f.Label
		if f.Protocol != "" {
			label = strings.TrimSpace(label + " [" + f.Protocol + "]")
		}
		arrow := "-->"
		if f.Crosses {
			arrow = "..>" // пунктир — пересечение границы доверия
		}
		if label != "" {
			b.WriteString(fmt.Sprintf("%s %s %s : %s\n", f.From, arrow, f.To, label))
		} else {
			b.WriteString(fmt.Sprintf("%s %s %s\n", f.From, arrow, f.To))
		}
	}
	b.WriteString("@enduml\n")
	return b.String()
}

// DataflowAltText — словесное описание dataflow для доступности (alt-text):
// что за схема, какие зоны доверия и какие потоки пересекают их границы.
func (m *Model) DataflowAltText() string {
	df := m.BuildDataflow()
	if len(df.Zones) == 0 {
		return "Схема потоков данных: участники не заданы."
	}
	var b strings.Builder
	b.WriteString("Схема потоков данных — " + CleanText(m.System.Name) + ". ")
	b.WriteString(fmt.Sprintf("Зон доверия: %d", len(df.Zones)))
	parts := make([]string, 0, len(df.Zones))
	for _, z := range df.Zones {
		parts = append(parts, fmt.Sprintf("%s (%d)", z.Title, len(z.Nodes)))
	}
	b.WriteString(": " + strings.Join(parts, ", ") + ". ")

	cross := 0
	for _, f := range df.Flows {
		if f.Crosses {
			cross++
		}
	}
	b.WriteString(fmt.Sprintf("Потоков: %d, из них через границы доверия: %d.", len(df.Flows), cross))
	if cross > 0 {
		var list []string
		for _, f := range df.Flows {
			if !f.Crosses {
				continue
			}
			list = append(list, m.nodeName(f.From)+" → "+m.nodeName(f.To))
			if len(list) == 5 {
				break
			}
		}
		b.WriteString(" Пересекают границы: " + strings.Join(list, "; "))
		if cross > len(list) {
			b.WriteString(fmt.Sprintf(" и ещё %d", cross-len(list)))
		}
		b.WriteString(".")
	}
	return b.String()
}

// RenderDataflowMermaid — тот же dataflow в Mermaid: один граф, два вывода.
// Зоны доверия — subgraph, потоки — стрелки; пересечение границы — пунктир.
func (m *Model) RenderDataflowMermaid() string {
	df := m.BuildDataflow()
	var b strings.Builder
	b.WriteString("flowchart TD\n")

	for _, z := range df.Zones {
		b.WriteString(fmt.Sprintf("  subgraph zone_%s[%s]\n", z.ID, mermaidText(z.Title)))
		for _, id := range z.Nodes {
			b.WriteString(fmt.Sprintf("    %s[%s]\n", id, mermaidText(m.nodeName(id))))
		}
		b.WriteString("  end\n")
	}

	for _, f := range df.Flows {
		label := f.Label
		if f.Protocol != "" {
			label = strings.TrimSpace(label + " [" + f.Protocol + "]")
		}
		arrow := "-->"
		if f.Crosses {
			arrow = "-.->" // пунктир — пересечение границы доверия
		}
		if label != "" {
			b.WriteString(fmt.Sprintf("  %s %s|%s| %s\n", f.From, arrow, mermaidText(label), f.To))
		} else {
			b.WriteString(fmt.Sprintf("  %s %s %s\n", f.From, arrow, f.To))
		}
	}
	return b.String()
}

// mermaidText — безопасный текст для Mermaid: кавычки и переводы строк ломают
// разметку узла или подписи.
func mermaidText(s string) string {
	s = CleanText(s)
	s = strings.ReplaceAll(s, "\"", "'")
	s = strings.ReplaceAll(s, "|", "/")
	s = strings.ReplaceAll(s, "[", "(")
	s = strings.ReplaceAll(s, "]", ")")
	return s
}

// nodeName — имя участника модели по id (актор, внешняя система, контейнер).
func (m *Model) nodeName(id string) string {
	id = canon(id)
	for _, a := range m.Actors {
		if canon(a.ID) == id {
			return a.Name
		}
	}
	for _, e := range m.Externals {
		if canon(e.ID) == id {
			return e.Name
		}
	}
	for _, c := range m.Containers {
		if canon(c.ID) == id {
			return c.Name
		}
	}
	return id
}
