package api

// Что достроить в модели архитектуры под запрошенные вкладки: компоненты C3
// (для выбранного сервиса, с пересборкой по запросу), операции API и
// сценарии Sequence. Операции и сценарии строятся по историям WBS проекта;
// изменились истории — строятся заново.

import (
	"context"
	"fmt"
	"sort"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/artifacts"
)

type modelNeeds struct {
	C3                bool
	Operations        bool
	Scenarios         bool
	C3Container       string // сервис для C3 (выбор архитектора)
	RebuildComponents bool   // пересобрать компоненты C3
	Stories           []WBSStory
	storiesLoaded     bool
	// В автономном пакете сбой отдельной вкладки не прерывает остальные.
	// nil сохраняет строгий режим для проектов ArcSpace.
	stageErrors map[string]string
}

// needsFor — что нужно модели для вкладок.
func needsFor(tabs ...string) modelNeeds {
	var n modelNeeds
	for _, t := range tabs {
		switch t {
		case "c3":
			n.C3 = true
		case "api":
			n.Operations = true
		case "sequence":
			n.Operations, n.Scenarios = true, true
		}
	}
	return n
}

// withStories — истории WBS проекта для операций и сценариев.
func (s *JobProcessorSet) withStories(ctx context.Context, projectID string, n modelNeeds) modelNeeds {
	if n.storiesLoaded || !(n.Operations || n.Scenarios) {
		return n
	}
	if _, stories, ok := s.projectArtifacts(ctx, projectID); ok {
		n.Stories = stories
	}
	n.storiesLoaded = true
	return n
}

// projectStories — истории WBS проекта для промпта модели архитектуры:
// модель видит их уже при анализе, а не только при построении API и Sequence.
// Проекта или историй нет — nil (промпт без блока историй).
func (s *JobProcessorSet) projectStories(ctx context.Context, projectID string) []WBSStory {
	if projectID == "" || s.Pool == nil {
		return nil
	}
	_, stories, ok := s.projectArtifacts(ctx, projectID)
	if !ok {
		return nil
	}
	return stories
}

// storiesFingerprint — отпечаток историй WBS (как в artifact_staleness.go).
func storiesFingerprint(stories []WBSStory) string {
	keys := make([]string, 0, len(stories))
	for _, s := range stories {
		keys = append(keys, s.ID+" "+s.Name)
	}
	sort.Strings(keys)
	return artifacts.Hash(keys...)
}

// completeModel достраивает модель под запрос. true — модель изменилась.
func completeModel(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, m *ArchModel, requirements string, n modelNeeds) (bool, error) {
	changed := false
	if n.C3Container != "" && n.C3Container != m.C3Container {
		m.C3Container = n.C3Container
		m.Normalize()
		changed = m.C3Container == canonID(n.C3Container)
		if !changed {
			return false, fmt.Errorf("сервис %q не найден в модели архитектуры", n.C3Container)
		}
	}
	if n.RebuildComponents {
		if t, ok := m.C3Target(); ok && dropComponentsOf(m, t.ID) {
			changed = true
		}
	}
	if n.Operations || n.Scenarios {
		added, err := completeInterfaces(ctx, queue, router, m, requirements, n)
		if err != nil {
			return false, err
		}
		changed = changed || added
	}
	if n.C3 {
		added, err := ensureComponents(ctx, queue, router, m, requirements)
		if err != nil {
			if n.stageErrors == nil {
				return false, fmt.Errorf("компоненты C3: %w", err)
			}
			n.stageErrors["c3"] = "generation_failed"
		}
		changed = changed || added
	}
	return changed, nil
}

// Sequence зависит от операций API. При сбое этой цепочки C3 всё ещё
// можно построить по контейнерам и связям исходной модели.
func completeInterfaces(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, m *ArchModel, requirements string, n modelNeeds) (bool, error) {
	// Истории изменились после построения операций — строим заново.
	if fp := storiesFingerprint(n.Stories); len(m.Operations) > 0 && m.Basis != nil && m.Basis[artifacts.Stories] != "" && m.Basis[artifacts.Stories] != fp {
		m.Operations, m.Scenarios = nil, nil
	}
	added, err := ensureOperations(ctx, queue, router, m, n.Stories, requirements)
	if err != nil {
		if n.stageErrors == nil {
			return false, fmt.Errorf("операции API: %w", err)
		}
		n.stageErrors["api"] = "generation_failed"
		if n.Scenarios {
			n.stageErrors["sequence"] = "dependency_failed"
		}
		return false, nil
	}
	if !n.Scenarios {
		return added, nil
	}
	scenarios, err := ensureScenarios(ctx, queue, router, m, n.Stories, requirements)
	if err != nil {
		if n.stageErrors == nil {
			return false, fmt.Errorf("сценарии Sequence: %w", err)
		}
		n.stageErrors["sequence"] = "generation_failed"
	}
	return added || scenarios, nil
}
