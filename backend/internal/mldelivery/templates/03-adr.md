---
tags:
  - template
  - adr
  - architecture
  - work
status: draft
template_version: "1.4.0"
date: "YYYY-MM-DD"
---
# 03 ADR-[ID]: [Decision Title]

**Status:** Draft / Proposed / Approved / Superseded / Deprecated  
**Owner:** [Архитектор]  
**Decision Date:** [YYYY-MM-DD]  
**Related Docs:** [02 System Design], [04 Service Spec]

---

## Metadata

| Field | Value |
| :--- | :--- |
| Business Task | [Какую задачу решает это решение] |
| Initiator | [Кто инициировал] |
| Stakeholders | [Кто затронут решением] |

---

## 1. Context (Контекст)

- [Почему решение понадобилось]
- [Какое ограничение или проблема есть сейчас]
- [Какие требования на это влияют]

### Decision Drivers (Факторы выбора)

- [Что критично для выбора]
- [Какой главный риск нужно снять]
- [Какой компромисс допустим]

## 2. Alternatives Considered (Рассмотренные альтернативы)

### Option A: [Name]
- **Summary:** [Кратко]
- **Pros:** [Плюсы]
- **Cons:** [Минусы]
- **Why not chosen:** [Почему не выбрали]

### Option B: [Name]
- **Summary:** [Кратко]
- **Pros:** [Плюсы]
- **Cons:** [Минусы]
- **Why not chosen:** [Почему не выбрали]

## 3. Decision (Принятое решение)

- **Chosen option:** [Что выбрали]
- **Decision statement:** [Короткая формулировка решения]

### Key Rationale (Ключевая логика выбора)

- [Почему выбранный вариант лучше альтернатив]
- [Какие требования он закрывает лучше всего]
- [Какая слабая сторона у него остается]

## 4. Chosen Architecture Slice (Архитектурный срез выбранного решения)

### High-Level View

```mermaid
graph TD
    A[Client / Upstream] --> B[Chosen Component]
    B --> C[Storage / Context / Model]
    B --> D[Other Impacted Component]
```

### Impacted Components

| Component / Flow | What Changes | Why It Matters | Related Contract / Data / Prompt / Storage / Operations |
| :--- | :--- | :--- | :--- |
| [Component or flow] | [Change] | [Reason] | [Affected areas or N/A] |

### Key Flow

1. [Step 1 of the chosen architecture]
2. [Step 2 of the chosen architecture]
3. [Step 3 of the chosen architecture]

## 5. Consequences (Последствия)

### Positive
- [Что выигрываем]

### Negative / Trade-offs
- [Чем платим]

## 6. Risks and Mitigations (Риски и митигации)

- [Риски и митигации]

## 7. Links to Impacted Documents (Связанные и затронутые документы)

- [Какой документ нужно обновить]
- [Какой контракт / design / delivery plan затронут]

## 8. Lifecycle (Жизненный цикл решения)

- **Supersedes / superseded by:** [ID и ссылка, если применимо]
- **Review evidence:** [Ссылка на review; дату и автора см. в таблице истории]

Принятое решение не переписывать задним числом: при пересмотре создайте новый ADR и свяжите его с предыдущим.

| Date | Status | Change | Author |
| :--- | :--- | :--- | :--- |
| [Date] | Proposed | [Description] | [Name] |
