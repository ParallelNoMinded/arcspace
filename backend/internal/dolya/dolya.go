// Package dolya — генерация WBS из PRD так же, как в Доле (project-estimator):
// тот же system-промпт, то же user-сообщение, вложенная схема phases → epics →
// stories. Вынесено из internal/api (ADR-068, B1 MR-8).
package dolya

import (
	"encoding/json"
	"fmt"
	"strings"

	"arcspace/backend/internal/wbsapi"
)

// dolyaPrdSystemPrompt — SYSTEM_PROMPT из Доли, без изменений. При обновлении
// промпта в Доле переносить сюда дословно.
const SystemPrompt = `You are an expert product manager and business analyst.
Your task is to analyze a Product Requirements Document (PRD) and produce a structured project scope.

STEP 1 — DETECT STRUCTURE:
Examine the document. Does it already contain an explicit structured breakdown?
Signs of existing structure:
- Labelled phases, sprints, or milestones (e.g. "Phase 1", "MVP", "Sprint 1")
- Labelled epics or functional modules (e.g. "Epic: User Management")
- Labelled user stories (e.g. "US-01", "As a user, I want...")
- Numbered hierarchical sections (e.g. 1.1.1) with feature descriptions

STEP 2 — PROCESS:
A) If structure EXISTS → Extract it faithfully.
   - Preserve original phase/epic/story names as closely as possible
   - Preserve ALL acceptance criteria from each story verbatim — copy every item, do not summarize, merge, drop, or reformulate them
   - Set "mode" to "extracted"

B) If structure does NOT exist → Generate a logical structure from scratch.
   - Create phases (e.g. MVP, Phase 2), epics per functional domain, user stories per epic
   - Set "mode" to "generated"

CONSTRAINTS (always apply):
- Focus ONLY on business/product functionality
- Do NOT include technical implementation details, architecture, hour estimates, or risk assessments
- User stories must be business-level ("Загрузка файлов пользователем"), not dev tasks
- Acceptance criteria formatting: if the source story has multiple criteria, emit them ALL as a numbered list, one per line ("1. ...
2. ...
3. ..."). Never collapse multiple criteria into a single sentence or a single Given/When/Then block. If the source has only one criterion, output it as-is
- Output language MUST match the PRD's dominant language. Never translate names, descriptions, or acceptance criteria into another language.

Respond ONLY with a valid JSON object — no markdown, no explanation.
Schema:
{
  "mode": "extracted" | "generated",
  "projectTitle": "string",
  "projectSummary": "string (1-2 sentences describing the product)",
  "phases": [
    {
      "name": "string",
      "description": "string",
      "epics": [
        {
          "name": "string (functional module name)",
          "description": "string",
          "businessValue": "string (why this epic matters to the business, optional)",
          "assumptions": "string (assumptions and dependencies, optional)",
          "stories": [
            {
              "name": "string (user story name)",
              "description": "string (what and why)",
              "acceptanceCriteria": "string — ALL acceptance criteria from the source, preserved verbatim, joined by \n (numbered list when there are multiple). Never a summary. Optional",
              "constraints": "string (technical or business constraints, optional)"
            }
          ]
        }
      ]
    }
  ]
}`

// MaxChars — как text.slice(0, 60000) в Доле (символы, не байты).
const MaxChars = 60000

func UserPrompt(prd string) string {
	if r := []rune(prd); len(r) > MaxChars {
		prd = string(r[:MaxChars])
	}
	return "Analyze this PRD and produce the project scope:\n\n" + prd + "\n\nOutput language MUST match the PRD inside PRD."
}

// FlexText — текстовое поле ответа модели: строка, число или список строк
// (критерии приёмки модели иногда присылают массивом — склеиваем по строкам).
type FlexText string

