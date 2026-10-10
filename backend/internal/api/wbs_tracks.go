package api

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Треки задач WBS (ADR-029): у полной разработки и у AI-разработки (вайбкодинг)
// свои наборы задач под общими фазами, эпиками и историями. Задача AI-трека
// помечена Track = "ai", её EstimatedHours — часы AI-разработки. Задачи без
// Track — полная разработка (в том числе все задачи до появления треков; у них
// AI-оценка в AIHours и используется, пока AI-трек не сгенерирован).

const (
	TrackFull = "full"
	TrackAI   = "ai"
	TrackBoth = "both"
)

// normalizeTrack приводит запрос генерации к full | ai | both (пусто — full,
// как раньше генерировалась полная разработка).
func normalizeTrack(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case TrackAI:
		return TrackAI
	case TrackBoth:
		return TrackBoth
	default:
		return TrackFull
	}
}

func isAITask(t WBSTask) bool { return t.Track == TrackAI }

// taskTrack — трек задачи (full | ai).
func taskTrack(t WBSTask) string {
	if isAITask(t) {
		return TrackAI
	}
	return TrackFull
}

func hasAITrack(tasks []WBSTask) bool {
	for _, t := range tasks {
		if isAITask(t) {
			return true
		}
	}
	return false
}

// tasksOfTrack — задачи одного трека.
func tasksOfTrack(tasks []WBSTask, track string) []WBSTask {
	out := make([]WBSTask, 0, len(tasks))
	for _, t := range tasks {
		if taskTrack(t) == track {
			out = append(out, t)
		}
	}
	return out
}

// taskIDPrefix — префикс id задач трека: id уникальны в проекте для обоих треков.
func taskIDPrefix(track string) string {
	if track == TrackAI {
		return "AIT"
	}
	return "TSK"
}

// replaceTrackTasks заменяет задачи указанных треков новыми, задачи остальных
// треков сохраняет. Возвращает итоговый список и id удалённых задач.
func replaceTrackTasks(existing []WBSTask, generated map[string][]WBSTask) ([]WBSTask, map[string]bool) {
	removed := make(map[string]bool)
	out := make([]WBSTask, 0, len(existing))
	for _, t := range existing {
		if _, replaced := generated[taskTrack(t)]; replaced {
			removed[t.ID] = true
			continue
		}
		out = append(out, t)
	}
	tracks := make([]string, 0, len(generated))
	for tr := range generated {
		tracks = append(tracks, tr)
	}
	sort.Strings(tracks) // full, затем ai — стабильный порядок
	for _, tr := range tracks {
		out = append(out, generated[tr]...)
	}
	return out, removed
}

// dropRisksOfTasks убирает риски уровня задачи, привязанные к удалённым
// задачам: новые задачи получают те же id, и старый риск иначе «прилип» бы
// к чужой задаче.
func dropRisksOfTasks(risks []WBSRisk, removed map[string]bool) []WBSRisk {
	if len(removed) == 0 {
		return risks
	}
	out := risks[:0:0]
	for _, r := range risks {
		if r.TaskID != "" && removed[r.TaskID] {
			continue
		}
		out = append(out, r)
	}
	return out
}

// tasksForTotals — задачи, по которым считаются итоги отчётов (GitLab, проверка
// консистентности): полная разработка.
func tasksForTotals(tasks []WBSTask) []WBSTask {
	return tasksOfTrack(tasks, TrackFull)
}

// withoutAITasksJSON — то же для сырого JSON wbsTasks (проверка консистентности).
func withoutAITasksJSON(raw json.RawMessage) json.RawMessage {
	var tasks []map[string]any
	if err := json.Unmarshal(raw, &tasks); err != nil {
		return raw
	}
	out := tasks[:0]
	for _, t := range tasks {
		if tr, _ := t["track"].(string); tr == TrackAI {
			continue
		}
		out = append(out, t)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return raw
	}
	return b
}

// ─── AI-трек: промпт и оценки ────────────────────────────────────────────────

type normCatalogAIPromptEntry struct {
	ID       string                 `json:"id"`
	Title    string                 `json:"title"`
	Category string                 `json:"category,omitempty"`
	AIHours  float64                `json:"aiHours"`
	Scale    string                 `json:"scale,omitempty"`
	Scales   []normScalePromptEntry `json:"scales,omitempty"`
}

