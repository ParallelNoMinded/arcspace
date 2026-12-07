---
tags:
  - template
  - delivery
  - rollout
  - work
status: draft
template_version: "1.4.0"
date: "YYYY-MM-DD"
---
# 06 Delivery Plan: [Service Name]

**Status:** Draft / In Review / Approved  
**Owner:** [Team Lead]  
**Related Docs:** [02 System Design], [05 Evaluation Plan], [07 Security Note — по применимости]

---

## 1. Delivery Scope (Объем поставки)

- **Target release:** [Дата / этап]
- **What is being delivered:** [Что конкретно отдаем]
- **Out of scope for this delivery:** [Что в эту поставку не входит]

## 2. Workstreams and Owners (Потоки работ и владельцы)

| Workstream | Owner | Scope | Dependency |
| :--- | :--- | :--- | :--- |
| [Backend] | [Owner] | [Scope] | [Dependency] |

## 3. Dependency Map (Карта зависимостей)

| Dependency | Type | Owner | Impact if Delayed |
| :--- | :--- | :--- | :--- |
| [Dependency] | [Internal / External] | [Owner] | [Impact] |

## 4. Rollout Plan (План rollout)

1. [Step 1]
2. [Step 2]
3. [Step 3]

## 5. Risks and Blockers (Риски и блокеры)

| Risk | Impact | Mitigation | Owner |
| :--- | :--- | :--- | :--- |
| [Risk] | [High/Med/Low] | [Action] | [Name] |

## 6. Readiness Checklist (Чеклист готовности)

- [ ] Архитектура согласована
- [ ] Контракты зафиксированы
- [ ] Все назначенные методы из 05 подтверждены evidence на выпускаемую ревизию и review
- [ ] Интеграции готовы
- [ ] Владельцы назначены
- [ ] Применимые ограничения 07 выполнены; для LLM зафиксирована версия 08
- [ ] Проверены остановка rollout, восстановление и совместимость потребителей

## 7. Migration / Transition Notes (Заметки по миграции / переходу)

- [Нужна ли миграция]
- [Какой переходный режим]
- [Что нужно сделать до cutover]

## 8. Open Questions (Открытые вопросы)

- [Question]
- [Question]

## 9. Release Evidence and Decision (Доказательства и решение)

| Candidate / Revision | Evidence from 05 | Reviewer / Date | Decision | Blocking Items |
| :--- | :--- | :--- | :--- | :--- |
| [Код + model/prompt/data/config versions по применимости] | [Отчёты назначенных методов / not-run] | [Имя / TBD] | [not-assessed / go / no-go] | [Пробелы] |

Документация может быть готова к реализации до выполнения проверок. Допуск к релизу требует выполненных проверок по 05; критерии не пересоздавайте в этом документе. Решение и reviewer заполняются только по фактическому review.

Фактические версии выпускаемого кандидата сохраняются здесь или в неизменяемом связанном отчёте. Ссылка на текущий shared-контекст не заменяет эту запись.

## 10. Rollback / Safe Stop (Откат или безопасная остановка)

- **Trigger / observation window:** [Какие сигналы останавливают rollout; ссылка на блок сопровождения в 06]
- **Responsible / authority:** [Кто может остановить или откатить]
- **Known-good versions:** [Код, модель, промпт, конфигурация, индекс/данные по применимости]
- **Procedure:** [Выполнимые шаги и зависимости; совместимость схем/миграций]
- **If rollback is impossible:** [Резервный процесс / безопасное прекращение обработки]
- **Verification:** [Как подтверждаем восстановление; дата rehearsal / not-run]

## 11. Operational Handoff (Короткая передача в сопровождение)

- **Receiving team / contact:** [Кто принимает сервис; контакт или канал]
- **Where to observe:** [Dashboard / основные сигналы и логи; кто реагирует на проблему]
- **Stop / restore:** [Ссылка на процедуру раздела 10; не повторять её здесь]
- **Existing operational instructions:** [Ссылка на инструкцию разработки/DevOps, если она уже есть; иначе N/A]

Отдельный Runbook в этот набор не входит. Подробную инструкцию сопровождения ведёт использующая её команда по реальной необходимости.
