package api

// Консенсус модели архитектуры: K независимых прогонов, в модель попадают
// элементы, которые построило большинство прогонов. Остальные — нестабильные:
// они не попадают в схемы и показываются архитектору как риск («модель то
// предлагает, то нет — решите»). Включается для пресета Production и
// переменной ARCH_MODEL_RUNS.

import (
	"context"
	"log/slog"
	"os"
	"sort"
	"strconv"

	"arcspace/backend/internal/ai"
)

type consensusRunsKey struct{}

// WithModelConsensus — число прогонов модели архитектуры для запросов ctx.
func WithModelConsensus(ctx context.Context, runs int) context.Context {
	return context.WithValue(ctx, consensusRunsKey{}, runs)
}

// modelConsensusRuns — прогонов модели: из ctx, иначе ARCH_MODEL_RUNS, иначе 1.
func modelConsensusRuns(ctx context.Context) int {
	n, _ := ctx.Value(consensusRunsKey{}).(int)
	if v, err := strconv.Atoi(os.Getenv("ARCH_MODEL_RUNS")); err == nil && v > n {
		n = v
	}
	if n < 1 {
		return 1
	}
	if n > 5 {
		return 5
	}
	return n
}

type elemCluster struct {
	votes int
	keys  map[string]bool // id и ключи названий всех вариантов
	rep   string          // id представителя (из первого прогона, где элемент есть)
}

// clusterize группирует элементы прогонов по id или названию. ids[i] —
// элементы прогона i как (id, название). Возвращает кластеры и отображение
// (прогон, id) → id представителя.
func clusterize(ids [][][2]string) ([]*elemCluster, []map[string]string) {
	var cs []*elemCluster
	maps := make([]map[string]string, len(ids))
	for run, elems := range ids {
		maps[run] = map[string]string{}
		seen := map[*elemCluster]bool{}
		for _, e := range elems {
			id, nk := e[0], compNameKey(e[1])
			var c *elemCluster
			for _, x := range cs {
				if x.keys[id] || (nk != "" && x.keys["n:"+nk]) {
					c = x
					break
				}
			}
			if c == nil {
				c = &elemCluster{keys: map[string]bool{}, rep: id}
				cs = append(cs, c)
			}
			c.keys[id] = true
			if nk != "" {
				c.keys["n:"+nk] = true
			}
			if !seen[c] {
				c.votes++
				seen[c] = true
			}
			maps[run][id] = c.rep
		}
	}
	return cs, maps
}

