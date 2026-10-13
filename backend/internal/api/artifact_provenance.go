package api

// Происхождение схем: какой моделью LLM, какой версией системного промпта,
// каким действием, кем, когда и из каких входов сделана схема. Задачи
// генерации кладут происхождение в контекст; модель архитектуры сохраняет
// его вместе с собой, её схемы — копию.

import (
	"context"
	"strings"
	"time"

	"arcspace/backend/internal/ai"
)

// SchemaProvenance — происхождение схемы или модели архитектуры.
type SchemaProvenance struct {
	LLM           string            `json:"llm,omitempty"`           // провайдер · модель
	PromptVersion string            `json:"promptVersion,omitempty"` // promptcore.Version
	Action        string            `json:"action,omitempty"`        // analysis|generate|feedback|fresh|repair|batch|tech-mapping
	By            string            `json:"by,omitempty"`
	At            time.Time         `json:"at"`
	Inputs        map[string]string `json:"inputs,omitempty"` // отпечатки входов (artifacts)
}

type provenanceKey struct{}

// withProvenance — происхождение изменений модели, сделанных в ctx.
func withProvenance(ctx context.Context, p SchemaProvenance) context.Context {
	return context.WithValue(ctx, provenanceKey{}, p)
}

func provenanceFrom(ctx context.Context) (SchemaProvenance, bool) {
	p, ok := ctx.Value(provenanceKey{}).(SchemaProvenance)
	return p, ok
}

// routeLabel — «провайдер · модель» из подписи маршрута роутера.
func routeLabel(sig string) string {
	kind, rest, _ := strings.Cut(sig, ":")
	parts := strings.Split(rest, "|")
	switch {
	case kind == "route" && len(parts) >= 3:
		return parts[0] + " · " + parts[2]
	case kind == "provider" && len(parts) >= 2 && parts[1] != "":
		return parts[0] + " · " + parts[1]
	case len(parts) > 0:
		return parts[0]
	}
	return sig
}

// jobProvenance — происхождение для задачи генерации.
func jobProvenance(ctx context.Context, router *ai.Router, provider, action, author string) SchemaProvenance {
	p := SchemaProvenance{PromptVersion: ai.PromptVersion, Action: action, By: author, At: time.Now().UTC()}
	if router != nil {
		p.LLM = routeLabel(router.RouteSignature(ctx, provider, "arch.model"))
	}
	return p
}

// stampModelProvenance — происхождение сохраняемой модели и её схем.
func stampModelProvenance(ctx context.Context, m *ArchModel, tabs map[string]*C4Diagram) {
	p, ok := provenanceFrom(ctx)
	if !ok {
		return
	}
	p.Inputs = m.Basis
	m.Provenance = &p
	for _, d := range tabs {
		if d != nil {
			cp := p
			d.Provenance = &cp
		}
	}
}

// regenAction — действие перегенерации схемы по запросу.
func regenAction(req EnqueueAnalysisReq, feedback string) string {
	switch {
	case req.Mode == "repair":
		return "repair"
	case req.Fresh:
		return "fresh"
	case strings.TrimSpace(feedback) != "":
		return "feedback"
	}
	return "generate"
}