// buildNormsCatalogContextAI — каталог для AI-трека: вместо baseHours — часы
// AI-разработки норматива (vibecodingHours, иначе baseHours × коэффициент).
func buildNormsCatalogContextAI(idx normIndex) string {
	if len(idx) == 0 {
		return ""
	}
	ids := make([]string, 0, len(idx))
	for id := range idx {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	entries := make([]normCatalogAIPromptEntry, 0, len(ids))
	for _, id := range ids {
		t := idx[id]
		e := normCatalogAIPromptEntry{ID: t.ID, Title: t.Title, Category: t.Category, AIHours: roundHours(normAIHours(t.VibecodingHours, t.BaseHours)), Scale: t.ScaleDescription}
		for _, c := range t.ScalingCoefficients {
			e.Scales = append(e.Scales, normScalePromptEntry{K: c.Multiplier, Description: c.Description})
		}
		entries = append(entries, e)
	}
	b, err := json.Marshal(entries)
	if err != nil {
		return ""
	}
	return string(b)
}

// normAIHours — часы AI-разработки норматива.
func normAIHours(vibecoding, base float64) float64 {
	if vibecoding > 0 {
		return vibecoding
	}
	return base * VibecodingCoefficient
}

// buildAITasksPromptWithNorms — промпт декомпозиции истории для AI-разработки:
// работы, которые ИИ-ассистент делает целиком, укрупняются, а ручные
// (интеграции, согласования, ревью, отладка на окружениях) — остаются отдельными.
func buildAITasksPromptWithNorms(requirements, storiesContext, normsContext string) string {
	reqBlock := ""
	if requirements != "" {
		reqBlock = "Project context / Контекст проекта (используй в обосновании оценок: стек, интеграции, нефункциональные требования, ограничения):\n" + requirements + "\n\n"
	}
	contextBlock := ""
	if storiesContext != "" {
		contextBlock = "Based on the following user stories / На основе следующих user stories:\n" + storiesContext + "\n\n"
	}
	normsBlock := ""
	if normsContext != "" {
		normsBlock = `Norms catalog / Каталог нормативов (JSON: id, title, category, aiHours — часы AI-разработки по нормативу, scale — описание масштаба, scales — допустимые коэффициенты k):
` + normsContext + `

ESTIMATION BY NORMS / ОЦЕНКА ПО НОРМИРОВАНИЮ (обязательно):
- Для КАЖДОЙ задачи найди норматив той же темы и характера работ и укажи его id в "normId".
- "normScale": если у норматива есть "scales" — ТОЛЬКО одно из значений k (или 1); иначе число от 0.25 до 4 по соотношению объёма задачи к нормативу. Часы AI-разработки = aiHours × normScale.
- Если ни один норматив не подходит — "normId" пустая строка, "normScale" 0, "estimatedHours" экспертно (0.5-6). Такая задача уйдёт в риски на подтверждение.

`
	}
	return `## Tasks / Задачи — AI-разработка (вайбкодинг)

All text values in responses must be in Russian. Все текстовые значения — на русском языке. JSON keys in English.

Команда разрабатывает с ИИ-ассистентами (генерация кода, тестов, миграций, документации по описанию). Декомпозируй истории под ТАКОЙ процесс, а не под ручную разработку:
- Укрупняй работы, которые ИИ делает целиком по одному описанию: CRUD-слой, DTO и валидация, миграции, юнит-тесты, OpenAPI, типовые формы и экраны — это одна задача «сгенерировать и проверить», а не пять.
- Отдельными задачами оставляй то, что ИИ не ускоряет: интеграции с внешними системами и их отладку, согласование контрактов, нетиповую бизнес-логику, настройку окружений и CI/CD, нагрузочное и интеграционное тестирование, ревью и доводку сгенерированного кода, безопасность.
- В каждой истории должна быть явная работа по ревью и проверке сгенерированного (отдельной задачей или в составе задачи).
- 1-4 задачи на историю (меньше, чем при ручной разработке); ни одна история не остаётся без задач.

` + reqBlock + contextBlock + normsBlock + `ОБОСНОВАНИЕ ОЦЕНКИ (обязательно для КАЖДОЙ задачи), опирайся на конкретику задачи и истории:
- "estimateRationale": 1-2 предложения — чем определяется объём AI-разработки, норматив и коэффициент.
- "estimateBreakdown": 1-5 работ [{"work": "...", "hours": число}], сумма = estimatedHours (генерация, ревью, ручная доработка, проверка).
- "estimateDrivers": 1-4 фактора "+ …" / "− …".
- "estimateAssumptions": что включено и что НЕ включено.
- "aiRationale": что именно делает ИИ-ассистент, а что остаётся ручным.
- "estimateConfidence": "high" | "medium" | "low".

For each task / Для каждой задачи:
- name (string, min 15 chars, Russian — ЧТО сделать, например «Сгенерировать CRUD заявок: API, валидация, миграции, тесты»)
- description (string, Russian, 1-2 предложения)
- estimatedHours (number — часы AI-разработки: с нормативом = aiHours × normScale, без норматива — экспертно 0.5-6)
- roleName (string, REQUIRED — EXACTLY one of: "Бэкенд-разработчик", "Старший бэкенд-разработчик", "Фронтенд-разработчик", "Старший фронтенд-разработчик", "QA-инженер", "DevOps-инженер", "Аналитик", "Архитектор", "Старший архитектор", "Тим лид", "ML-инженер", "Дизайнер", "Продакт-менеджер")
- acceptanceCriteria (string, Russian)
- constraints (string, Russian, иначе пустая строка)
- storyId (string — ID родительской стори)
- epicId (string)
- normId (string — id норматива или пустая строка)
- normScale (number — 0, если норматива нет)
- archRefs (array of strings — id элементов реестра архитектуры, которые задача создаёт или меняет; [] — организационные задачи или реестра нет)
- estimateRationale, estimateBreakdown, estimateDrivers, estimateAssumptions, aiRationale, estimateConfidence — см. выше

` + baseJSONInstruction(
		`"tasks": [{"name": "Сгенерировать CRUD заявок: REST API, валидация, миграция, юнит-тесты", "description": "Сгенерировать ИИ-ассистентом слой заявок по контракту и проверить результат", "estimatedHours": 3, "roleName": "Бэкенд-разработчик", "acceptanceCriteria": "CRUD /requests проходит тесты, миграция применяется, OpenAPI актуален", "constraints": "", "storyId": "US-001", "epicId": "EPIC-001", "normId": "", "normScale": 0, "archRefs": ["request_api", "requests", "/requests"], "estimateRationale": "Типовой ресурс: код, миграция и тесты генерируются по описанию; основное время — ревью и проверка граничных случаев.", "estimateBreakdown": [{"work": "Описание контракта и генерация кода", "hours": 1}, {"work": "Ревью и доработка сгенерированного", "hours": 1.5}, {"work": "Прогон тестов и правки", "hours": 0.5}], "estimateDrivers": ["− типовой CRUD без интеграций"], "estimateAssumptions": "Включены API, миграция и тесты; интеграция с 1С — отдельной задачей.", "aiRationale": "ИИ генерирует контроллер, валидацию, миграцию и тесты; ревью и граничные случаи — вручную.", "estimateConfidence": "medium"}]`,
	)
}

// buildTasksPromptForTrack — промпт генерации задач нужного трека.
func buildTasksPromptForTrack(track, requirements, storiesContext, normsContext string) string {
	if track == TrackAI {
		return buildAITasksPromptWithNorms(requirements, storiesContext, normsContext)
	}
	return buildTasksPromptWithNorms(requirements, storiesContext, normsContext)
}

// applyNormEstimatesAI — оценки задач AI-трека: с нормативом EstimatedHours =
// часы AI-разработки норматива × k; без норматива — оценка модели и риск
// на подтверждение. AIHours = EstimatedHours (это и есть AI-оценка задачи).
func applyNormEstimatesAI(tasks []WBSTask, idx normIndex) []WBSTask {
	for i := range tasks {
		t := &tasks[i]
		t.Track = TrackAI
		norm, ok := idx[t.NormID]
		if ok && norm.BaseHours > 0 {
			k := snapNormScale(t.NormScale, norm)
			t.NormScale = k
			t.NormTitle = norm.Title
			t.EstimatedHours = roundHours(normAIHours(norm.VibecodingHours, norm.BaseHours) * k)
			if t.EstimatedHours <= 0 {
				t.EstimatedHours = 0.5
			}
			t.AIHours = t.EstimatedHours
			if t.NormRisk == NormRiskPending {
				t.NormRisk = ""
			}
			if strings.TrimSpace(t.EstimateRationale) == "" {
				t.EstimateRationale = fmt.Sprintf("AI-разработка по нормативу «%s» (%s) с коэффициентом %s.", norm.Title, norm.ID, formatScale(k))
			}
			fitBreakdown(t.EstimateDetails, t.EstimatedHours)
			continue
		}
		t.NormID, t.NormTitle, t.NormScale = "", "", 0
		if t.EstimatedHours <= 0 {
			t.EstimatedHours = 0.5
		}
		t.EstimatedHours = roundHours(t.EstimatedHours)
		t.AIHours = t.EstimatedHours
		if t.NormRisk != NormRiskConfirmed {
			t.NormRisk = NormRiskPending
		}
		if strings.TrimSpace(t.EstimateRationale) == "" {
			t.EstimateRationale = "Подходящего норматива в каталоге нет — экспертная оценка AI-разработки, требует подтверждения во вкладке «Риски»."
		}
		fitBreakdown(t.EstimateDetails, t.EstimatedHours)
	}
	return tasks
}

// applyTrackEstimates — оценки по нормированию для задач трека.
func applyTrackEstimates(track string, tasks []WBSTask, idx normIndex) []WBSTask {
	if track == TrackAI {
		return applyNormEstimatesAI(tasks, idx)
	}
	for i := range tasks {
		tasks[i].Track = ""
	}
	return applyNormEstimates(tasks, idx)
}
