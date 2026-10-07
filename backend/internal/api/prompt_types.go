package api

import "fmt"

type PromptType string

const (
	PTC1Context    PromptType = "c1"
	PTC2Containers PromptType = "c2"
	PTC3Components PromptType = "c3"
	PTDeploy       PromptType = "deploy"
	PTSequence     PromptType = "sequence"
	PTER           PromptType = "er"
	PTAPIMap       PromptType = "api"
	PTWbsStories    PromptType = "wbsstories"
	PTTasks         PromptType = "tasks"
	PTOther        PromptType = "other"
)

type PromptInput struct {
	Type         PromptType
	Requirements string
	Context      string
	MaxTokens    int
}

func BuildPrompt(t PromptType, requirements, context string) string {
	switch t {
	case PTC1Context, PTC2Containers, PTC3Components, PTDeploy, PTSequence, PTER, PTAPIMap:
		return C4PromptForType(t, requirements, context)
	case PTWbsStories:
		return buildWbsStoriesPrompt(context)
	case PTTasks:
		return buildTasksPrompt(requirements, context)
	case PTOther:
		return buildOtherPrompt(requirements)
	default:
		return C4PromptForType(PTC2Containers, requirements, context)
	}
}

func baseRequirementsBlock(s string) string {
	return fmt.Sprintf(`User requirements: "%s"`, s)
}

func baseJSONInstruction(fields ...string) string {
	out := "Return ONLY valid JSON without markdown fences or explanations:\n{"
	for i, f := range fields {
		if i > 0 {
			out += ","
		}
		out += "\n  " + f
	}
	out += "\n}"
	return out
}

// WBS Extract: phases, epics, stories from PRD document
// WBS Stories: generate stories for already-known epics when the analysis found
// epics but no stories.
func buildWbsStoriesPrompt(epicsJSON string) string {
	return `## User Stories for Existing Epics / Генерация сторей для готовых эпиков

All text values in responses must be in Russian. Все текстовые значения — на русском языке. JSON keys in English.

Given the following epics, generate concrete user stories for EACH of them.
Даны следующие эпики — сгенерируй конкретные user story для КАЖДОГО из них.

Epics / Эпики:
` + epicsJSON + `

Requirements for stories / Требования к сторям:
- Min 3 stories per epic / минимум 3 стори на каждый эпик
- Each story MUST reference its epic via "epicId" equal to the epic's id from the list above / поле "epicId" каждой стори обязано совпадать с id одного из эпиков выше
- id: US-101, US-102, ... (unique, sequential)
- name: короткий заголовок фичи на русском
- description: "Как <роль>, я хочу <цель>, чтобы <выгода>"
- acceptanceCriteria: конкретные проверяемые критерии
- constraints: ограничения или зависимости (может быть пустой строкой)
- complexityLabel: XS|S|M|L|XL
- orderIndex: порядковый номер внутри эпика, начиная с 0

` + baseJSONInstruction(
		`"stories": [{"id": "US-101", "epicId": "EPIC-001", "name": "Загрузка документа", "description": "Как оператор, я хочу загрузить PDF-документ через API, чтобы система присвоила ему уникальный идентификатор", "acceptanceCriteria": "1. Endpoint POST /documents. 2. Валидация формата PDF, размер ≤10MB.", "constraints": "", "complexityLabel": "M", "orderIndex": 0}]`,
	) + `

Return only the stories array. All text values in Russian.`
}

// Tasks: tasks with norms + WBS
func buildTasksPrompt(requirements, storiesContext string) string {
	return buildTasksPromptWithNorms(requirements, storiesContext, "")
}

