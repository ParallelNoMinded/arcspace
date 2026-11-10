---
tags:
  - template
  - prd
  - work
  - ml
  - llm
status: draft
template_version: "1.4.0"
date: "YYYY-MM-DD"
---
# 01 PRD: [Service Name]

**Status:** Draft / In Review / Approved  
**Owner:** [Руководитель проекта]  
**Team Lead:** [Имя]  
**Stakeholders:** [Клиент / BDM / Аналитик / Delivery Team]  
**Related Docs:** [02 System Design], [03 ADR], [04 Service Spec]

---

## 1. Goal and Business Context (Цель и бизнес-контекст)

- **Business problem:** [Какую проблему решаем]
- **Service goal:** [Что должен дать сервис]
- **Why now:** [Почему это делаем сейчас]
- **Expected business effect:** [Какой эффект ожидаем]

## 2. Problem Statement (Формулировка проблемы)

- **Current state / As Is:** [Как процесс работает сейчас]
- **Main pain points:** [Где болит]
- **Why existing approach is insufficient:** [Почему текущего подхода недостаточно]
- **Why ML / LLM is needed:** [Почему нужен именно ML / LLM-подход]

## 3. Users and Use Cases (Пользователи и сценарии использования)

- **Primary users:** [Кто пользуется]
- **Secondary users:** [Кто влияет на процесс]
- **Internal users:** [Кто внутри команды или клиента работает с результатом]
- **Main use cases:** [3-5 основных сценариев]
- **Critical scenarios:** [Какие сценарии самые важные / рискованные]

### User Story Snapshot (Краткий user story-срез)

Используй 1-3 user stories, если нужно быстро связать бизнес-ценность, системное поведение и критерий полезности без ухода в backlog-детализацию.

| ID | Role / Context | Need | Value | High-Level Acceptance Note |
| :--- | :--- | :--- | :--- | :--- |
| US-01 | [Какой пользователь / потребитель результата] | [Что хочет получить] | [Зачем это нужно бизнесу / процессу] | [Как понять, что история закрыта на уровне PRD] |
| US-02 | [Какой пользователь / потребитель результата] | [Что хочет получить] | [Зачем это нужно бизнесу / процессу] | [Как понять, что история закрыта на уровне PRD] |

Story statement можно формулировать так:

`Как [роль / потребитель результата], я хочу [потребность / ожидаемый результат], чтобы [ценность / эффект для процесса или бизнеса].`

Если нужен более операционный формат для capability или внутреннего AI-сервиса, допустим и такой вариант:

`Чтобы [бизнес-ценность], сервис должен [наблюдаемое поведение] в условиях [контекст / ограничения].`

Наблюдаемое поведение и сценарии определяйте в `04 Service Spec` либо в основных OpenSpec specs. Метрики, датасеты и правило приёмки качества задавайте в `05 Evaluation Plan`. Здесь оставьте бизнес-цель и ссылки.

## 4. Scope and Non-Goals (Границы и что не входит)

### In Scope
- [Что входит]
- [Что входит]

### Out of Scope
- [Что не входит]
- [Что не входит]

## 5. Success Criteria and KPI (Критерии успеха и KPI)

| Category | Metric | Target | How Measured |
| :--- | :--- | :--- | :--- |
| Business | [Metric] | [Target] | [Source] |
| Quality | [Связь качества с бизнес-целью] | [Ссылка на критерий 05] | [Ссылка на метод 05] |
| Operations | [Metric] | [Target] | [Dashboard] |

## 6. Requirements Summary (Сводка требований)

### Functional Requirements
- [FR-01]
- [FR-02]
- [FR-03]

### Non-Functional Requirements
- **Latency / SLA:** [Target]
- **Security:** [Requirement]
- **Compliance:** [Requirement]
- **Availability:** [Target]

## 7. Assumptions and Constraints (Допущения и ограничения)

- [Допущение]
- [Ограничение]

| Open Item | Assumption / Missing Fact | Impact | Owner | Needed By |
| :--- | :--- | :--- | :--- | :--- |
| [ID] | [Что неизвестно; предположение помечено явно] | [Что нельзя подтвердить] | [Роль / TBD] | [Этап] |

## 8. Dependencies (Зависимости)

### Key Dependencies
- [Система / команда / поставщик данных]
- [Система / команда / поставщик данных]

## 9. Pilot / Release Acceptance (Критерии приемки пилота / релиза)

### Pilot Acceptance
- [Что считается успешным пилотом]
- [Какие KPI должны быть достигнуты]

### Release Acceptance
- [Что считается готовностью к production]
- [Какие условия обязательны для запуска]

### Final Sign-off
- **Who signs off:** [Кто принимает результат]
- **Approval format:** [Meeting / email / document approval]
