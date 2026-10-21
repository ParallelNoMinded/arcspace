package api

// Операции API в модели архитектуры: метод, путь, сервис-владелец, таблицы и
// истории WBS. LLM строит их один раз по модели и историям, а контракт
// OpenAPI рисуется из них кодом (renderAPISpec) — API больше не расходится с
// ER и историями и не меняется от перегенерации к перегенерации.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"arcspace/backend/internal/ai"
)

func buildOperationsPrompt(m *ArchModel, stories []WBSStory, requirements string) string {
	var b strings.Builder
	b.WriteString("## Операции API для модели архитектуры\n\n")
	b.WriteString("Сервисы (владелец операции — один из них, id 1-в-1):\n")
	for _, c := range m.Containers {
		if c.Kind == ckService || c.Kind == ckUI {
			b.WriteString(fmt.Sprintf("- %s «%s» [%s] — %s\n", c.ID, c.Name, c.Tech, c.Description))
		}
	}
	b.WriteString("\nТаблицы (ресурсы и тела запросов — из них, id 1-в-1):\n")
	for _, t := range m.Tables {
		var fs []string
		for _, f := range t.Fields {
			fs = append(fs, f.Name)
		}
		b.WriteString(fmt.Sprintf("- %s «%s»: %s\n", t.ID, t.Name, strings.Join(fs, ", ")))
	}
	b.WriteString("\nИстории WBS (id 1-в-1 в stories):\n")
	for _, s := range stories {
		b.WriteString(fmt.Sprintf("- %s «%s»: %s\n", s.ID, s.Name, truncate(cleanText(s.Description+" "+s.AcceptanceCriteria), 300)))
	}
	b.WriteString("\n## Requirements (PRD)\n" + requirements + "\n\n")
	b.WriteString(`Составь операции REST API системы.
- Каждая история, которую пользователь выполняет через систему, реализуется хотя бы одной операцией; в stories — id историй операции.
- Пути — ресурсы во множественном числе латиницей, параметры в {}: /applications/{id}/approve. Бизнес-действия — отдельные операции (approve, export, upload), не только CRUD.
- containerId — сервис, который реализует операцию; tables — таблицы, которые операция читает или меняет.
- Аутентификация и прочие операции — только если они есть в PRD или паспорте выше.

Return ONLY valid JSON without markdown fences:
{"operations": [{"id": "approve_grade", "method": "POST", "path": "/grades/{id}/approve", "summary": "Утвердить оценку", "containerId": "api", "tables": ["grades"], "stories": ["ST-3"]}]}
`)
	return b.String()
}

// ensureOperations строит операции модели, если их нет. stories — истории
// WBS проекта.
func ensureOperations(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, m *ArchModel, stories []WBSStory, requirements string) (bool, error) {
	if len(m.Operations) > 0 {
		return false, nil
	}
	prompt := buildOperationsPrompt(m, stories, requirements)
	var out struct {
		Operations []ArchOperation `json:"operations"`
	}
	for attempt := 0; ; attempt++ {
		actx := ctx
		if attempt > 0 {
			actx = WithFreshGeneration(ctx)
		}
		raw, err := callArchModelAI(actx, queue, router, prompt, "arch.operations")
		if err != nil {
			return false, err
		}
		out.Operations = nil
		if err = json.Unmarshal([]byte(cleanAIJSON(raw)), &out); err == nil {
			m.Operations = out.Operations
			m.NormalizeOperations()
			if len(m.Operations) > 0 {
				return true, nil
			}
		}
		if attempt > 0 {
			if err != nil {
				return false, fmt.Errorf("разбор операций API: %w", err)
			}
			return false, fmt.Errorf("модель не вернула операций API")
		}
	}
}