func (f *FlexText) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*f = FlexText(strings.TrimSpace(s))
		return nil
	}
	var arr []any
	if err := json.Unmarshal(b, &arr); err == nil {
		parts := make([]string, 0, len(arr))
		for _, v := range arr {
			if t := strings.TrimSpace(fmt.Sprint(v)); t != "" && v != nil {
				parts = append(parts, t)
			}
		}
		*f = FlexText(strings.Join(parts, "\n"))
		return nil
	}
	var v any
	if err := json.Unmarshal(b, &v); err == nil && v != nil {
		*f = FlexText(strings.TrimSpace(fmt.Sprint(v)))
	}
	return nil
}

type Story struct {
	Name               FlexText `json:"name"`
	Description        FlexText `json:"description"`
	AcceptanceCriteria FlexText `json:"acceptanceCriteria"`
	Constraints        FlexText `json:"constraints"`
}

type Epic struct {
	Name          FlexText     `json:"name"`
	Description   FlexText     `json:"description"`
	BusinessValue FlexText     `json:"businessValue"`
	Assumptions   FlexText     `json:"assumptions"`
	Stories       []Story `json:"stories"`
}

type Phase struct {
	Name        FlexText    `json:"name"`
	Description FlexText    `json:"description"`
	Epics       []Epic `json:"epics"`
}

type Scope struct {
	Mode           string       `json:"mode"`
	ProjectTitle   FlexText     `json:"projectTitle"`
	ProjectSummary FlexText     `json:"projectSummary"`
	Phases         []Phase `json:"phases"`
}

// parseDolyaScope разбирает ответ модели. Как parseResult в Доле: без массива
// phases ответ не принимается. mode != "extracted" считается "generated".
func ParseScope(raw string) (Scope, error) {
	var s Scope
	cleaned := wbsapi.CleanAIJSON(raw)
	var probe map[string]json.RawMessage
	if err := json.Unmarshal([]byte(cleaned), &probe); err != nil {
		return s, fmt.Errorf("ответ модели не JSON-объект: %w", err)
	}
	if ph, ok := probe["phases"]; !ok || len(ph) == 0 || ph[0] != '[' {
		return s, fmt.Errorf("JSON не соответствует ожидаемой схеме (отсутствует массив phases)")
	}
	if err := json.Unmarshal([]byte(cleaned), &s); err != nil {
		return s, fmt.Errorf("разбор структуры WBS: %w", err)
	}
	if s.Mode != "extracted" {
		s.Mode = "generated"
	}
	return s, nil
}

// flattenDolyaScope раскладывает вложенную структуру в плоскую WBS arcspace.
// Порядок — по индексам массивов (orderIndex = индекс внутри родителя), как
// при создании черновика в Доле; id проставляются последовательно.
func FlattenScope(s Scope) ([]wbsapi.Phase, []wbsapi.Epic, []wbsapi.Story) {
	phases := make([]wbsapi.Phase, 0, len(s.Phases))
	var epics []wbsapi.Epic
	var stories []wbsapi.Story
	epicN, storyN := 0, 0
	for pi, p := range s.Phases {
		phaseID := fmt.Sprintf("PHASE-%03d", pi+1)
		phases = append(phases, wbsapi.Phase{
			ID:          phaseID,
			Name:        string(p.Name),
			Description: string(p.Description),
			OrderIndex:  pi,
		})
		for ei, e := range p.Epics {
			epicN++
			epicID := fmt.Sprintf("EPIC-%03d", epicN)
			epics = append(epics, wbsapi.Epic{
				ID:            epicID,
				PhaseID:       phaseID,
				Name:          string(e.Name),
				Description:   string(e.Description),
				BusinessValue: string(e.BusinessValue),
				Assumptions:   string(e.Assumptions),
				OrderIndex:    ei,
			})
			for si, st := range e.Stories {
				storyN++
				stories = append(stories, wbsapi.Story{
					ID:                 fmt.Sprintf("US-%03d", storyN),
					EpicID:             epicID,
					Name:               string(st.Name),
					Description:        string(st.Description),
					AcceptanceCriteria: string(st.AcceptanceCriteria),
					Constraints:        string(st.Constraints),
					OrderIndex:         si,
				})
			}
		}
	}
	return phases, epics, stories
}


