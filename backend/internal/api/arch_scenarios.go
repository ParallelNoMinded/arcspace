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
			m.NormalizeScenarios()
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
