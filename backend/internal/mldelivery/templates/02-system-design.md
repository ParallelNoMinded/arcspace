---
tags:
  - template
  - system-design
  - architecture
  - work
  - ml
  - llm
status: draft
template_version: "1.4.0"
date: "YYYY-MM-DD"
---
# 02 System Design Doc: [Service Name]

**Status:** Draft / In Review / Approved  
**Owner:** [Архитектор]  
**Team Lead:** [Имя]  
**Related Docs:** [01 PRD], [03 ADR], [04 Service Spec], [06 Delivery Plan], [08 Prompt Template]

---

## 1. Executive Summary (Краткое резюме)

> 3-5 предложений: что строим, зачем, каким способом и какие главные ограничения.

## 2. Context and Scope (Контекст и границы)

- **Business context:** [Контекст]
- **In scope:** [Что входит]
- **Out of scope:** [Что не входит]
- **Assumptions:** [Допущения]

## 3. Requirements Summary (Сводка требований)

- **Functional:** [Ссылка на 01 §6; укажите только ограничения реализации, влияющие на архитектуру]
- **NFR:** [Ссылка на 01 §6; архитектурные цели и последствия раскройте в применимых разделах 02]

## 4. Main Trade-offs (Ключевые компромиссы)

| Dimension | Choice | Benefit | Cost / Consequence |
| :--- | :--- | :--- | :--- |
| Accuracy vs Latency | [Choice] | [Benefit] | [Cost] |
| Simplicity vs Capability | [Choice] | [Benefit] | [Cost] |
| Build vs Buy | [Choice] | [Benefit] | [Cost] |
| Automation vs Human Review | [Choice] | [Benefit] | [Cost] |

## 5. Workload and Operating Model (Нагрузка и модель эксплуатации)

### 5.1 Input Profile

| Parameter | Value |
| :--- | :--- |
| Source Systems | [CRM / Email / API / Files / Chat] |
| Input Format | [Text / PDF / JSON / Audio / Image] |
| Average Size | [Value] |
| Peak Load | [Value] |
| Seasonality | [Есть / нет] |

### 5.2 Execution Model

- **Mode:** [Realtime / Async / Batch]
- **Trigger:** [API call / Schedule / Event]
- **Concurrency model:** [Queue / workers / parallel fan-out]
- **Retry policy:** [Policy]
- **Idempotency strategy:** [Strategy]
- **Early exit conditions:** [Conditions]

### 5.3 Service Levels

| SLI | SLO | Notes |
| :--- | :--- | :--- |
| Availability | [Target] | |
| End-to-end latency | [Target] | |
| Human review rate | [Target] | |
| Validation pass rate | [Target] | |

## 6. Architecture Overview (Обзор архитектуры)

### 6.1 High-Level Diagram

```mermaid
graph TD
    U[User / Client] --> S[Service]
    S --> D[(Data / Storage)]
    S --> X[External Dependency]
```

### 6.2 Components

| Component | Responsibility | Criticality | Failure Impact | Owner | Notes |
| :--- | :--- | :--- | :--- | :--- | :--- |
| [Component] | [Role] | [Critical / Important / Optional] | [Impact of component failure] | [Team / Person] | [Additional context] |

### 6.2.1 [Component Name] — описание значимого компонента

Повторите этот подраздел только для компонентов, без которых нельзя понять решение. Не добавляйте обработку текста, retrieval, LLM или агента, если их нет в сервисе.

- **Responsibility:** [Задача и границы компонента]
- **Input / output:** [Ссылки на контракты из 04]
- **Processing:** [Ключевая логика и инварианты; псевдокод только при необходимости]
- **State / dependencies:** [Что хранит, от чего зависит]
- **Failure behavior:** [Как проявляется отказ; ссылка на 04 и 06]
- **Owner:** [Команда / роль]

### 6.3 Key Integrations

| Integration / Interface | Protocol / Type | Purpose / Responsibility | Criticality / Failure Impact |
| :--- | :--- | :--- | :--- |
| [System] | [REST / Queue / SDK] | [Purpose] | [Critical / Important; impact if unavailable] |

### 6.4 Deployment View

- **Deployment model:** [Cloud / On-prem / Hybrid]
- **Regions / residency:** [Data residency]
- **Environments:** [dev / stage / prod]

## 7. Key System Scenarios (Ключевые системные сценарии)

| Scenario | Trigger | Main Path | Involved Components | Fallback / Exception |
| :--- | :--- | :--- | :--- | :--- |
| [Scenario] | [Trigger] | [Main path] | [Components] | [Fallback] |

## 8. Data Flow (Потоки данных)

### Main Runtime Flow
1. [Step 1]
2. [Step 2]
3. [Step 3]

### Supporting Flows
- [Ingestion / Batch / Feedback / Retraining]

### Main Sequence (Основной сценарий)

```mermaid
sequenceDiagram
    participant U as User / Source
    participant S as Service
    participant D as Data / Context Layer
    participant L as Model / Decision Logic
    participant V as Validator

    U->>S: Request
    S->>D: Fetch context / data
    D-->>S: Context / records
    S->>L: Model input / context
    L-->>S: Output
    S->>V: Validate
    V-->>S: Pass / Retry / Reject
    S-->>U: Final response
```

## 9. ML / LLM Design (ML / LLM дизайн)

Заполняйте применимые подразделы. Для классической ML-модели фиксируйте признаки, обучение/инференс и model artifact; для LLM — также prompt/config и retrieval, если он есть.

### 9.1 Task Decomposition

| Step | Purpose | Deterministic or AI | Output |
| :--- | :--- | :--- | :--- |
| [Step] | [Purpose] | [AI / Deterministic] | [Output] |

### 9.2 Model Strategy

| Use Case | Primary Model | Fallback Model | Why |
| :--- | :--- | :--- | :--- |
| [Task] | [Model] | [Model] | [Reason] |

### 9.3 Prompting Strategy

- **Prompting approach:** [How prompting is organized]
- **Source authority:** [Какие источники содержат данные; какие доверенные правила управляют обработкой. Данные retrieval/tool-output не задают новые инструкции]
- **Structured output:** [Schema / validation]
- **Human review / clarification:** [When needed]

### 9.4 Confidence and Routing

| Signal | Source | Threshold | Action |
| :--- | :--- | :--- | :--- |
| [Signal] | [Source] | [Threshold or link to versioned config] | [Action] |

Для вероятностного сигнала укажите способ калибровки и проверку в 05. Самооценку уверенности LLM не считать калиброванной вероятностью.

## 10. Reliability and Degradation (Надежность и деградационные режимы)

- **Fallback behavior:** [Что делаем при проблемах]
- **Failure modes:** [Основные сбои]
- **Recovery path:** [Как восстанавливаемся]
- **Blast radius:** [Что ломается при сбое]
- **Degradation scope:** [Что можно временно отключить]

## 11. Open Questions and Review Notes (Открытые вопросы и заметки ревью)

### Open Questions
- [Question]
- [Question]

### Review Notes
- [Security / QA / Platform / DS review notes]

## 12. Operations Summary (Сводка по эксплуатации)

- **Observability needs:** [Метрики / логи / алерты]
- **Security considerations:** [Ссылка на 07 Security Note]
- **Operational handoff:** [Ссылка на краткий блок в 06 и существующую инструкцию сопровождения, если она есть]
