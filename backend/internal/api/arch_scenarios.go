package api

// Сценарии в модели архитектуры: ключевые сквозные истории как шаги между
// участниками модели (акторы, контейнеры, внешние системы), вызовы API — по
// операциям модели. Sequence рисуется из них кодом (renderSequence): все
// ключевые сценарии на одной схеме, участники и эндпоинты — только из модели.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"arcspace/backend/internal/ai"
)

// maxScenarios — сколько ключевых сценариев рисует Sequence.
const maxScenarios = 5

// ArchStep — шаг сценария.
type ArchStep struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Label       string `json:"label"`
	OperationID string `json:"operationId,omitempty"`
}

// ArchScenario — сквозной сценарий истории.
type ArchScenario struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	StoryID string     `json:"storyId,omitempty"`
	Steps   []ArchStep `json:"steps"`
}

// normalizeScenarios — участники и операции только из модели, у сценария
// не меньше двух шагов, не больше maxScenarios сценариев.
func (m *ArchModel) normalizeScenarios() {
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
	ops := map[string]ArchOperation{}
	for _, op := range m.Operations {
		ops[op.ID] = op
	}
	ids := map[string]bool{}
	var out []ArchScenario
	for _, sc := range m.Scenarios {
		var steps []ArchStep
		for _, st := range sc.Steps {
			st.From, st.To = canonID(st.From), canonID(st.To)
			if !known[st.From] || !known[st.To] || st.From == st.To {
				continue
			}
			st.Label = cleanText(st.Label)
			if st.OperationID = canonID(st.OperationID); st.OperationID != "" {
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
		sc.ID = canonID(sc.ID)
		if sc.ID == "" || ids[sc.ID] {
			sc.ID = fmt.Sprintf("scenario_%d", len(out)+1)
		}
		ids[sc.ID] = true
		sc.Name, sc.StoryID = cleanText(sc.Name), strings.TrimSpace(sc.StoryID)
		if sc.Name == "" {
			sc.Name = sc.ID
		}
		out = append(out, sc)
		if len(out) == maxScenarios {
			break
		}
	}
	m.Scenarios = out
}

func buildScenariosPrompt(m *ArchModel, stories []WBSStory, requirements string) string {
	var b strings.Builder
	b.WriteString("## Ключевые сценарии (Sequence) для модели архитектуры\n\n")
	b.WriteString("Участники (from/to — только эти id):\n")
	for _, a := range m.Actors {
		b.WriteString(fmt.Sprintf("- %s — актор «%s»\n", a.ID, a.Name))
	}
	for _, c := range m.Containers {
		b.WriteString(fmt.Sprintf("- %s — контейнер «%s» [%s, %s]\n", c.ID, c.Name, c.Kind, c.Tech))
	}
	for _, e := range m.Externals {
		b.WriteString(fmt.Sprintf("- %s — внешняя система «%s»\n", e.ID, e.Name))
	}
	b.WriteString("\nОперации API (вызов API в шаге — operationId из этого списка):\n")
	for _, op := range m.Operations {
		b.WriteString(fmt.Sprintf("- %s: %s %s — %s [%s] истории %s\n", op.ID, op.Method, op.Path, op.Summary, op.ContainerID, strings.Join(op.Stories, ", ")))
	}
	b.WriteString("\nИстории WBS:\n")
	for _, s := range stories {
		b.WriteString(fmt.Sprintf("- %s «%s»: %s\n", s.ID, s.Name, truncate(cleanText(s.Description+" "+s.AcceptanceCriteria), 200)))
	}
	b.WriteString("\n## Requirements (PRD)\n" + requirements + "\n\n")
	b.WriteString(fmt.Sprintf(`Выбери до %d ключевых сквозных сценариев — главные ценностные истории (не вход и не настройки), и опиши каждый шагами.
- Шаг — вызов от участника к участнику: от актора к UI, от UI к сервису (operationId), между сервисами, к хранилищу и внешней системе.
- Каждый вызов API — шаг с operationId; label — что происходит, по-русски.
- storyId — id истории сценария.

Return ONLY valid JSON without markdown fences:
{"scenarios": [{"id": "grade_homework", "name": "Проверка домашнего задания", "storyId": "ST-3",
  "steps": [{"from": "student", "to": "web", "label": "Сдаёт работу"}, {"from": "web", "to": "api", "label": "Отправка работы", "operationId": "submit_homework"}]}]}
`, maxScenarios))
	return b.String()
}

// ensureScenarios строит сценарии модели, если их нет (нужны операции).
func ensureScenarios(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, m *ArchModel, stories []WBSStory, requirements string) (bool, error) {
	if len(m.Scenarios) > 0 {
		return false, nil
	}
	prompt := buildScenariosPrompt(m, stories, requirements)
	var out struct {
		Scenarios []ArchScenario `json:"scenarios"`
	}
	for attempt := 0; ; attempt++ {
		actx := ctx
		if attempt > 0 {
			actx = WithFreshGeneration(ctx)
		}
		raw, err := callArchModelAI(actx, queue, router, prompt, "arch.scenarios")
		if err != nil {
			return false, err
		}
		out.Scenarios = nil
		if err = json.Unmarshal([]byte(cleanAIJSON(raw)), &out); err == nil {
			m.Scenarios = out.Scenarios
			m.normalizeScenarios()
			if len(m.Scenarios) > 0 {
				return true, nil
			}
		}
		if attempt > 0 {
			if err != nil {
				return false, fmt.Errorf("разбор сценариев: %w", err)
			}
			return false, fmt.Errorf("модель не вернула сценариев")
		}
	}
}

// renderSequence — все сценарии модели на одной схеме, разделами.
func renderSequence(m *ArchModel) (string, string) {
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
		case ckDB:
			kind[c.ID] = "database"
		case ckQueue, ckCache:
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
		b.WriteString(fmt.Sprintf("\n== Сценарий %d: %s ==\n", i+1, cleanText(title)))
		for _, st := range sc.Steps {
			b.WriteString(fmt.Sprintf("%s -> %s: %s\n", st.From, st.To, cleanText(st.Label)))
		}
	}
	b.WriteString("@enduml")
	return b.String(), fmt.Sprintf("Ключевых сценариев: %d.", len(m.Scenarios))
}
