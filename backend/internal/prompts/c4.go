package prompts

import (
	"regexp"
	"strconv"
	"strings"
)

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



// RegistryHeader — заголовок реестра архитектуры для промптов схем.
const RegistryHeader = `## Реестр архитектуры (ОБЯЗАТЕЛЕН)
Элементы ниже уже есть на других схемах проекта. Для них используй ТОЛЬКО эти id — 1-в-1, без переименований,
и те же названия и технологии. Новые элементы — только там, где это прямо разрешено правилами схемы.
`

// BaseJSONInstruction — инструкция «верни только JSON» с полями.
func BaseJSONInstruction(fields ...string) string {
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

// C4PlantUMLGuide — единый справочник PlantUML C4-синтаксиса для всех типов.
const C4PlantUMLGuide = `
## PlantUML C4 — строгий синтаксис (нарушение → брак)
Каждый файл начинается с @startuml и заканчивается @enduml.
C4-библиотека подключается через !include <C4/C4_...>.

### Открытие
  @startuml
  !include <C4/C4_Context>    (для C1)
  !include <C4/C4_Container>  (для C2)
  !include <C4/C4_Component>  (для C3)
  !include <C4/C4_Deployment> (для Deploy)
  ' !include <C4/C4_Sequence> — НЕ ИСПОЛЬЗУЕТСЯ (нативный PlantUML sequence)
  ' !include <C4/C4_ER> — НЕ ИСПОЛЬЗУЕТСЯ (нативный PlantUML class <<Table>>)
  LAYOUT_TOP_DOWN()

### Акторы (люди)
  Person(id, "Роль", "Описание")
  # пример: Person(analyst, "Data Analyst", "Runs reports")

### Программные системы
  System(id, "Название", "Описание")
  System_Ext(id, "Внешняя система", "Описание")
  # пример: System(platform, "ArcSpace", "AI architecture design")

### Контейнеры (сервисы, приложения)
  Container(id, "Название", "Технология", "Описание")
  ContainerDb(id, "Название", "Технология", "Описание")    — базы данных
  ContainerQueue(id, "Название", "Технология", "Описание") — очереди и кэши
  # пример: Container(api, "API Gateway", "Kong", "Routes requests")
  # пример: ContainerDb(pg, "Primary DB", "PostgreSQL", "Stores data")

### Компоненты (для C3)
  Component(id, "Название", "Технология", "Обязанность")
  # пример: Component(router, "Call Router", "FastAPI", "Routes requests to handlers")

### Границы
  System_Boundary(id, "Название") { ... }
  Container_Boundary(id, "Название") { ... }
  # пример: System_Boundary(platform, "ArcSpace Platform") { Container(...) }

### Связи
  Rel(from, to, "описание", "протокол")
  Rel_L(from, to, "описание", "протокол")  — стрелка влево
  Rel_U(from, to, "описание", "протокол")  — стрелка вверх
  Rel_R(from, to, "описание", "протокол")  — стрелка вправо
  Rel_D(from, to, "описание", "протокол")  — стрелка вниз
  # пример: Rel(analyst, platform, "Uses", "HTTPS")

### Легенда
  SHOW_LEGEND()  — автоматическая легенда, всегда в конце

### Развёртывание (Deploy)
  Deployment_Node(id, "Название", "Тип/Ресурсы") { ... }
  # вложенные Deployment_Node с Container() внутри

### Последовательность (Sequence) — нативный PlantUML (НЕ C4_Sequence)
  actor "Роль" as id
  participant "Сервис" as id
  database "Название БД" as id
  collections "Название кэша" as id
  sender -> receiver: "действие (протокол)"
  sender --> receiver: "ответ"
  Используй ++ для активации, -- для деактивации lifeline

### ER — нативный PlantUML class diagram (НЕ C4_ER)
  class "Название" as id <<Table>> {
    +поле: ТИП [PK] [FK] [NOT NULL]
  }
  table1 "кардинальность1" -- "кардинальность2" table2
  Пример: users "1" -- "N" sessions

### API Map
  namespace "Ресурс" { [METHOD /path   Purpose] }

ЗАПРЕЩЕНО:
- Mermaid-синтаксис: graph, subgraph, --> (с двумя дефисами)
- markdown-код-блоки (тройные обратные кавычки) вокруг кода
- Незакрытый @enduml
- Rel() без 4 аргументов (from, to, label, protocol)
`

// C4NormativeLinking appended at the end of every prompt.
const C4NormativeLinking = `
## Normatives
Append at the end as PlantUML comments:
  /' NORMATIVES:
     ' - technology_name: found/not_found
  '/
If missing from normative catalog, also list:
  /' RISK: technology — component not in catalog '/
`

func GlmSystemHeader(typeName string) string {
	return `## Diagram: ` + typeName + `

## Связность: направление потоков данных совпадает со связанными схемами; label — по-русски в кавычках.
`
}

// --- C1: System Context ---

func C1Instructions() string {
	return `
## C1 — что включить
- **Система** (центр): одна System() с описанием.
- **Акторы** (вокруг): Person() для каждой роли.
- **Внешние системы**: System_Ext().
- Связи: hub-and-spoke, только к центральной системе (не между собой).
- LAYOUT_TOP_DOWN().
`
}

// --- C2: Containers ---

func C2Instructions() string {
	return `
## C2 — что включить
- **System_Boundary()** (пунктир): всё, что внутри системы; id границы = id системы C1 из реестра.
- **Контейнеры** внутри: Container(), ContainerDb(), ContainerQueue().
- **Акторы и внешние системы** — СНАРУЖИ boundary; все внешние системы C1 из реестра обязательны, с теми же id.
- Каждый контейнер связан Rel() хотя бы с одним элементом; UI ходит в БД только через API-сервис.
- LAYOUT_TOP_DOWN().
`
}

// --- C3: Components ---

func C3Instructions() string {
	return `
## C3 — что включить
- **Container_Boundary()** (пунктир): контейнер C2, указанный в реестре; id границы = id этого контейнера. Без реестра — главный сервис из PRD.
- **Компоненты** внутри: Component() для контроллеров, сервисов, репозиториев (новые id допустимы только для компонентов).
- **Внешние зависимости** снаружи: элементы C2 из реестра с теми же id и макросами (ContainerDb(), Container(), System_Ext()).
- LAYOUT_TOP_DOWN().
`
}

// --- Deployment ---

func DeployInstructions() string {
	return `
 ## Deploy — что включить
- Вложенные Deployment_Node(): облако → среда → кластер → пул узлов.
- Облако, регион и среды — ТОЛЬКО из паспорта или PRD. Нет в источниках — Deployment_Node(cloud, "Облако не задано в PRD", "Облако").
- Код пользователей (песочница) — в отдельном изолированном пуле, если PRD требует изоляции.
- Container() / ContainerDb() / ContainerQueue() на самом глубоком уровне: КАЖДЫЙ контейнер C2 из реестра ровно один раз, с тем же id; новые — только инфраструктурные (балансировщик, ingress).
- **Rel_D / Rel_R / Rel_L для связей** (направленные — сверху вниз, вправо для внешних систем).
- Размеры узлов (CPU, RAM, GPU) — только если они есть в PRD.
- **Security**: протоколы соединений (HTTPS, mTLS, gRPC, SQL over TLS, Redis AUTH).
- **Подписи стрелок — кратко**: "gRPC:50051", "SQL:5432", "Redis:6379". Без слов "port", "Port", "—".
- LAYOUT_TOP_DOWN().
`
}

// --- Sequence ---

func SequenceInstructions() string {
	return `
## Sequence — правила (НАТИВНЫЙ PlantUML, НЕ C4_Sequence)
- **Полная системная последовательность** для сценария из реестра (без реестра — для первой user story PRD).
- Участники — элементы реестра с теми же id: actor "Название" as id, participant "Название" as id, database "Название" as id.
- Вызовы API пиши как "METHOD /path" — только эндпоинты из реестра OpenAPI.
- Используй нативные PlantUML элементы: actor, participant, database, collections, boundary.
- НЕ используй C4-макросы (Person, Boundary, Container, System).
- Сообщения: sender -> receiver: "действие (протокол/код)"
- Возвратные сообщения: sender --> receiver: "ответ"
- Используй ++ для активации, -- для деактивации lifeline.
- Каждый ++ создаёт уровень активации. Каждый -- снимает ровно один.
- Нельзя сделать -- на участнике без активного ++.
- Упорядочены left-to-right по потоку вызова.
- НЕ используй LAYOUT_TOP_DOWN() в sequence-диаграммах.
- Каждый participant с ++ должен получить ровно один --.
- Внутри alt/else блоков не дублируй -- если он уже есть снаружи.
- HTTP статусы: 409 Conflict для конфликтов ресурсов, 425 Too Early для premature retry, НЕ используй 404 для существующих ресурсов.
`
}

// --- ER ---

func ErInstructions() string {
	return `
## ER — правила (НАТИВНЫЙ PlantUML class diagram, НЕ C4_ER)
- Используй class "Название" as id <<Table>> для каждой таблицы; id — snake_case в единственном числе (campaign, call).
- Таблицы — для сущностей историй из реестра; FK-поле называется <id таблицы>_id и ссылается на существующую таблицу.
- Каждая таблица связана хотя бы с одной другой (кроме единственной).
- Поля: ` + "`+имя: ТИП [PK] [FK] [NOT NULL] [UNIQUE] [DEFAULT val]`" + `
- Связи: Table1 "cardinality1" -- "cardinality2" Table2
- Кардинальность: "1", "N", "0..1", "0..N", "1..N"
- Нормализация до 3NF. До 12 таблиц.
- НЕ используй Entity(), Rel(), !include C4/C4_ER.
`
}

// --- API Map ---

func ApiInstructions() string {
	return `
## API - OpenAPI 3.0 YAML specification (COMPACT)

STRICTLY FORBIDDEN: PlantUML, @startuml, @enduml, or any C4 diagrams.
ONLY: OpenAPI 3.0 YAML in the openapiSpec field.

## Rules (keep the spec SMALL)
- openapi: 3.0.3
- info.title - name from the requirements
- info.version - 1.0.0
- servers: one entry, url "{baseUrl}" with variables.baseUrl.default "https://api.example.ru/v1" (no localhost).
- Operations come from the stories, not from tables: every story where a user or an external system acts gets at least one operation (business actions such as approve, export, upload are their own operations, e.g. POST /grades/{id}/approve). Resources are named after ERD tables from the registry.
- Every operation has "x-stories: [<story id>, ...]" listing the registry story ids it serves.
- Auth: if the requirements name a service key or token, declare it in components.securitySchemes and apply it globally; login/roles stories get their own operations.
- Each endpoint: summary, operationId, tags, x-stories, responses (200/201, 400, 500).
- NO pagination, filters, sorting, or optional query params.
- File upload: multipart/form-data, never binary in application/json.
- components/schemas: one model per resource, fields taken from the ERD table, enum values identical to the ERD.
- Keep the whole spec under ~600 YAML lines so it fits token limits.
- openapiSpec must be PURE YAML: no markdown fences, no PlantUML tags.

## Response format
Return a JSON object with fields summary and openapiSpec (pure YAML).

`
}
func C4PromptForType(pt PromptType, requirements, context string) string {
	var typeName string
	var typeInstructions string

	switch pt {
	case PTC1Context:
		typeName = "C1 — System Context"
		typeInstructions = C1Instructions()
	case PTC2Containers:
		typeName = "C2 — Containers"
		typeInstructions = C2Instructions()
	case PTC3Components:
		typeName = "C3 — Components"
		typeInstructions = C3Instructions()
	case PTDeploy:
		typeName = "Deployment"
		typeInstructions = DeployInstructions()
	case PTSequence:
		typeName = "Sequence"
		typeInstructions = SequenceInstructions()
	case PTER:
		typeName = "ER"
		typeInstructions = ErInstructions()
	case PTAPIMap:
		typeName = "API Map"
		typeInstructions = ApiInstructions()
	default:
		typeName = "C2 — Containers"
		typeInstructions = C2Instructions()
	}

	header := GlmSystemHeader(typeName)

	reqBlock := ""
	if requirements != "" {
		reqBlock = "\n## Requirements (PRD)\n" + requirements + "\n"
	}
	ctxBlock := ""
	if context != "" {
		if !strings.HasPrefix(context, RegistryHeader) {
			// Сырой контекст (код или summary предыдущей схемы): только источник id.
			context = "Ниже — предыдущая схема проекта. Не копируй её целиком, но id, названия и технологии её элементов используй 1-в-1.\n" + context
		}
		ctxBlock = "\n" + context + "\n"
	}
	noCopyBlock := "\n## IMPORTANT: Generate ONLY the " + typeName + " diagram (not C1 and not any other level).\n"

	jsonFields := []string{
		`"summary": "Краткое описание на русском (1-2 предложения)"`,
	}
	if pt == PTAPIMap {
		jsonFields = append([]string{
			`"openapiSpec": "OpenAPI 3.0 YAML (весь spec, без обрамления)"`,
		}, jsonFields...)
	} else {
		jsonFields = append([]string{
			`"pumlCode": "PlantUML C4 код (только @startuml..@enduml, без обрамления)"`,
		}, jsonFields...)
	}

	antiCopy := ""
	if pt != PTC1Context {
		antiCopy = noCopyBlock
	}

	startumlRule := "\n## ФОРМАТ КОДА\nЗначение pumlCode начинается с @startuml и заканчивается @enduml.\nНикаких markdown-код-блоков (тройные кавычки) вокруг PlantUML кода.\n"

	fmtRule := startumlRule
	if pt == PTAPIMap {
		fmtRule = "" // API Map возвращает JSON, а не PlantUML
	}


	return header + reqBlock + ctxBlock + "\n" +
		antiCopy +
		typeInstructions + "\n" +
		fmtRule +
		BuildBestPracticesBlock(pt) + "\n" +
		BaseJSONInstruction(jsonFields...)
}

func C4BestPractices(diagramType PromptType) string {
	switch diagramType {
	case PTC1Context:
		return C1BestPractices()
	case PTC2Containers:
		return C2BestPractices()
	case PTC3Components:
		return C3BestPractices()
	case PTDeploy:
		return DeployBestPractices()
	case PTSequence:
		return SequenceBestPractices()
	case PTER:
		return ErBestPractices()
	case PTAPIMap:
		return ApiMapBestPractices()
	default:
		return C2BestPractices()
	}
}

func C1BestPractices() string {
	return `## C1 — Best Practices
- Center: the system in scope as a single System() block
- Surrounding: Person() actors and System_Ext() external systems
- Hub-and-spoke: no direct Rel() between actors/external systems
- Relationship labels: "Business intent [Protocol]"
- End with SHOW_LEGEND()
`
}

func C2BestPractices() string {
	return `## C2 — Best Practices
- System_Boundary() with all containers inside
- Containers: Container() for services, ContainerDb() for DBs, ContainerQueue() for queues
- Every container MUST state technology: Container(name, label, "Technology", "Description")
- Inter-container edges MUST state protocol: Rel(from, to, "description", "protocol")
- Actors and external systems sit outside the boundary
- End with SHOW_LEGEND()
`
}

func C3BestPractices() string {
	return `## C3 — Best Practices
- Scope: ONE specific container via Container_Boundary()
- Components: Component() for controllers, services, repositories, handlers
- Every component: Component(name, label, "Technology", "Responsibility")
- External dependencies shown outside boundary
- Under 15-20 elements
- End with SHOW_LEGEND()
`
}

func DeployBestPractices() string {
	return `## Deployment — Best Practices
- Nested Deployment_Node(): Region → AZ → Cluster → Node → Pod
- Container() / ContainerDb() inside the deepest Deployment_Node
- Every node labelled with environment and resource info
- End with SHOW_LEGEND()
`
}

func SequenceBestPractices() string {
	return `## Sequence — Best Practices
- Нативные PlantUML элементы: actor, participant, database, collections
- Упорядочены left-to-right по потоку вызова
- Сообщения top-to-bottom: source -> target: "action"
- Используй ++ для активации, -- для деактивации lifeline
- Каждый participant с ++ должен получить ровно один -- (всегда парные)
- Нельзя сделать -- на участнике без активного ++
- Внутри alt/else блоков не дублируй -- если он уже есть снаружи
- НЕ используй LAYOUT_TOP_DOWN() в sequence-диаграммах
- HTTP 404 использовать только для несуществующих ресурсов. Для существующих:
  - 409 Conflict — конфликт состояния
  - 425 Too Early — premature retry
- Не более 10 участников
- НЕ используй C4-макросы (Person, Boundary, Container)
`
}

func ErBestPractices() string {
	return `## ER — Best Practices
- class <<Table>> для каждой таблицы
- Поля: +имя: ТИП [PK] [FK] [NOT NULL]
- Связи: Table1 "1" -- "N" Table2
- Не более 12 таблиц
- НЕ используй Entity(), Rel(), C4_ER
`
}

func ApiMapBestPractices() string {
	return `## API Map — Best Practices
- OpenAPI 3.0 YAML, НЕ PlantUML
- Группировка эндпоинтов по tags
- Каждый эндпоинт: summary, operationId, parameters, requestBody, responses
- Схемы в components/schemas
- JWT bearerAuth для защищенных эндпоинтов
`
}

func C4GeneralRules() string {
	return `## General PlantUML C4 Rules
- Для C1/C2/C3/Deploy: !include <C4/C4_Context/Container/Component/Deployment>
- Для Sequence/ER: НЕ !include C4_Sequence/C4_ER (используй нативный синтаксис)
- Use LAYOUT_TOP_DOWN() for vertical diagrams
- IDs: lowercase snake_case; labels: double-quoted strings
- NEVER use Mermaid syntax (graph TD, subgraph)
- Every diagram ends with @enduml
`
}

func C4FewShot(diagramType PromptType) string {
	switch diagramType {
	case PTC1Context:
		return C1Example()
	case PTC2Containers:
		return C2Example()
	case PTC3Components:
		return C3Example()
	case PTDeploy:
		return DeployExample()
	case PTSequence:
		return SequenceExample()
	case PTER:
		return ErExample()
	case PTAPIMap:
		return ApiMapExample()
	default:
		return C2Example()
	}
}

// Few-shot примеры — один связный проект: одни и те же id на всех уровнях,
// Deploy в облаке из PRD, эндпоинты Sequence есть в OpenAPI, ресурсы API —
// таблицы ERD (тест TestFewShotExamplesConnected).

func C1Example() string {
	return `@startuml
!include <C4/C4_Context>
LAYOUT_TOP_DOWN()

Person(manager, "Менеджер кампаний", "Создаёт и запускает кампании обзвона")
Person(customer, "Клиент", "Получает звонки")
System(platform, "Платформа голосовых кампаний", "Обзвон, AI-оценка звонков, отчёты")
System_Ext(crm, "Внешняя CRM", "Контакты клиентов")
System_Ext(telephony, "SIP-телефония", "Исходящие звонки")

Rel(manager, platform, "Настраивает кампании", "HTTPS")
Rel(platform, customer, "Звонит", "PSTN")
Rel(platform, crm, "Синхронизирует контакты", "REST/JSON")
Rel(platform, telephony, "Совершает звонки", "SIP")
SHOW_LEGEND()
@enduml`
}

func C2Example() string {
	return `@startuml
!include <C4/C4_Container>
LAYOUT_TOP_DOWN()

Person(manager, "Менеджер кампаний", "Создаёт и запускает кампании обзвона")
Person(customer, "Клиент", "Получает звонки")
System_Ext(crm, "Внешняя CRM", "Контакты клиентов")
System_Ext(telephony, "SIP-телефония", "Исходящие звонки")

System_Boundary(platform, "Платформа голосовых кампаний") {
    Container(api_gw, "API-шлюз", "FastAPI / Python", "Маршрутизация, аутентификация, лимиты")
    Container(voice_engine, "Голосовой движок", "Python", "Оркестрация звонков, TTS")
    Container(scoring_svc, "Сервис оценки", "Python / LLM", "AI-оценка качества звонков")
    ContainerDb(pg_db, "БД кампаний", "PostgreSQL", "Кампании, звонки, оценки")
    ContainerQueue(redis, "Кэш сессий", "Redis", "Состояние активных звонков")
}

Rel(manager, api_gw, "Управляет кампаниями", "HTTPS")
Rel(api_gw, voice_engine, "Запускает обзвон", "gRPC")
Rel(api_gw, pg_db, "Читает и пишет кампании", "SQL")
Rel(api_gw, crm, "Синхронизирует контакты", "REST/JSON")
Rel(voice_engine, telephony, "Совершает звонки", "SIP")
Rel(telephony, customer, "Звонок", "PSTN")
Rel(voice_engine, scoring_svc, "Передаёт запись на оценку", "HTTPS")
Rel(voice_engine, pg_db, "Сохраняет звонки", "SQL")
Rel(voice_engine, redis, "Хранит состояние звонка", "Redis")
Rel(scoring_svc, pg_db, "Сохраняет оценки", "SQL")
SHOW_LEGEND()
@enduml`
}

func C3Example() string {
	return `@startuml
!include <C4/C4_Component>
LAYOUT_TOP_DOWN()

Container(api_gw, "API-шлюз", "FastAPI / Python", "Маршрутизация, аутентификация, лимиты")
System_Ext(telephony, "SIP-телефония", "Исходящие звонки")

Container_Boundary(voice_engine, "Голосовой движок") {
    Component(call_router, "Маршрутизатор звонков", "Python", "Запускает и ведёт звонки кампании")
    Component(tts_engine, "Синтез речи", "Python", "Озвучивает сценарий")
    Component(scoring_client, "Клиент оценки", "Python / HTTPX", "Отправляет запись на оценку")
    Component(call_repo, "Репозиторий звонков", "SQLAlchemy", "Чтение и запись звонков")
}

Container(scoring_svc, "Сервис оценки", "Python / LLM", "AI-оценка качества звонков")
ContainerDb(pg_db, "БД кампаний", "PostgreSQL", "Кампании, звонки, оценки")
ContainerQueue(redis, "Кэш сессий", "Redis", "Состояние активных звонков")

Rel(api_gw, call_router, "Запускает обзвон", "gRPC")
Rel(call_router, tts_engine, "Запрашивает синтез", "in-process")
Rel(call_router, telephony, "Совершает звонки", "SIP")
Rel(call_router, redis, "Хранит состояние звонка", "Redis")
Rel(call_router, scoring_client, "Передаёт запись", "in-process")
Rel(scoring_client, scoring_svc, "Отправляет на оценку", "HTTPS")
Rel(call_router, call_repo, "Сохраняет звонок", "in-process")
Rel(call_repo, pg_db, "SQL", "SQL/TLS")
SHOW_LEGEND()
@enduml`
}

func DeployExample() string {
	return `@startuml
!include <C4/C4_Deployment>
LAYOUT_TOP_DOWN()

Deployment_Node(region, "Облако из PRD", "Облако") {
    Deployment_Node(env_prod, "Среда prod", "Среда") {
        Deployment_Node(k8s, "Managed Kubernetes", "Кластер") {
            Deployment_Node(app_pool, "Пул приложений", "Узлы приложений") {
                Container(api_gw, "API-шлюз", "FastAPI / Python")
                Container(voice_engine, "Голосовой движок", "Python")
            }
            Deployment_Node(gpu_pool, "GPU-пул", "Узлы с GPU") {
                Container(scoring_svc, "Сервис оценки", "Python / LLM")
            }
        }
        Deployment_Node(managed_db, "Managed PostgreSQL", "Управляемый сервис") {
            ContainerDb(pg_db, "БД кампаний", "PostgreSQL")
        }
        Deployment_Node(managed_redis, "Managed Redis", "Управляемый сервис") {
            ContainerQueue(redis, "Кэш сессий", "Redis")
        }
    }
}
System_Ext(telephony, "SIP-телефония", "Исходящие звонки")

Rel_D(api_gw, voice_engine, "gRPC:50051", "mTLS")
Rel_D(voice_engine, scoring_svc, "HTTPS:443", "mTLS")
Rel_D(voice_engine, pg_db, "SQL:5432", "TLS")
Rel_D(voice_engine, redis, "Redis:6379", "Redis AUTH")
Rel_R(voice_engine, telephony, "SIP:5061", "TLS")
SHOW_LEGEND()
@enduml`
}

func SequenceExample() string {
	return `@startuml
title Запуск кампании обзвона (US-001)

actor "Менеджер кампаний" as manager
participant "API-шлюз" as api_gw
participant "Голосовой движок" as voice_engine
participant "Сервис оценки" as scoring_svc
database "БД кампаний" as pg_db

manager -> api_gw++: POST /campaigns (HTTPS)
api_gw -> pg_db++: INSERT campaign
pg_db --> api_gw--: id кампании
api_gw -> voice_engine++: Запуск обзвона (gRPC)
voice_engine -> scoring_svc++: Запись звонка на оценку (HTTPS)
scoring_svc --> voice_engine--: Оценка
voice_engine --> api_gw--: Обзвон запущен
api_gw --> manager--: 201 Created
manager -> api_gw++: GET /calls/{id}/scores (HTTPS)
api_gw --> manager--: 200 OK, оценки звонка
@enduml`
}

func ErExample() string {
	return `@startuml
title Схема данных — платформа голосовых кампаний

class "Кампания" as campaign <<Table>> {
  +id: UUID [PK]
  +name: VARCHAR(255) [UNIQUE, NOT NULL]
  +status: ENUM('draft', 'active', 'archived') [DEFAULT 'draft']
  +created_at: TIMESTAMP [DEFAULT NOW()]
}

class "Звонок" as call <<Table>> {
  +id: UUID [PK]
  +campaign_id: UUID [FK]
  +phone: VARCHAR(20) [NOT NULL]
  +duration: INTEGER
  +created_at: TIMESTAMP [DEFAULT NOW()]
}

class "Оценка" as score <<Table>> {
  +id: UUID [PK]
  +call_id: UUID [FK]
  +score: DECIMAL(5,2) [NOT NULL]
  +comment: TEXT
}

campaign "1" -- "N" call
call "1" -- "N" score
@enduml`
}

func ApiMapExample() string {
	return `openapi: 3.0.3
info:
  title: API платформы голосовых кампаний
  version: 1.0.0
servers:
  - url: "{baseUrl}"
    variables:
      baseUrl:
        default: https://api.example.ru/v1
paths:
  /campaigns:
    get:
      tags: [Campaigns]
      summary: Список кампаний
      operationId: listCampaigns
      security:
        - bearerAuth: []
      responses:
        '200':
          description: Кампании
          content:
            application/json:
              schema:
                type: array
                items:
                  $ref: '#/components/schemas/Campaign'
        '500':
          description: Ошибка сервера
    post:
      tags: [Campaigns]
      summary: Создать кампанию
      operationId: createCampaign
      security:
        - bearerAuth: []
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/Campaign'
      responses:
        '201':
          description: Кампания создана
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Campaign'
        '400':
          description: Некорректный запрос
  /calls/{id}:
    get:
      tags: [Calls]
      summary: Звонок кампании
      operationId: getCall
      security:
        - bearerAuth: []
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
            format: uuid
      responses:
        '200':
          description: Звонок
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Call'
        '400':
          description: Некорректный id
  /calls/{id}/scores:
    get:
      tags: [Scores]
      summary: Оценки звонка
      operationId: listCallScores
      security:
        - bearerAuth: []
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
            format: uuid
      responses:
        '200':
          description: Оценки
          content:
            application/json:
              schema:
                type: array
                items:
                  $ref: '#/components/schemas/Score'
        '400':
          description: Некорректный id
components:
  securitySchemes:
    bearerAuth:
      type: http
      scheme: bearer
      bearerFormat: JWT
  schemas:
    Campaign:
      type: object
      required: [name]
      properties:
        id:
          type: string
          format: uuid
        name:
          type: string
        status:
          type: string
          enum: [draft, active, archived]
    Call:
      type: object
      properties:
        id:
          type: string
          format: uuid
        campaign_id:
          type: string
          format: uuid
        phone:
          type: string
        duration:
          type: integer
    Score:
      type: object
      properties:
        id:
          type: string
          format: uuid
        call_id:
          type: string
          format: uuid
        score:
          type: number
        comment:
          type: string`
}

func BuildBestPracticesBlock(t PromptType) string {
	return "\n\n---\n" +
		C4BestPractices(t) +
		"\n" +
		C4GeneralRules() +
		"\n" +
		C4FewShot(t)
}

// --- Repair-режим: чинить сломанный код, а не генерировать заново ---

var plantumlErrorLineRe = regexp.MustCompile(`(?i)error line (\d+)`)

// ParsePlantUMLErrorLine извлекает номер строки из текста ошибки движка
// PlantUML ("Error line N in file: ..."). Возвращает -1, если не найден.
func ParsePlantUMLErrorLine(errText string) int {
	m := plantumlErrorLineRe.FindStringSubmatch(errText)
	if len(m) < 2 {
		return -1
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n < 1 {
		return -1
	}
	return n
}

// ErrorContextLines вырезает окрестность ошибочной строки (до/после,
// 1-based нумерация). Пустая строка при lineNo < 1 или пустом коде.
func ErrorContextLines(code string, lineNo, radius int) string {
	if lineNo < 1 || strings.TrimSpace(code) == "" {
		return ""
	}
	if radius < 0 {
		radius = 0
	}
	lines := strings.Split(code, "\n")
	if lineNo > len(lines) {
		return ""
	}
	from := lineNo - 1 - radius
	if from < 0 {
		from = 0
	}
	to := lineNo + radius
	if to > len(lines) {
		to = len(lines)
	}
	var sb strings.Builder
	for i := from; i < to; i++ {
		marker := "   "
		if i == lineNo-1 {
			marker = ">>>"
		}
		sb.WriteString(marker)
		sb.WriteString(strings.TrimRight(lines[i], "\r"))
		sb.WriteString("\n")
	}
	return sb.String()
}

// truncateCode обрезает код до лимита символов по границам строк.
func TruncateCode(code string, limit int) string {
	if limit <= 0 || len(code) <= limit {
		return code
	}
	cut := strings.LastIndex(code[:limit], "\n")
	if cut < 0 {
		return code[:limit]
	}
	return code[:cut]
}

// buildRepairPrompt собирает промпт точечной починки PlantUML-диаграммы:
// текущий код целиком + точная ошибка + окрестность битой строки.
// Явно запрещает переписывание, переименование сущностей и смену технологий.
func BuildRepairPrompt(typeName, requirements, currentCode, renderError string) string {
	code := TruncateCode(strings.TrimSpace(currentCode), 10000)
	errBlock := strings.TrimSpace(renderError)
	focus := ""
	if lineNo := ParsePlantUMLErrorLine(renderError); lineNo > 0 {
		if ctx := ErrorContextLines(currentCode, lineNo, 10); ctx != "" {
			focus = "\n## Фокус ошибки (строка " + strconv.Itoa(lineNo) + " ±10, маркер >>>):\n" + ctx + "\n"
		}
	}
	var sb strings.Builder
	sb.WriteString("## REPAIR MODE — чинить, НЕ генерировать заново\n\n")
	sb.WriteString("Ниже — ТЕКУЩАЯ диаграмма (" + typeName + ") и ТОЧНАЯ ошибка движка. ")
	sb.WriteString("Исправь ТОЛЬКО то, на что указывает ошибка. Остальное не трогать.\n\n")
	sb.WriteString("## Текущий код (единственный источник правды):\n" + code + "\n\n")
	sb.WriteString("## Ошибка движка:\n" + errBlock + "\n")
	sb.WriteString(focus)
	if strings.TrimSpace(requirements) != "" {
		sb.WriteString("\n## Требования (только фон, НЕ повод переписывать):\n" + strings.TrimSpace(requirements) + "\n")
	}
	sb.WriteString(`
## СТРОГИЕ ЗАПРЕТЫ (нарушение = брак):
- НЕ переименовывать сущности, участников, таблицы, модели — имена 1-в-1 как в текущем коде.
- НЕ менять технологии, провайдеры, регионы, протоколы.
- НЕ менять тип диаграммы и не добавлять новые элементы "про запас".
- НЕ возвращать объяснения, markdown-фенсы и комментарии — только код.
## Формат ответа: ПОЛНЫЙ исправленный код целиком (от @startuml до @enduml) в поле pumlCode + summary одной строкой.
`)
	return sb.String()
}

// buildRepairSpecPrompt собирает промпт точечной починки OpenAPI-спеки
// по ошибкам YAML-валидатора. Структура и пути сохраняются.
func BuildRepairSpecPrompt(currentSpec, validationErrors, feedback string) string {
	spec := TruncateCode(strings.TrimSpace(currentSpec), 12000)
	var sb strings.Builder
	sb.WriteString("## REPAIR MODE — чинить OpenAPI-спецификацию, НЕ генерировать заново\n\n")
	sb.WriteString("Ниже — ТЕКУЩАЯ спецификация (единственный источник правды) и ошибки валидатора. ")
	sb.WriteString("Исправь ТОЛЬКО то, на что указывают ошибки. Пути, схемы, operationId не переименовывать, ничего не удалять.\n\n")
	sb.WriteString("## Текущая спецификация:\n" + spec + "\n\n")
	sb.WriteString("## Ошибки валидатора:\n" + strings.TrimSpace(validationErrors) + "\n")
	if strings.TrimSpace(feedback) != "" {
		sb.WriteString("\n## Фидбек пользователя:\n" + strings.TrimSpace(feedback) + "\n")
	}
	sb.WriteString(`
## Формат ответа: ПОЛНАЯ исправленная OpenAPI 3.0 YAML-спецификация целиком в поле openapiSpec (без обрамления) + summary одной строкой.
`)
	return sb.String()
}

// pumlEntityNames извлекает множество имён сущностей PlantUML-кода:
// C4-макросы Person/System/Container(...), actor/participant/database,
// class/object/entity имена. Для structural guard (потеря имён = переписывание).
func PumlEntityNames(code string) map[string]bool {
	out := map[string]bool{}
	macroRe := regexp.MustCompile(`(?m)^\s*(?:Person|System|System_Ext|Container|ContainerDb|ContainerQueue|Component|Deployment_Node|System_Boundary|Container_Boundary)\s*\(\s*([A-Za-z0-9_]+)`)
	for _, m := range macroRe.FindAllStringSubmatch(code, -1) {
		out[strings.ToLower(m[1])] = true
	}
	declRe := regexp.MustCompile(`(?m)^\s*(?:actor|participant|database|collections|boundary|entity|class|object)\s+(?:"([^"]+)"\s+as\s+)?([A-Za-z0-9_а-яА-ЯёЁ]+)`)
	for _, m := range declRe.FindAllStringSubmatch(code, -1) {
		name := m[2]
		if name == "" {
			name = m[1]
		}
		out[strings.ToLower(name)] = true
	}
	return out
}

// entityLossRatio — доля имён из before, отсутствующих в after (0..1).
// Пустой before считается потерей 0.
func EntityLossRatio(before, after map[string]bool) float64 {
	if len(before) == 0 {
		return 0
	}
	lost := 0
	for n := range before {
		if !after[n] {
			lost++
		}
	}
	return float64(lost) / float64(len(before))
}
