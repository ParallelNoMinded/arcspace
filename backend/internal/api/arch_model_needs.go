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
		if t, ok := m.c3Target(); ok && dropComponentsOf(m, t.ID) {
			changed = true
		}
	}
	if n.Operations || n.Scenarios {
		// Истории изменились после построения операций — строим заново.
		if fp := storiesFingerprint(n.Stories); len(m.Operations) > 0 && m.Basis != nil && m.Basis[artifacts.Stories] != "" && m.Basis[artifacts.Stories] != fp {
			m.Operations, m.Scenarios = nil, nil
			changed = true
		}
		added, err := ensureOperations(ctx, queue, router, m, n.Stories, requirements)
		if err != nil {
			return false, fmt.Errorf("операции API: %w", err)
		}
		changed = changed || added
	}
	if n.Scenarios {
		added, err := ensureScenarios(ctx, queue, router, m, n.Stories, requirements)
		if err != nil {
			return false, fmt.Errorf("сценарии Sequence: %w", err)
		}
		changed = changed || added
	}
	if n.C3 {
		added, err := ensureComponents(ctx, queue, router, m, requirements)
		if err != nil {
			return false, fmt.Errorf("компоненты C3: %w", err)
		}
		changed = changed || added
	}
	return changed, nil
}

// dropComponentsOf убирает компоненты контейнера и их связи.
func dropComponentsOf(m *ArchModel, containerID string) bool {
	gone := map[string]bool{}
	var keep []ArchComponent
	for _, c := range m.Components {
		if c.ContainerID == containerID {
			gone[c.ID] = true
			continue
		}
		keep = append(keep, c)
	}
	if len(gone) == 0 {
		return false
	}
	m.Components = keep
	var rels []ArchRel
	for _, r := range m.ComponentRelations {
		if !gone[r.From] && !gone[r.To] {
			rels = append(rels, r)
		}
	}
	m.ComponentRelations = rels
	return true
}
