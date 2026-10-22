package api

// Защита базы (ADR дрейфа): после того как архитектор зафиксировал базу графа,
// перегенерация модели по фидбеку — только правка. Контейнеры и таблицы базы,
// которые модель удалила или чьи название, технологию и вид поменяла, хотя
// фидбек о них не говорит, возвращаются из прежней модели. «С нуля» —
// явная кнопка — защиту не проходит.

import (
	"context"
	"log/slog"
	"strings"

	"arcspace/backend/internal/archgraph"
)

// baselineElementIDs — локальные id контейнеров, хранилищ и таблиц базы проекта.
func (s *JobProcessorSet) baselineElementIDs(ctx context.Context, projectID string) map[string]bool {
	if s.Pool == nil || projectID == "" {
		return nil
	}
	base, err := newGraphStore(s.Pool).Baseline(ctx, projectID)
	if err != nil {
		return nil
	}
	ids := map[string]bool{}
	for _, n := range base.Graph.OfKind(archgraph.KindContainer, archgraph.KindStore, archgraph.KindTable) {
		if i := strings.Index(n.ID, ":"); i >= 0 {
			ids[n.ID[i+1:]] = true
		}
	}
	return ids
}

// applyBaselineGuard — защита базы для правки модели проекта.
func (s *JobProcessorSet) applyBaselineGuard(ctx context.Context, projectID string, before, after *ArchModel, feedback string) {
	if restored := guardBaseline(before, after, s.baselineElementIDs(ctx, projectID), feedback); len(restored) > 0 {
		slog.Warn("arch model: baseline elements changed without feedback, restored", "project", projectID, "elements", restored)
	}
}
