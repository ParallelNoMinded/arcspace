package main

import (
	"context"

	"arcspace/backend/internal/api"
)

type artifact struct {
	PumlCode    string              `json:"pumlCode,omitempty"`
	SVG         string              `json:"svg,omitempty"`
	OpenAPISpec string              `json:"openapiSpec,omitempty"`
	Summary     string              `json:"summary,omitempty"`
	DeployViews map[string]artifact `json:"deployViews,omitempty"`
}

type result struct {
	Quality  *api.ConsistencyReport `json:"quality,omitempty"`
	Status   string                 `json:"status"`
	Diagrams map[string]artifact    `json:"diagrams"`
	Errors   map[string]string      `json:"errors,omitempty"`
}

func (s *service) result(ctx context.Context, batch *api.DiagramBatch) result {
	out := result{Status: "done", Diagrams: map[string]artifact{}, Quality: &batch.Quality, Errors: batch.Errors}
	if out.Errors == nil {
		out.Errors = make(map[string]string)
	}
	draw := func(key, code string) artifact {
		a := artifact{PumlCode: code}
		if code != "" {
			prepared := api.PreparePumlForRender(code)
			svg, err := s.render(ctx, prepared)
			if err != nil {
				out.Errors[key] = "render_failed"
			} else {
				a.PumlCode = prepared
				a.SVG = svg
			}
		}
		return a
	}
	for t, d := range batch.Tabs {
		a := draw(t, d.PumlCode)
		a.OpenAPISpec = d.OpenAPISpec
		a.Summary = d.Summary
		for view, code := range d.DeployViews {
			if view == "runtime" {
				continue
			} // already returned as the main deploy diagram
			if a.DeployViews == nil {
				a.DeployViews = map[string]artifact{}
			}
			a.DeployViews[view] = draw(t+"."+view, code)
		}
		out.Diagrams[t] = a
	}
	if len(out.Errors) > 0 || len(out.Quality.Findings) > 0 {
		out.Status = "partial"
	}
	if len(out.Diagrams) == 0 {
		out.Status = "failed"
		out.Quality = nil
	}
	return out
}
