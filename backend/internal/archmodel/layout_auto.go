package archmodel

import (
	"sort"
	"strings"
)

// Автораскладка схемы: ярусы и поток вызовов (по опыту ArchFlow, F1).
//
// Два режима:
//   - tiers — ярусы по типу узла: клиенты → шлюзы → сервисы → кэши/очереди →
//     БД → внешние. Внутри яруса узлы сортируются по барицентру (средняя
//     позиция соседей), чтобы уменьшить пересечения линий.
//   - flow — ярусы по длинному пути в DAG связей (обратные рёбра
//     отбрасываются), то есть по порядку вызовов.
//
// Широкие ярусы переносятся на дополнительные строки. Хранилища (БД, кэш,
// очередь) ставятся под сервисами, с которыми связаны.

// LayoutMode — режим автораскладки.
type LayoutMode string

const (
	// LayoutTiers — ярусы по типу узла.
	LayoutTiers LayoutMode = "tiers"
	// LayoutFlow — ярусы по потоку вызовов (длинный путь в DAG).
	LayoutFlow LayoutMode = "flow"
)

// LayoutNode — узел для раскладки.
type LayoutNode struct {
	ID     string
	Kind   string // service|ui|db|queue|cache|external|actor
	Width  float64
	Height float64
}

// LayoutEdge — связь для раскладки.
type LayoutEdge struct {
	From string
	To   string
}

// LayoutPos — позиция узла на схеме.
type LayoutPos struct {
	X float64
	Y float64
}

const (
	layoutGapX      = 56.0  // между соседями в строке
	layoutGapBand   = 110.0 // между ярусами (место для подписей связей)
	layoutGapWrap   = 48.0  // между перенесёнными строками одного яруса
	layoutMaxRowW   = 2100.0
	layoutDefaultW  = 200.0
	layoutDefaultH  = 80.0
)

// tierOf — ярус узла по типу.
func tierOf(kind string) int {
	switch strings.ToLower(kind) {
	case "ui", "actor", "client":
		return 0
	case "gateway":
		return 1
	case "service", "agent", "mcp", "security", "component":
		return 2
	case "cache", "queue", "event":
		return 3
	case "db", "storage", "table":
		return 4
	case "external", "llm":
		return 5
	default:
		return 2
	}
}

// flowRanks — ярус узла по длинному пути в DAG связей. Обратные рёбра
// (циклы) отбрасываются DFS; изолированные узлы попадают в ярус по типу.
func flowRanks(nodes []LayoutNode, edges []LayoutEdge) map[string]int {
	ids := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		ids[n.ID] = true
	}
	out := make(map[string][]string, len(nodes))
	for _, n := range nodes {
		out[n.ID] = nil
	}
	for _, e := range edges {
		if ids[e.From] && ids[e.To] && e.From != e.To {
			out[e.From] = append(out[e.From], e.To)
		}
	}
	// Стабильный порядок обхода: по ярусу типа, затем по id.
	order := make([]LayoutNode, len(nodes))
	copy(order, nodes)
	sort.SliceStable(order, func(i, j int) bool {
		ti, tj := tierOf(order[i].Kind), tierOf(order[j].Kind)
		if ti != tj {
			return ti < tj
		}
		return order[i].ID < order[j].ID
	})

	state := make(map[string]int, len(nodes)) // 0 — не посещён, 1 — в стеке, 2 — готов
	dag := make(map[string][]string, len(nodes))
	for _, n := range nodes {
		dag[n.ID] = nil
	}
	var visit func(v string)
	visit = func(v string) {
		state[v] = 1
		for _, w := range out[v] {
			if state[w] == 1 {
				continue // обратное ребро — цикл
			}
			dag[v] = append(dag[v], w)
			if state[w] == 0 {
				visit(w)
			}
		}
		state[v] = 2
	}
	for _, n := range order {
		if state[n.ID] == 0 {
			visit(n.ID)
		}
	}

	// Длинный путь от источников (алгоритм Кана).
	indeg := make(map[string]int, len(nodes))
	for _, n := range nodes {
		indeg[n.ID] = 0
	}
	for _, ws := range dag {
		for _, w := range ws {
			indeg[w]++
		}
	}
	rank := make(map[string]int, len(nodes))
	queue := make([]string, 0, len(nodes))
	for _, n := range order {
		if indeg[n.ID] == 0 {
			queue = append(queue, n.ID)
			rank[n.ID] = 0
		}
	}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for _, w := range dag[v] {
			if rank[v]+1 > rank[w] {
				rank[w] = rank[v] + 1
			}
			indeg[w]--
			if indeg[w] == 0 {
				queue = append(queue, w)
			}
		}
	}

	// Изолированные узлы — в ярус по типу (таблицы и события в конец).
	maxRank := 0
	for _, r := range rank {
		if r > maxRank {
			maxRank = r
		}
	}
	linked := make(map[string]bool, len(nodes))
	for _, e := range edges {
		linked[e.From] = true
		linked[e.To] = true
	}
	for _, n := range nodes {
		if !linked[n.ID] {
			k := strings.ToLower(n.Kind)
			if k == "table" || k == "event" {
				rank[n.ID] = maxRank + 1
			} else {
				t := tierOf(n.Kind)
				if t > maxRank {
					t = maxRank
				}
				rank[n.ID] = t
			}
		}
	}
	return rank
}

