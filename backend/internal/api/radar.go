package api

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/mldelivery"
)

// Radar estimates only the supplied ML work. IDs are local to the requesting WBS.
type RadarTask struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Story string `json:"story"`
}
type RadarEstimate struct {
	ID        string `json:"id"`
	Hours     int    `json:"hours"`
	MLRef     string `json:"mlRef"`
	Rationale string `json:"rationale"`
}

var ErrRadarScope = errors.New("incomplete ML estimate")
var ErrRadarFacts = errors.New("no verified ML facts")

func (s *JobProcessorSet) EstimateRadar(ctx context.Context, id, prd string, tasks []RadarTask) ([]RadarEstimate, error) {
	ctx = ai.WithSessionID(ctx, id)
	llm := s.mlLLM(ctx, "", "", "", nil)
	facts, err := mldelivery.ExtractFacts(ctx, llm, []mldelivery.Source{{Kind: mldelivery.SourcePRD, Text: prd}})
	if err != nil {
		return nil, err
	}
	if len(facts) == 0 {
		return nil, ErrRadarFacts
	}
	docs, err := mldelivery.GenerateDocs(ctx, llm, facts, "", "", nil, nil)
	if err != nil {
		return nil, err
	}
	if err = mldelivery.ValidateDocSet(docs); err != nil {
		return nil, err
	}
	out := make([]RadarEstimate, 0, len(tasks))
	// Keep the full set of documents but bound the output of each completion.
	for len(tasks) > 0 {
		n := min(12, len(tasks))
		estimates, err := estimateRadarBatch(ctx, llm, docs, tasks[:n])
		if err != nil {
			return nil, err
		}
		out = append(out, estimates...)
		tasks = tasks[n:]
	}
	return out, nil
}

func estimateRadarBatch(ctx context.Context, llm mldelivery.LLM, docs []mldelivery.Doc, tasks []RadarTask) ([]RadarEstimate, error) {
	var stories []mldelivery.StoryRef
	var existing []mldelivery.ExistingTask
	for i, t := range tasks {
		sid := fmt.Sprintf("S%d", i+1)
		stories = append(stories, mldelivery.StoryRef{ID: sid, Name: t.Story})
		existing = append(existing, mldelivery.ExistingTask{ID: t.ID, StoryID: sid, Name: t.Name, Role: mldelivery.DefaultDSRole})
	}
	p, err := mldelivery.EstimateFixedTasks(ctx, llm, docs, stories, existing)
	if err != nil {
		return nil, err
	}
	if len(p.Changes) != len(tasks) || len(p.Warnings) > 0 || len(p.Skipped) > 0 {
		return nil, ErrRadarScope
	}
	seen := map[string]bool{}
	var out []RadarEstimate
	for _, c := range p.Changes {
		t := c.Task
		if c.Kind != "change" || t == nil || c.Before == nil || seen[t.ID] ||
			t.StoryID != c.Before.StoryID || t.Name != c.Before.Name || t.Role != mldelivery.DefaultDSRole ||
			t.Hours != float64(int(t.Hours)) || strings.TrimSpace(t.Rationale) == "" {
			return nil, ErrRadarScope
		}
		seen[t.ID] = true
		out = append(out, RadarEstimate{ID: t.ID, Hours: int(t.Hours), MLRef: t.MLRef, Rationale: t.Rationale})
	}
	return out, nil
}
