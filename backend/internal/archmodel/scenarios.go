package archmodel

import (
	"fmt"
	"strings"

	"arcspace/backend/internal/c4puml"
)

// maxScenarios — сколько ключевых сценариев рисует Sequence.
const MaxScenarios = 5

// ArchStep — шаг сценария.
type Step struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Label       string `json:"label"`
	OperationID string `json:"operationId,omitempty"`
}

// ArchScenario — сквозной сценарий истории.
type Scenario struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	StoryID string `json:"storyId,omitempty"`
	Steps   []Step `json:"steps"`
}

// NormalizeScenarios — участники и операции только из модели, у сценария
// не меньше двух шагов, не больше maxScenarios сценариев.
func (m *Model) NormalizeScenarios() {
	known := map[string]bool{}
	for _, a := range m.Actors {
		known[a.ID] = true
	}
	for _, e := range m.Externals {
		known[e.ID] = true
	}
	for _, c := range m.Containers {
		known[c.ID] = true
	}
	ops := map[string]Operation{}
	for _, op := range m.Operations {
		ops[op.ID] = op
	}
	ids := map[string]bool{}
	var out []Scenario
	for _, sc := range m.Scenarios {
		var steps []Step
		for _, st := range sc.Steps {
			st.From, st.To = c4puml.CanonID(st.From), c4puml.CanonID(st.To)
			if !known[st.From] || !known[st.To] || st.From == st.To {
				continue
			}
			st.Label = CleanText(st.Label)
			if st.OperationID = c4puml.CanonID(st.OperationID); st.OperationID != "" {
				if op, ok := ops[st.OperationID]; ok {
					// Эндпоинт — из модели, пояснение шага — в скобках.
					call := op.Method + " " + op.Path
					switch {
					case strings.HasPrefix(st.Label, call): // уже нормализован
					case st.Label != "":
						st.Label = call + " (" + st.Label + ")"
					default:
						st.Label = call
					}
				} else {
					st.OperationID = ""
				}
			}
			if st.Label == "" {
				continue
			}
			steps = append(steps, st)
		}
		if len(steps) < 2 {
			continue
		}
		sc.Steps = steps
		sc.ID = c4puml.CanonID(sc.ID)
		if sc.ID == "" || ids[sc.ID] {
			sc.ID = fmt.Sprintf("scenario_%d", len(out)+1)
		}
		ids[sc.ID] = true
		sc.Name, sc.StoryID = CleanText(sc.Name), strings.TrimSpace(sc.StoryID)
		if sc.Name == "" {
			sc.Name = sc.ID
		}
		out = append(out, sc)
		if len(out) == MaxScenarios {
			break
		}
	}
	m.Scenarios = out
}

// renderSequence — все сценарии модели на одной схеме, разделами.
func renderSequence(m *Model) (string, string) {
	kind := map[string]string{}
	name := map[string]string{}
	for _, a := range m.Actors {
		kind[a.ID], name[a.ID] = "actor", a.Name
	}
	for _, e := range m.Externals {
		kind[e.ID], name[e.ID] = "participant", e.Name+" (внешняя)"
	}
	for _, c := range m.Containers {
		switch c.Kind {
		case KindDB:
			kind[c.ID] = "database"
		case KindQueue, KindCache:
			kind[c.ID] = "queue"
		default:
			kind[c.ID] = "participant"
		}
		name[c.ID] = c.Name
	}
	var b strings.Builder
	b.WriteString("@startuml\nautonumber\n")
	declared := map[string]bool{}
	for _, sc := range m.Scenarios {
		for _, st := range sc.Steps {
			for _, p := range []string{st.From, st.To} {
				if !declared[p] {
					declared[p] = true
					b.WriteString(fmt.Sprintf("%s %s as %s\n", kind[p], q(name[p]), p))
				}
			}
		}
	}
	for i, sc := range m.Scenarios {
		title := sc.Name
		if sc.StoryID != "" {
			title += " (" + sc.StoryID + ")"
		}
		b.WriteString(fmt.Sprintf("\n== Сценарий %d: %s ==\n", i+1, CleanText(title)))
		for _, st := range sc.Steps {
			b.WriteString(fmt.Sprintf("%s -> %s: %s\n", st.From, st.To, CleanText(st.Label)))
		}
	}
	b.WriteString("@enduml")
	return b.String(), fmt.Sprintf("Ключевых сценариев: %d.", len(m.Scenarios))
}
