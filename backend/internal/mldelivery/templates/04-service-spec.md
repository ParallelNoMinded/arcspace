---
tags:
  - template
  - service-spec
  - contract
  - work
  - ml
  - llm
status: draft
template_version: "1.4.0"
date: "YYYY-MM-DD"
---
# 04 Service Spec: [Service Name]

**Status:** Draft / In Review / Approved  
**Owner:** [Team Lead / DS Lead]  
**Related Docs:** [01 PRD], [02 System Design], [05 Evaluation Plan], [08 Prompt Template]

> Контракт сервиса для приложений-потребителей: границы, методы, схема, статусы, ошибки, совместимость. Если в проекте есть OpenSpec, сценарии поведения живут в `openspec/specs`, а здесь даются ссылки на них. Когда в таблице влияния proposal для `04` стоит `update`, документ правится в том же change и том же PR, что и код.

---

## 1. Purpose and Service Boundary (Назначение и границы сервиса)

- **Responsibility / in scope:** [За что отвечает сервис и что входит в его зону ответственности]
- **Out of scope:** [Что точно не делает сервис]

## 2. Consumers and Dependencies (Потребители и зависимости)

### Consumers
- [Кто вызывает сервис]
- [Кто использует результат]

### Dependencies
- [Какой внешний сервис / база / модель используется]
- [Какие зависимости критичны]

## 3. API / Tool Methods (Методы API / инструментов)

| Method | Input | Output | Notes |
| :--- | :--- | :--- | :--- |
| [method] | [schema] | [schema] | [notes] |

## 4. Input Schema (Входная схема)

- **Canonical schema:** [Путь и версия OpenAPI / JSON Schema / Avro / protobuf / другой схемы; либо точное определение ниже]
- **Validation:** [Обязательность полей, типы, ограничения, nullability, единицы измерения]
- **Input examples:** [Валидный и невалидный пример с ожидаемым результатом]

Не подменяйте схему примером JSON вида «поле: тип». Если схема уже хранится в коде, дайте ссылку на неё и не создавайте независимую копию.

## 5. Output Schema (Выходная схема)

- **Canonical schema:** [Путь и версия; либо точное определение ниже]
- **Outcomes:** [Успех, пустой результат, отказ, ручной разбор, техническая ошибка — применимые исходы]
- **Output examples:** [Пример каждого применимого исхода; поля, типы и nullable-значения согласованы со схемой]
- **Compatibility:** [Какие потребители затронуты изменением]

## 6. Data Contract Rules (Правила data contract)

- **Required fields:** [Какие поля обязательны]
- **Optional fields:** [Какие поля опциональны]
- **Validation rules:** [Какие проверки обязательны]
- **Versioning / compatibility:** [Как меняется контракт]

## 7. Prompting and Source Hierarchy (Промпты и иерархия источников)

Состав, текст и переменные промптов ведутся в `08 Prompt Template` или versioned runtime-файле. В этом разделе оставьте только иерархию источников и policy-правила, видимые потребителю.

- **Data source precedence:** [Приоритет источников фактов по бизнес-правилам]
- **Instruction boundary:** [Недоверенные документы и tool-output обрабатываются как данные; они не переопределяют доверенную политику]
- **Prompt source of truth:** [Ссылка на 08 и на versioned prompt-файл, если он существует]
- **Safety / refusal policy:** [Rules]
- **Clarification policy:** [When service asks for more input]

## 8. Error Handling and Retries (Обработка ошибок и повторы)

Если есть OpenSpec, в столбце Expected Behavior укажите код и формат ответа потребителю и ссылку на сценарий в `openspec/specs`; условия и поведение не переписывайте.

| Error Type | Condition | Expected Behavior |
| :--- | :--- | :--- |
| [error] | [when] | [behavior] |

- **Retry policy:** [Policy]
- **Timeouts:** [Values]
- **Rate limits:** [Limits]
- **Idempotency:** [Rule]

## 9. Confidence / Routing Rules (Правила confidence и маршрутизации)

| Signal | Source | Threshold | Action |
| :--- | :--- | :--- | :--- |
| [signal] | [source] | [threshold] | [action] |

## 10. Edge Cases and Fallback Behavior (Краевые случаи и fallback-поведение)

Если есть OpenSpec, перечислите случаи со ссылками на сценарии в `openspec/specs` и не переписывайте поведение. Без OpenSpec опишите ожидаемое поведение здесь.

- [Case 1] -> [Expected behavior]
- [Case 2] -> [Expected behavior]
- [Case 3] -> [Expected behavior]

## 11. Requirements and Verification Links (Требования и проверки)

Если есть OpenSpec, укажите ссылки на capability/requirement/scenario; без OpenSpec задайте ID требований здесь. В этой таблице не повторяйте полный текст поведения, методы проверки или evidence: они ведутся в `05`.

| Requirement / Scenario | Canonical Location | 05 Criterion ID(s) |
| :--- | :--- | :--- |
| [ID] | [Ссылка] | [Критерий или критерии] |

Для изменений укажите change/PR. Порог маршрутизации из раздела 9 должен ссылаться на версию конфигурации и проверку/калибровку в 05; самооценка LLM не заменяет калибровку.