// consensusModel — модель большинства из прогонов. unstable — названия
// элементов, которые построило меньшинство прогонов.
func consensusModel(models []*ArchModel) (*ArchModel, []string) {
	if len(models) == 1 {
		return models[0], nil
	}
	quorum := len(models)/2 + 1
	collect := func(get func(m *ArchModel) [][2]string) ([]*elemCluster, []map[string]string) {
		var all [][][2]string
		for _, m := range models {
			all = append(all, get(m))
		}
		return clusterize(all)
	}
	nodes := func(ns []ArchNode) [][2]string {
		var out [][2]string
		for _, n := range ns {
			out = append(out, [2]string{n.ID, n.Name})
		}
		return out
	}
	actorC, actorM := collect(func(m *ArchModel) [][2]string { return nodes(m.Actors) })
	extC, extM := collect(func(m *ArchModel) [][2]string { return nodes(m.Externals) })
	contC, contM := collect(func(m *ArchModel) [][2]string {
		var out [][2]string
		for _, c := range m.Containers {
			out = append(out, [2]string{c.ID, c.Name})
		}
		return out
	})
	tblC, tblM := collect(func(m *ArchModel) [][2]string {
		var out [][2]string
		for _, t := range m.Tables {
			out = append(out, [2]string{t.ID, t.Name})
		}
		return out
	})

	kept := map[string]bool{}
	var unstable []string
	keep := func(cs []*elemCluster) {
		for _, c := range cs {
			if c.votes >= quorum {
				kept[c.rep] = true
			}
		}
	}
	keep(actorC)
	keep(extC)
	keep(contC)
	keep(tblC)

	// Представитель элемента — первый прогон, где он есть; модель-основа —
	// прогон с наибольшим числом устойчивых элементов.
	idMaps := make([]map[string]string, len(models))
	for i := range models {
		idMaps[i] = map[string]string{}
		for _, mm := range []map[string]string{actorM[i], extM[i], contM[i], tblM[i]} {
			for k, v := range mm {
				idMaps[i][k] = v
			}
		}
	}
	best, bestScore := 0, -1
	for i, m := range models {
		score := 0
		for _, c := range m.Containers {
			if kept[idMaps[i][c.ID]] {
				score++
			}
		}
		if score > bestScore {
			best, bestScore = i, score
		}
	}
	out := models[best].Clone()
	out.Actors, out.Externals, out.Containers, out.Tables = nil, nil, nil, nil
	added := map[string]bool{}
	order := []int{best}
	for j := range models {
		if j != best {
			order = append(order, j)
		}
	}
	for _, j := range order {
		m := models[j]
		for _, a := range m.Actors {
			if rep := idMaps[j][a.ID]; kept[rep] && !added[rep] {
				a.ID, added[rep] = rep, true
				out.Actors = append(out.Actors, a)
			}
		}
		for _, e := range m.Externals {
			if rep := idMaps[j][e.ID]; kept[rep] && !added[rep] {
				e.ID, added[rep] = rep, true
				out.Externals = append(out.Externals, e)
			}
		}
		for _, c := range m.Containers {
			if rep := idMaps[j][c.ID]; kept[rep] && !added[rep] {
				c.ID, added[rep] = rep, true
				out.Containers = append(out.Containers, c)
			}
		}
		for _, t := range m.Tables {
			if rep := idMaps[j][t.ID]; kept[rep] && !added[rep] {
				t.ID, added[rep] = rep, true
				out.Tables = append(out.Tables, t)
			}
		}
	}
	// Связи — по большинству, с id представителей.
	relVotes := map[string]int{}
	relFirst := map[string]ArchRel{}
	for j, m := range models {
		seen := map[string]bool{}
		for _, r := range m.Relations {
			from, to := idMaps[j][r.From], idMaps[j][r.To]
			if !kept[from] || !kept[to] {
				continue
			}
			k := from + "->" + to
			if seen[k] {
				continue
			}
			seen[k] = true
			relVotes[k]++
			if _, ok := relFirst[k]; !ok || j == best {
				r.From, r.To = from, to
				relFirst[k] = r
			}
		}
	}
	out.Relations = nil
	keys := make([]string, 0, len(relVotes))
	for k := range relVotes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if relVotes[k] >= quorum {
			out.Relations = append(out.Relations, relFirst[k])
		}
	}
	for _, group := range [][]*elemCluster{contC, extC, tblC, actorC} {
		for _, c := range group {
			if c.votes < quorum {
				unstable = append(unstable, labelOfCluster(models, idMaps, c.rep))
			}
		}
	}
	out.Components, out.ComponentRelations = nil, nil
	out.Unstable = unstable
	out.Normalize()
	return out, unstable
}

func labelOfCluster(models []*ArchModel, idMaps []map[string]string, rep string) string {
	for j, m := range models {
		for _, c := range m.Containers {
			if idMaps[j][c.ID] == rep {
				return "контейнер «" + c.Name + "»"
			}
		}
		for _, t := range m.Tables {
			if idMaps[j][t.ID] == rep {
				return "таблица «" + t.Name + "»"
			}
		}
		for _, e := range m.Externals {
			if idMaps[j][e.ID] == rep {
				return "внешняя система «" + e.Name + "»"
			}
		}
		for _, a := range m.Actors {
			if idMaps[j][a.ID] == rep {
				return "актор «" + a.Name + "»"
			}
		}
	}
	return rep
}

// generateArchModelConsensus — модель по PRD с консенсусом прогонов.
func generateArchModelConsensus(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, requirements, registry string, providerName ...string) (*ArchModel, error) {
	runs := modelConsensusRuns(ctx)
	var models []*ArchModel
	var lastErr error
	for i := 0; i < runs; i++ {
		rctx := ctx
		if i > 0 {
			rctx = WithFreshGeneration(ctx) // независимый прогон, не из кэша
		}
		m, err := generateArchModel(rctx, queue, router, requirements, registry, providerName...)
		if err != nil {
			lastErr = err
			continue
		}
		models = append(models, m)
	}
	if len(models) == 0 {
		return nil, lastErr
	}
	m, unstable := consensusModel(models)
	attachPlatform(m, requirements)
	if len(unstable) > 0 {
		slog.Info("arch model consensus: unstable elements dropped", "runs", len(models), "count", len(unstable), "job", ai.SessionIDFromContext(ctx))
	}
	return m, nil
}

// withProjectConsensus — число прогонов модели по пресету проекта
// (Production — 3), если вызывающий его ещё не задал: перегенерация «с нуля»
// строит модель так же, как анализ.
func (s *JobProcessorSet) withProjectConsensus(ctx context.Context, projectID string) context.Context {
	if _, set := ctx.Value(consensusRunsKey{}).(int); set || s.Pool == nil || projectID == "" {
		return ctx
	}
	var preset string
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(result->>'preset', '') FROM saved_projects WHERE id=$1`, projectID).Scan(&preset)
	if preset == "prod" {
		return WithModelConsensus(ctx, 3)
	}
	return ctx
}
