package api

import (
	"regexp"
	"strconv"
	"strings"
)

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
  # пример: ContainerDb(pg, "Primary DB", "PostgreSQL 16", "Stores data")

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

func glmSystemHeader(typeName string) string {
	return `## Diagram: ` + typeName + `

## Язык: Все текстовые значения в ответе — ТОЛЬКО на русском. JSON-ключи на английском.

## Consistency
- All names MUST be identical across diagrams.
- Technologies MUST be real and specific (e.g. "PostgreSQL 16", "FastAPI", "Redis 7").
- Data flow direction MUST match between related diagrams.
`
}

// --- C1: System Context ---

func c1Instructions() string {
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

func c2Instructions() string {
	return `
## C2 — что включить
- **System_Boundary()** (пунктир): всё, что внутри системы.
- **Контейнеры** внутри: Container(), ContainerDb(), ContainerQueue().
- **Акторы и внешние системы** — СНАРУЖИ boundary.
- LAYOUT_TOP_DOWN().
`
}

// --- C3: Components ---

func c3Instructions() string {
	return `
## C3 — что включить
- **Container_Boundary()** (пунктир): один конкретный контейнер из C2.
- **Компоненты** внутри: Component() для контроллеров, сервисов, репозиториев.
- **Внешние зависимости** снаружи: ContainerDb(), Container().
- LAYOUT_TOP_DOWN().
`
}

// --- Deployment ---

func deployInstructions() string {
	return `
 ## Deploy — что включить
- Вложенные Deployment_Node(): Region → AZ → Cluster → Node Pool → Pod.
- **Инфраструктура ТОЛЬКО российского рынка: Yandex Cloud (зоны ru-central1-a/b/c) или Cloud.ru.**
- **СТРОГО ЗАПРЕЩЕНЫ AWS / GCP / Azure и их регионы** (никаких Deployment_Node с AWS, eu-west-1, us-east-1 и т.п. — такая диаграмма будет отклонена).
- Container() / ContainerDb() на самом глубоком уровне.
- **Rel_D / Rel_R / Rel_L для связей** (направленные — сверху вниз, вправо для внешних систем).
- **Спецификация ресурсов в метках**: CPU, RAM, GPU (например "8vCPU, 32GB, 1xT4").
- **Security**: протоколы соединений (HTTPS, mTLS, gRPC, SQL over TLS, Redis AUTH).
- **Подписи стрелок — кратко**: "gRPC:50051", "SQL:5432", "Redis:6379". Без слов "port", "Port", "—".
- LAYOUT_TOP_DOWN().
`
}

// --- Sequence ---

func sequenceInstructions() string {
	return `
## Sequence — правила (НАТИВНЫЙ PlantUML, НЕ C4_Sequence)
- **Полная системная последовательность** для ключевого user story из требований.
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

func erInstructions() string {
	return `
## ER — правила (НАТИВНЫЙ PlantUML class diagram, НЕ C4_ER)
- Используй class <<Table>> для каждой таблицы.
- Поля: ` + "`+имя: ТИП [PK] [FK] [NOT NULL] [UNIQUE] [DEFAULT val]`" + `
- Связи: Table1 "cardinality1" -- "cardinality2" Table2
- Кардинальность: "1", "N", "0..1", "0..N", "1..N"
- Нормализация до 3NF. До 12 таблиц.
- НЕ используй Entity(), Rel(), !include C4/C4_ER.
`
}

// --- API Map ---

func apiInstructions() string {
	return `
## API - OpenAPI 3.0 YAML specification (COMPACT)

STRICTLY FORBIDDEN: PlantUML, @startuml, @enduml, or any C4 diagrams.
ONLY: OpenAPI 3.0 YAML in the openapiSpec field.

## Rules (keep the spec SMALL)
- openapi: 3.0.3
- info.title - name from the requirements
- info.version - 1.0.0
- servers: one URL (http://localhost:8080)
- ONLY 2-3 key endpoints covering the MAIN scenario from the requirements.
- Each endpoint: summary, operationId, tags, responses (200, 400, 500).
- NO pagination, filters, sorting, or optional query params.
- requestBody / parameters - ONLY if truly required for the main scenario.
- components/schemas: at most 2-3 simple models, no nesting or recursion.
- Keep the whole spec under ~300-400 YAML lines so it fits token limits.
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
		typeInstructions = c1Instructions()
	case PTC2Containers:
		typeName = "C2 — Containers"
		typeInstructions = c2Instructions()
	case PTC3Components:
		typeName = "C3 — Components"
		typeInstructions = c3Instructions()
	case PTDeploy:
		typeName = "Deployment"
		typeInstructions = deployInstructions()
	case PTSequence:
		typeName = "Sequence"
		typeInstructions = sequenceInstructions()
	case PTER:
		typeName = "ER"
		typeInstructions = erInstructions()
	case PTAPIMap:
		typeName = "API Map"
		typeInstructions = apiInstructions()
	default:
		typeName = "C2 — Containers"
		typeInstructions = c2Instructions()
	}

	header := glmSystemHeader(typeName)

	reqBlock := ""
	if requirements != "" {
		reqBlock = "\n## Requirements (PRD)\n" + requirements + "\n"
	}
	ctxBlock := ""
	if context != "" {
		ctxBlock = "\n## Context from previous diagrams (summary only, do NOT copy code)\n" + context + "\n"
	}
	noCopyBlock := "\n## IMPORTANT: Generate ONLY " + typeName + " diagram.\nDo NOT produce a System Context diagram (C1). The previous diagram was C1 — this is a different level.\n"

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

	startumlRule := "\n## ФОРМАТ ОТВЕТА\nОтвет должен начинаться с @startuml и заканчиваться @enduml.\nНикаких markdown-код-блоков (тройные кавычки) вокруг PlantUML кода.\nТолько чистый код между @startuml и @enduml.\n"

	fmtRule := startumlRule
	if pt == PTAPIMap {
		fmtRule = "" // API Map возвращает JSON, а не PlantUML
	}


	return header + reqBlock + ctxBlock + "\n" +
		antiCopy +
		typeInstructions + "\n" +
		fmtRule +
		buildBestPracticesBlock(pt) + "\n" +
		baseJSONInstruction(jsonFields...)
}

func c4BestPractices(diagramType PromptType) string {
	switch diagramType {
	case PTC1Context:
		return c1BestPractices()
	case PTC2Containers:
		return c2BestPractices()
	case PTC3Components:
		return c3BestPractices()
	case PTDeploy:
		return deployBestPractices()
	case PTSequence:
		return sequenceBestPractices()
	case PTER:
		return erBestPractices()
	case PTAPIMap:
		return apiMapBestPractices()
	default:
		return c2BestPractices()
	}
}

func c1BestPractices() string {
	return `## C1 — Best Practices
- Center: the system in scope as a single System() block
- Surrounding: Person() actors and System_Ext() external systems
- Hub-and-spoke: no direct Rel() between actors/external systems
- Relationship labels: "Business intent [Protocol]"
- End with SHOW_LEGEND()
`
}

func c2BestPractices() string {
	return `## C2 — Best Practices
- System_Boundary() with all containers inside
- Containers: Container() for services, ContainerDb() for DBs, ContainerQueue() for queues
- Every container MUST state technology: Container(name, label, "Technology", "Description")
- Inter-container edges MUST state protocol: Rel(from, to, "description", "protocol")
- Actors and external systems sit outside the boundary
- End with SHOW_LEGEND()
`
}

func c3BestPractices() string {
	return `## C3 — Best Practices
- Scope: ONE specific container via Container_Boundary()
- Components: Component() for controllers, services, repositories, handlers
- Every component: Component(name, label, "Technology", "Responsibility")
- External dependencies shown outside boundary
- Under 15-20 elements
- End with SHOW_LEGEND()
`
}

func deployBestPractices() string {
	return `## Deployment — Best Practices
- Nested Deployment_Node(): Region → AZ → Cluster → Node → Pod
- Container() / ContainerDb() inside the deepest Deployment_Node
- Every node labelled with environment and resource info
- End with SHOW_LEGEND()
`
}

func sequenceBestPractices() string {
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

func erBestPractices() string {
	return `## ER — Best Practices
- class <<Table>> для каждой таблицы
- Поля: +имя: ТИП [PK] [FK] [NOT NULL]
- Связи: Table1 "1" -- "N" Table2
- Не более 12 таблиц
- НЕ используй Entity(), Rel(), C4_ER
`
}

func apiMapBestPractices() string {
	return `## API Map — Best Practices
- OpenAPI 3.0 YAML, НЕ PlantUML
- Группировка эндпоинтов по tags
- Каждый эндпоинт: summary, operationId, parameters, requestBody, responses
- Схемы в components/schemas
- JWT bearerAuth для защищенных эндпоинтов
`
}

func c4GeneralRules() string {
	return `## General PlantUML C4 Rules
- Для C1/C2/C3/Deploy: !include <C4/C4_Context/Container/Component/Deployment>
- Для Sequence/ER: НЕ !include C4_Sequence/C4_ER (используй нативный синтаксис)
- Use LAYOUT_TOP_DOWN() for vertical diagrams
- IDs: lowercase snake_case; labels: double-quoted strings
- NEVER use Mermaid syntax (graph TD, subgraph)
- Every diagram ends with @enduml
`
}

func c4FewShot(diagramType PromptType) string {
	switch diagramType {
	case PTC1Context:
		return c1Example()
	case PTC2Containers:
		return c2Example()
	case PTC3Components:
		return c3Example()
	case PTDeploy:
		return deployExample()
	case PTSequence:
		return sequenceExample()
	case PTER:
		return erExample()
	case PTAPIMap:
		return apiMapExample()
	default:
		return c2Example()
	}
}

func c1Example() string {
	return `@startuml
!include <C4/C4_Context>
LAYOUT_TOP_DOWN()

Person(manager, "Campaign Manager", "Creates and manages campaigns")
Person(operator, "Operator", "Handles live calls")
System(platform, "AI Voice Platform", "call orchestration, AI scoring, reporting")
System_Ext(crm, "External CRM", "Customer management")

Rel(manager, platform, "Configures campaigns", "HTTPS")
Rel(operator, platform, "Reviews call quality", "HTTPS")
Rel(platform, crm, "Syncs contacts", "REST/JSON")
SHOW_LEGEND()
@enduml`
}

func c2Example() string {
	return `@startuml
!include <C4/C4_Container>
LAYOUT_TOP_DOWN()

Person(customer, "Customer", "Receives outbound calls")

System_Boundary(platform, "AI Voice Platform") {
    Container(api_gw, "API Gateway", "FastAPI / Python", "Routes requests, auth, rate limiting")
    Container(voice_engine, "Voice Engine", "Python / Twilio", "Call orchestration, DTMF, TTS")
    Container(scoring_svc, "Scoring Service", "Python / LLM", "Evaluates call quality via AI")
    ContainerDb(pg_db, "PostgreSQL", "PostgreSQL 15", "Campaigns, calls, scores, users")
    ContainerQueue(redis, "Redis", "Redis 7", "Session cache, real-time state")
}

Rel(customer, voice_engine, "Receives calls", "PSTN/SIP")
Rel(api_gw, voice_engine, "Routes call requests", "gRPC")
Rel(api_gw, scoring_svc, "Submits scoring jobs", "HTTPS")
Rel(voice_engine, pg_db, "Persists call records", "JDBC")
Rel(scoring_svc, pg_db, "Reads/writes scores", "JDBC")
Rel(scoring_svc, redis, "Caches models", "Redis")
SHOW_LEGEND()
@enduml`
}

func c3Example() string {
	return `@startuml
!include <C4/C4_Component>
LAYOUT_TOP_DOWN()

Container_Boundary(engine, "Voice Engine") {
    Component(call_router, "Call Router", "Python / Twilio SDK", "Routes inbound/outbound calls")
    Component(tts_engine, "TTS Engine", "Python / gTTS", "Text-to-speech synthesis")
    Component(dtmf_handler, "DTMF Handler", "Python", "Processes keypad input")
    Component(scoring_client, "Scoring Client", "Python / HTTPX", "Sends call audio for scoring")
}

ContainerDb(pg_db, "PostgreSQL", "PostgreSQL 15", "Call records")

Rel(call_router, tts_engine, "Requests TTS", "in-process")
Rel(call_router, dtmf_handler, "Forwards DTMF", "in-process")
Rel(call_router, scoring_client, "Submits recording", "HTTPS")
Rel(scoring_client, pg_db, "Stores results", "JDBC")
SHOW_LEGEND()
@enduml`
}

func deployExample() string {
	return `@startuml
!include <C4/C4_Deployment>
LAYOUT_TOP_DOWN()

Deployment_Node(region, "AWS eu-west-1", "Region") {
    Deployment_Node(az, "AZ-1a", "Availability Zone") {
        Deployment_Node(k8s, "EKS Cluster", "Kubernetes 1.30") {
            Deployment_Node(engine_pool, "Engine Pool", "m6i.xlarge") {
                Container(api, "API Gateway", "Kong")
                Container(voice, "Voice Engine", "Python")
            }
            Deployment_Node(data_pool, "Data Pool", "r6i.xlarge") {
                ContainerDb(pg, "PostgreSQL", "PostgreSQL 16")
                ContainerQueue(redis, "Redis", "Redis 7")
            }
        }
    }
}
SHOW_LEGEND()
@enduml`
}

func sequenceExample() string {
	return `@startuml
title Outbound Campaign Flow

actor "Campaign Manager" as manager
participant "API Gateway" as api_gw
participant "Voice Engine" as voice_engine
participant "LLM Service" as vllm
actor "Customer" as customer

manager -> api_gw++: Triggers outbound campaign
api_gw -> voice_engine++: Instructs call initiation
voice_engine -> customer++: Places outbound call
customer --> voice_engine--: Answers call
voice_engine -> vllm++: Streams audio for ASR
vllm --> voice_engine--: Returns transcription
voice_engine --> api_gw--: Call completed
api_gw --> manager--: Campaign result
@enduml`
}

func erExample() string {
	return `@startuml
!include <C4/C4>

title Database Schema — Voice Campaign Platform

class "Campaign" as campaign <<Table>> {
  +id: UUID [PK]
  +name: VARCHAR(255) [UNIQUE, NOT NULL]
  +type: VARCHAR(50) [NOT NULL]
  +status: VARCHAR(50) [DEFAULT 'draft']
  +created_at: TIMESTAMP [DEFAULT NOW()]
}

class "Call" as call <<Table>> {
  +id: UUID [PK]
  +campaign_id: UUID [FK]
  +phone: VARCHAR(20) [NOT NULL]
  +status: VARCHAR(50) [NOT NULL]
  +duration: INTEGER
  +created_at: TIMESTAMP [DEFAULT NOW()]
}

class "Score" as score <<Table>> {
  +id: UUID [PK]
  +call_id: UUID [FK]
  +score: DECIMAL(5,2) [NOT NULL]
  +comment: TEXT
  +created_at: TIMESTAMP [DEFAULT NOW()]
}

campaign "1" -- "N" call
call "1" -- "N" score
@enduml`
}

func apiMapExample() string {
	return `openapi: 3.0.3
info:
  title: Voice Campaign API
  version: 1.0.0
  description: API for managing voice campaigns
servers:
  - url: https://api.voiceplatform.ai/v1
    description: Production
paths:
  /campaigns:
    get:
      tags: [Campaigns]
      summary: List all campaigns
      operationId: listCampaigns
      security:
        - bearerAuth: []
      parameters:
        - name: limit
          in: query
          schema:
            type: integer
            default: 20
      responses:
        '200':
          description: List of campaigns
          content:
            application/json:
              schema:
                type: array
                items:
                  $ref: '#/components/schemas/Campaign'
    post:
      tags: [Campaigns]
      summary: Create a campaign
      operationId: createCampaign
      security:
        - bearerAuth: []
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/CreateCampaignRequest'
      responses:
        '201':
          description: Campaign created
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Campaign'
components:
  securitySchemes:
    bearerAuth:
      type: http
      scheme: bearer
      bearerFormat: JWT
  schemas:
    Campaign:
      type: object
      properties:
        id:
          type: string
          format: uuid
        name:
          type: string
        status:
          type: string
          enum: [draft, active, archived]
    CreateCampaignRequest:
      type: object
      required: [name]
      properties:
        name:
          type: string
        description:
          type: string`
}

func buildBestPracticesBlock(t PromptType) string {
	return "\n\n---\n" +
		c4BestPractices(t) +
		"\n" +
		c4GeneralRules() +
		"\n" +
		c4FewShot(t)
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
func truncateCode(code string, limit int) string {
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
func buildRepairPrompt(typeName, requirements, currentCode, renderError string) string {
	code := truncateCode(strings.TrimSpace(currentCode), 10000)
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
func buildRepairSpecPrompt(currentSpec, validationErrors, feedback string) string {
	spec := truncateCode(strings.TrimSpace(currentSpec), 12000)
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
func pumlEntityNames(code string) map[string]bool {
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
func entityLossRatio(before, after map[string]bool) float64 {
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
