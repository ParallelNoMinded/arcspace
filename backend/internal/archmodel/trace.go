package archmodel

import (
	"sort"

	"arcspace/backend/internal/c4puml"
)

// Trace — детерминированная трассировка сценария: кратчайший путь в графе
// связей модели от актора к хранилищу. LLM выбирает сценарий и его название,
// но путь не выдумывает — он всегда есть в модели.
type Trace struct {
	StoryID string   `json:"storyId,omitempty"`
	Name    string   `json:"name"`
	Path    []string `json:"path"` // id участников по порядку
	Steps   []Step   `json:"steps"`
}

// TraceScenario — кратчайший путь от актора к хранилищу данных.
// Возвращает false, если пути нет: сценарий не рисуется, а не выдумывается.
//
// Детерминизм: соседи обходятся в отсортированном порядке, поэтому при
// одинаковой модели путь всегда один и тот же (BFS, первый найденный).
func (m *Model) TraceScenario(actorID, targetID string) (Trace, bool) {
	actorID, targetID = canon(actorID), canon(targetID)
	if actorID == "" || targetID == "" || actorID == targetID {
		return Trace{}, false
	}
	adj := m.adjacency()
	path, ok := shortestPath(adj, actorID, targetID)
	if !ok {
		return Trace{}, false
	}
	tr := Trace{Path: path}
	for i := 0; i+1 < len(path); i++ {
		tr.Steps = append(tr.Steps, Step{
			From:  path[i],
			To:    path[i+1],
			Label: m.relationLabel(path[i], path[i+1]),
		})
	}
	return tr, true
}

// TraceAll — трассировки всех сценариев модели: путь берётся из модели,
// название и история — из сценария. Сценарий отбрасывается, если хотя бы
// один его шаг — не ребро модели: LLM не может выдумать путь.
func (m *Model) TraceAll() []Trace {
	adj := m.adjacency()
	var out []Trace
	for _, sc := range m.Scenarios {
		if len(sc.Steps) == 0 {
			continue
		}
		if !m.stepsExist(adj, sc.Steps) {
			continue
		}
		from, to := sc.Steps[0].From, sc.Steps[len(sc.Steps)-1].To
		tr, ok := m.TraceScenario(from, to)
		if !ok {
			continue
		}
		tr.Name, tr.StoryID = sc.Name, sc.StoryID
		out = append(out, tr)
	}
	return out
}

// stepsExist — каждый шаг сценария есть в графе связей модели.
func (m *Model) stepsExist(adj map[string][]string, steps []Step) bool {
	for _, st := range steps {
		from, to := canon(st.From), canon(st.To)
		found := false
		for _, nb := range adj[from] {
			if nb == to {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// adjacency — граф связей модели: id → отсортированные соседи.
// Рёбра ненаправленные: трассировка идёт по связям в обе стороны.
func (m *Model) adjacency() map[string][]string {
	set := map[string]map[string]bool{}
	add := func(a, b string) {
		a, b = canon(a), canon(b)
		if a == "" || b == "" || a == b {
			return
		}
		if set[a] == nil {
			set[a] = map[string]bool{}
		}
		if set[b] == nil {
			set[b] = map[string]bool{}
		}
		set[a][b] = true
		set[b][a] = true
	}
	for _, r := range m.Relations {
		add(r.From, r.To)
	}
	adj := make(map[string][]string, len(set))
	for id, nb := range set {
		list := make([]string, 0, len(nb))
		for n := range nb {
			list = append(list, n)
		}
		sort.Strings(list)
		adj[id] = list
	}
	return adj
}

// shortestPath — BFS по отсортированным соседям: первый найденный путь
// детерминирован. Возвращает путь включительно с концами.
func shortestPath(adj map[string][]string, from, to string) ([]string, bool) {
	if _, ok := adj[from]; !ok {
		return nil, false
	}
	prev := map[string]string{from: ""}
	queue := []string{from}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == to {
			return buildPath(prev, to), true
		}
		for _, nb := range adj[cur] {
			if _, seen := prev[nb]; seen {
				continue
			}
			prev[nb] = cur
			queue = append(queue, nb)
		}
	}
	return nil, false
}

func buildPath(prev map[string]string, to string) []string {
	var rev []string
	for cur := to; cur != ""; cur = prev[cur] {
		rev = append(rev, cur)
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// relationLabel — подпись связи между двумя участниками (для шага сценария).
func (m *Model) relationLabel(from, to string) string {
	for _, r := range m.Relations {
		if canon(r.From) == from && canon(r.To) == to {
			return CleanText(r.Label)
		}
	}
	for _, r := range m.Relations {
		if canon(r.From) == to && canon(r.To) == from {
			return CleanText(r.Label)
		}
	}
	return ""
}

func canon(s string) string { return c4puml.CanonID(s) }
