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
		reqBlock = "Project context / Контекст проекта (используй в обосновании оценок: стек, интеграции, нефункциональные требования, ограничения):\n" + requirements + "\n\n"
	}
	contextBlock := ""
	if storiesContext != "" {
		contextBlock = `Based on the following user stories / На основе следующих user stories:
` + storiesContext + `

`
	}
	normsBlock := ""
	if normsContext != "" {
		normsBlock = `Norms catalog / Каталог нормативов (JSON: id, title, category, baseHours — часы полной разработки, scale — описание масштаба, scales — допустимые коэффициенты k с описанием):
` + normsContext + `

ESTIMATION BY NORMS / ОЦЕНКА ПО НОРМИРОВАНИЮ (обязательно):
- Для КАЖДОЙ задачи найди в каталоге норматив, который соответствует этой работе (та же тема и тот же характер работ). Если подходит — укажи его id в "normId".
- Выбери коэффициент масштаба "normScale": если у норматива есть "scales" — ТОЛЬКО одно из значений k (или 1, если объём совпадает с базовым); если "scales" нет — число от 0.25 до 4 по соотношению объёма задачи к нормативу. Часы считаются как baseHours × normScale — не придумывай часы в обход норматива.
- Если ни один норматив не подходит — "normId" пустая строка, "normScale" 0, а "estimatedHours" поставь экспертно (2-12). Такая задача уйдёт в риски на подтверждение — поэтому не притягивай неподходящий норматив.
- Обоснование выбора норматива и коэффициента — в полях обоснования (см. блок «ОБОСНОВАНИЕ ОЦЕНКИ» ниже).

`
	}
	return `## Tasks / Задачи

All text values in responses must be in Russian. Все текстовые значения — на русском языке. JSON keys in English.

` + reqBlock + contextBlock + normsBlock + `ОБОСНОВАНИЕ ОЦЕНКИ / ESTIMATE JUSTIFICATION (обязательно для КАЖДОЙ задачи):
Обоснование должно позволить архитектору проверить часы, не переспрашивая. Опирайся на конкретику ЭТОЙ задачи и её user story (сущности и поля, эндпоинты, экраны и формы, интеграции и внешние системы, бизнес-правила, граничные случаи, нефункциональные требования из контекста проекта) — а не на общие слова.
- "estimateRationale": вывод в 1-2 предложениях — чем определяется объём и (если есть) почему этот норматив и коэффициент.
- "estimateBreakdown": декомпозиция ПОЛНОЙ оценки на 2-6 работ [{"work": "что конкретно делается", "hours": число}]; сумма hours = estimatedHours (для задачи с нормативом — baseHours × normScale). Работы — реальные этапы этой задачи (проектирование/контракт, реализация, интеграция, миграции/данные, тесты, ревью и доводка), а не повтор названия задачи.
- "estimateDrivers": 1-4 фактора, отличающие задачу от базового объёма норматива или типичной задачи, с направлением: "+ …" увеличивает, "− …" уменьшает (например "+ 3 связанные сущности и вложения", "− без UI, только API").
- "estimateAssumptions": границы работ — что включено и что НЕ включено (например "включены unit-тесты и OpenAPI; не включены нагрузочные тесты и UI").
- "aiRationale": почему AI-разработка (вайбкодинг) быстрее и где она НЕ ускоряет (например "CRUD и тесты генерируются; интеграция с 1С и согласование контракта — вручную").
- "estimateConfidence": "high" | "medium" | "low" — "low", если требований не хватает или много неизвестных (тогда назови, чего не хватает, в estimateAssumptions).
Плохо: "Оценено экспертно", "Стандартная задача", "Средняя сложность" — без ссылки на содержание задачи.
Хорошо: "Ресурс «Заявка» с 3 связанными сущностями и вложениями до 10 МБ: CRUD + фильтрация + валидация файлов. Норматив «REST API ресурса» (16 ч) × 1.5 — на 50% больше базового из-за связей и вложений."

Break down each user story into **concrete development tasks** for a complete WBS.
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
- estimatedHours (number — часы полной разработки: для задачи с нормативом = baseHours × normScale, без норматива — экспертно 2-12)
- roleName (string, REQUIRED — роль исполнителя задачи. Use EXACTLY one of this list: "Бэкенд-разработчик", "Старший бэкенд-разработчик", "Фронтенд-разработчик", "Старший фронтенд-разработчик", "QA-инженер", "DevOps-инженер", "Аналитик", "Архитектор", "Старший архитектор", "Тим лид", "ML-инженер", "Дизайнер", "Продакт-менеджер". Старшие роли — только для сложных задач, требующих senior-уровня (архитектурные решения, критичные интеграции, сложная оптимизация). Каждая задача ОБЯЗАНА иметь roleName из этого списка — по нему считается стоимость и распределяются исполнители)
- acceptanceCriteria (string, Russian — конкретные критерии приёмки задачи: что должно быть сделано, чтобы задача считалась выполненной)
- constraints (string, Russian — ограничения, если есть: зависимости от других задач, технические требования и т.д., иначе пустая строка)
- storyId (string — ID of the parent story / ID родительской стори)
- epicId (string)
- normId (string — id норматива из каталога, на котором основана оценка, иначе пустая строка / id of the catalog norm the estimate is based on, otherwise empty string)
- normScale (number — коэффициент масштаба норматива; 0, если норматива нет)
- archRefs (array of strings — id элементов из реестра архитектуры, которые задача создаёт или меняет: контейнеры, таблицы, пути API, внешние системы; [] — только для организационных задач и если реестра нет)
- estimateRationale (string, Russian — вывод: чем определяется объём, выбор норматива и коэффициента)
- estimateBreakdown (array of {"work": string, "hours": number} — декомпозиция полной оценки, сумма = estimatedHours)
- estimateDrivers (array of strings — факторы "+ …" / "− …")
- estimateAssumptions (string — что включено и что не включено)
- aiRationale (string — что ускоряет AI-разработка и что остаётся ручным)
- estimateConfidence ("high" | "medium" | "low")

` + baseJSONInstruction(
		`"tasks": [{"name": "Разработать REST API для загрузки документов: POST /documents", "description": "Реализовать endpoint POST /documents для загрузки PDF-файлов с валидацией размера и типа", "estimatedHours": 6, "roleName": "Бэкенд-разработчик", "acceptanceCriteria": "POST /documents принимает multipart/form-data, валидирует размер ≤10MB, сохраняет файл в S3, возвращает 201 с ID документа", "constraints": "Зависит от: настройки S3-бакета, миграции таблицы documents", "storyId": "US-001", "epicId": "EPIC-001", "normId": "", "normScale": 0, "archRefs": ["document_api", "documents", "/documents"], "estimateRationale": "Подходящего норматива нет (в каталоге нет загрузки файлов в объектное хранилище): эндпоинт с потоковой загрузкой, проверкой типа и размера и сохранением в S3 — 6 ч.", "estimateBreakdown": [{"work": "Контракт POST /documents и модель метаданных", "hours": 1}, {"work": "Потоковая загрузка в S3 с проверкой типа и размера ≤10MB", "hours": 2.5}, {"work": "Обработка ошибок S3 и повторы", "hours": 1}, {"work": "Unit- и интеграционные тесты", "hours": 1.5}], "estimateDrivers": ["+ потоковая загрузка вместо буфера в памяти", "+ обработка ошибок внешнего хранилища"], "estimateAssumptions": "Включены валидация, сохранение и тесты; бакет и IAM-доступ уже настроены (DevOps), антивирусная проверка не входит.", "aiRationale": "Контроллер, валидация и тесты генерируются; настройка потоковой загрузки и ошибок S3 требует ручной проверки.", "estimateConfidence": "medium"}]`,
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