// buildTasksPromptWithNorms — buildTasksPrompt + компактный список нормативов
// (каталог), чтобы ИИ мог пометить задачи, реализующие норматив, полем normId.
func buildTasksPromptWithNorms(requirements, storiesContext, normsContext string) string {
	reqBlock := ""
	if requirements != "" {
		reqBlock = baseRequirementsBlock(requirements) + "\n\n"
	}
	contextBlock := ""
	if storiesContext != "" {
		contextBlock = `Based on the following user stories / На основе следующих user stories:
` + storiesContext + `

`
	}
	normsBlock := ""
	if normsContext != "" {
		normsBlock = `Available norms from the catalog / Доступные нормативы из каталога (JSON: id, title, baseHours):
` + normsContext + `

If a task directly implements one of these norms (same subject, same scope), set "normId" to the norm's id. Otherwise set "normId" to an empty string.
Если задача напрямую реализует один из этих нормативов (та же тема, тот же объём работ) — укажи его id в поле "normId". Иначе — пустая строка.

`
	}
	return `## Tasks / Задачи

All text values in responses must be in Russian. Все текстовые значения — на русском языке. JSON keys in English.

` + reqBlock + contextBlock + normsBlock + `Break down each user story into **concrete development tasks** for a complete WBS.
Разбей каждую user story на **конкретные задачи для разработчика**.

Each user story MUST get at least 3 specific, actionable tasks (3-5). No story should be left without tasks. This is a hard requirement — every single story must have tasks.
Каждая user story ОБЯЗАНА получить минимум 3 конкретные задачи. Ни одна стори не должна остаться без задач. Критическое требование: каждая стори получает минимум 3 задачи.

Task name must clearly describe WHAT to build (feature, component, endpoint, logic) — not "Уточнить" or "Реализовать".
Название задачи должно описывать ЧТО именно сделать — не "Уточнить" и не "Реализовать".

Examples of good task names / Примеры хороших названий:
- "Разработать REST API для загрузки документов: POST /documents"
- "Реализовать бизнес-логику валидации PDF-файлов (размер ≤10MB, структура)"
- "Настроить CI/CD пайплайн: сборка, линтер, тесты, деплой в staging"
- "Спроектировать и создать таблицу documents в PostgreSQL (миграция)"
- "Реализовать JWT-аутентификацию: логин, рефреш, logout"
- "Написать юнит-тесты для сервиса загрузки документов"
- "Добавить OpenAPI-спецификацию для всех endpoints"
- "Реализовать фоновый воркер для обработки очереди документов"

For each task / Для каждой задачи:
- name (string, min 15 chars, Russian / на русском)
- description (string, Russian, 1-2 предложения — что делает задача и что ожидается на выходе)
- estimatedHours (number, 2-12)
- roleName (string, REQUIRED — роль исполнителя задачи. Use EXACTLY one of this list: "Бэкенд-разработчик", "Старший бэкенд-разработчик", "Фронтенд-разработчик", "Старший фронтенд-разработчик", "QA-инженер", "DevOps-инженер", "Аналитик", "Архитектор", "Старший архитектор", "Тим лид", "ML-инженер", "Дизайнер", "Продакт-менеджер". Старшие роли — только для сложных задач, требующих senior-уровня (архитектурные решения, критичные интеграции, сложная оптимизация). Каждая задача ОБЯЗАНА иметь roleName из этого списка — по нему считается стоимость и распределяются исполнители)
- acceptanceCriteria (string, Russian — конкретные критерии приёмки задачи: что должно быть сделано, чтобы задача считалась выполненной)
- constraints (string, Russian — ограничения, если есть: зависимости от других задач, технические требования и т.д., иначе пустая строка)
- storyId (string — ID of the parent story / ID родительской стори)
- epicId (string)
- normId (string — id норматива из каталога, если задача напрямую реализует норматив, иначе пустая строка / id of the norm from the catalog if the task directly implements it, otherwise empty string)

` + baseJSONInstruction(
		`"tasks": [{"name": "Разработать REST API для загрузки документов: POST /documents", "description": "Реализовать endpoint POST /documents для загрузки PDF-файлов с валидацией размера и типа", "estimatedHours": 6, "roleName": "Бэкенд-разработчик", "acceptanceCriteria": "POST /documents принимает multipart/form-data, валидирует размер ≤10MB, сохраняет файл в S3, возвращает 201 с ID документа", "constraints": "Зависит от: настройки S3-бакета, миграции таблицы documents", "storyId": "US-001", "epicId": "EPIC-001", "normId": ""}]`,
	) + `

REMINDER / НАПОМИНАНИЕ: Each story gets 3-5 tasks — every story must have tasks. All text in Russian / все тексты на русском.

OUTPUT FORMAT / ФОРМАТ ОТВЕТА: Respond with ONLY a single valid JSON object — no explanations, no markdown fences, no commentary before or after. Если не можешь выполнить — всё равно верни валидный JSON с массивом "tasks".`
}

// Other: slides, risks, BDD, recipes
func buildOtherPrompt(requirements string) string {
	return `## Other

` + baseRequirementsBlock(requirements) + `

Analyze the requirements thoroughly and produce the following artifacts:

1. **Presentation slides** (5 slides) for an architecture review meeting:
   - Slide 1: Business context and goals
   - Slide 2: System architecture overview (key components)
   - Slide 3: Technology stack and key decisions
   - Slide 4: Security and compliance considerations
   - Slide 5: Implementation roadmap

2. **Risks** — identify specific technologies, approaches, or gaps from the requirements that are:
   - Not commonly used in the described context
   - Missing security or compliance coverage
   - Potential performance or scalability bottlenecks
   Each risk must reference a concrete requirement.

3. **Implementation recipe** — detailed step-by-step build order:
   - Step 1: Foundation (infra, auth, data model)
   - Step 2: Core business logic
   - Step 3: Integration layer
   - Step 4: Testing and observability
   - Step 5: Deployment and CI/CD

4. **BDD scenario** — one complete end-to-end scenario covering the main user journey

` + baseJSONInstruction(
		`"presentationSlides": [{"title": "Слайд", "points": ["пункт1"]}]`,
		`"risks": [{"id": "RISK-001", "title": "Технология", "description": "Описание риска", "source": "Требование", "status": "pending"}]`,
		`"unrecognizedTech": ["Tech1"]`,
		`"recipeSteps": ["Шаг 1: ..."]`,
		`"bddScenario": "Scenario: ..."`,
	) + `

Rules:
- Risks: array of objects, each with id (RISK-NNN), title, description, source, status
- Source must reference the specific requirement text
- Slides: exactly 5 slides, each with 2-4 concrete points about this project
- Recipe: 5-7 specific, actionable steps with technologies mentioned`
}
