package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"arcspace/backend/internal/api"
)

type radarRequest struct {
	Requirements string          `json:"requirements"`
	Tasks        []api.RadarTask `json:"tasks"`
}

func (q *radarRequest) valid() bool {
	if strings.TrimSpace(q.Requirements) == "" || len(q.Tasks) == 0 || len(q.Tasks) > 120 {
		return false
	}
	ids := map[string]bool{}
	for _, t := range q.Tasks {
		if strings.TrimSpace(t.Name) == "" || strings.TrimSpace(t.ID) == "" || len(t.ID) > 64 || ids[t.ID] {
			return false
		}
		ids[t.ID] = true
	}
	return true
}

func radarHandler(token string, p *api.JobProcessorSet) http.Handler {
	return asyncHandler(token, "/v1/radar", (*radarRequest).valid, func(ctx context.Context, id string, q radarRequest) []byte {
		tasks, err := p.EstimateRadar(ctx, id, q.Requirements, q.Tasks)
		if err != nil {
			code := "generation_failed"
			switch {
			case ctx.Err() != nil:
				code = "timeout"
			case errors.Is(err, api.ErrRadarScope):
				code = "incomplete"
			case errors.Is(err, api.ErrRadarFacts):
				code = "no_facts"
			}
			data, _ := json.Marshal(map[string]string{"status": "failed", "error": code})
			return data
		}
		data, _ := json.Marshal(map[string]any{"status": "done", "tasks": tasks})
		return data
	})
}