// AutoLayout раскладывает узлы по ярусам. Возвращает позиции (левый верхний
// угол узла). Детерминирована: одинаковый вход — одинаковый выход.
func AutoLayout(nodes []LayoutNode, edges []LayoutEdge, mode LayoutMode) map[string]LayoutPos {
	result := make(map[string]LayoutPos, len(nodes))
	if len(nodes) == 0 {
		return result
	}

	// Ярус каждого узла.
	rank := make(map[string]int, len(nodes))
	if mode == LayoutFlow {
		rank = flowRanks(nodes, edges)
	} else {
		for _, n := range nodes {
			rank[n.ID] = tierOf(n.Kind)
		}
	}

	// Группируем по ярусам.
	bands := map[int][]LayoutNode{}
	for _, n := range nodes {
		r := rank[n.ID]
		bands[r] = append(bands[r], n)
	}
	ranks := make([]int, 0, len(bands))
	for r := range bands {
		ranks = append(ranks, r)
	}
	sort.Ints(ranks)

	// Соседи для барицентра.
	adj := make(map[string][]string, len(nodes))
	for _, e := range edges {
		if e.From == e.To {
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
		adj[e.To] = append(adj[e.To], e.From)
	}

	// Порядок внутри яруса: барицентр по уже разложенным соседям.
	posX := make(map[string]float64, len(nodes))
	order := make(map[int][]LayoutNode, len(bands))
	for _, r := range ranks {
		band := bands[r]
		sort.SliceStable(band, func(i, j int) bool {
			bi, bj := barycenter(band[i].ID, adj, posX), barycenter(band[j].ID, adj, posX)
			if bi != bj {
				return bi < bj
			}
			return band[i].ID < band[j].ID
		})
		order[r] = band
		// Временные x для следующего яруса.
		x := 0.0
		for _, n := range band {
			posX[n.ID] = x
			x += nodeWidth(n) + layoutGapX
		}
	}

	// Раскладка по строкам с переносом.
	y := 0.0
	for _, r := range ranks {
		band := order[r]
		rowW := 0.0
		rowH := 0.0
		x := 0.0
		rowStart := 0
		flush := func(end int) {
			if end <= rowStart {
				return
			}
			// Центрируем строку относительно максимальной ширины яруса.
			shift := (maxRowWidth(band) - rowW) / 2
			for _, n := range band[rowStart:end] {
				result[n.ID] = LayoutPos{X: x + shift, Y: y}
				x += nodeWidth(n) + layoutGapX
			}
			y += rowH + layoutGapWrap
			x = 0
			rowW = 0
			rowH = 0
			rowStart = end
		}
		for i, n := range band {
			w := nodeWidth(n)
			if rowW > 0 && rowW+w > layoutMaxRowW {
				flush(i)
			}
			rowW += w + layoutGapX
			if h := nodeHeight(n); h > rowH {
				rowH = h
			}
		}
		flush(len(band))
		y += layoutGapBand - layoutGapWrap
	}
	return result
}

// barycenter — средняя позиция уже разложенных соседей; нет соседей — +Inf,
// чтобы узел ушёл в конец (стабильно по id).
func barycenter(id string, adj map[string][]string, posX map[string]float64) float64 {
	sum, n := 0.0, 0
	for _, nb := range adj[id] {
		if x, ok := posX[nb]; ok {
			sum += x
			n++
		}
	}
	if n == 0 {
		return 1e18
	}
	return sum / float64(n)
}

func nodeWidth(n LayoutNode) float64 {
	if n.Width > 0 {
		return n.Width
	}
	return layoutDefaultW
}

func nodeHeight(n LayoutNode) float64 {
	if n.Height > 0 {
		return n.Height
	}
	return layoutDefaultH
}

func maxRowWidth(band []LayoutNode) float64 {
	w := 0.0
	for _, n := range band {
		w += nodeWidth(n) + layoutGapX
	}
	if w > layoutMaxRowW {
		return layoutMaxRowW
	}
	return w
}

// LayoutModelNodes — узлы модели для автораскладки: акторы, внешние системы,
// контейнеры и таблицы.
func LayoutModelNodes(m *Model) []LayoutNode {
	if m == nil {
		return nil
	}
	nodes := make([]LayoutNode, 0, len(m.Actors)+len(m.Externals)+len(m.Containers)+len(m.Tables))
	for _, a := range m.Actors {
		nodes = append(nodes, LayoutNode{ID: a.ID, Kind: "actor"})
	}
	for _, e := range m.Externals {
		nodes = append(nodes, LayoutNode{ID: e.ID, Kind: "external"})
	}
	for _, c := range m.Containers {
		nodes = append(nodes, LayoutNode{ID: c.ID, Kind: c.Kind})
	}
	for _, t := range m.Tables {
		nodes = append(nodes, LayoutNode{ID: t.ID, Kind: "table"})
	}
	return nodes
}

// LayoutModelEdges — связи модели для автораскладки.
func LayoutModelEdges(m *Model) []LayoutEdge {
	if m == nil {
		return nil
	}
	edges := make([]LayoutEdge, 0, len(m.Relations))
	for _, r := range m.Relations {
		edges = append(edges, LayoutEdge{From: r.From, To: r.To})
	}
	return edges
}
