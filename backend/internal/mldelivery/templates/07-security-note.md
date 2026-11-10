---
tags:
  - template
  - security
  - compliance
  - work
status: draft
template_version: "1.4.0"
date: "YYYY-MM-DD"
---
# 07 Security Note: [Service Name]

**Статус:** Draft / In Review / Approved  
**Owner:** [Архитектор / DevOps]  
**Связанные документы:** [01 PRD], [02 System Design], [06 Delivery Plan], [08 Prompt Template]

---

## 1. Data Sensitivity (Чувствительность данных)

- **PII / sensitive data:** [Что считается чувствительным]
- **Data sources:** [Откуда данные приходят]
- **Data consumers:** [Кто их читает]

## 2. Storage and Retention (Хранение и retention)

- **Where stored:** [Storage]
- **Retention policy:** [Сроки]
- **Deletion / cleanup:** [Как удаляется]

## 3. Access Model (Модель доступа)

- **Who has access:** [Роли]
- **How access is granted and reviewed:** [RBAC / manual / IAM; кто выдаёт, пересматривает и отзывает доступ]
- **Auditability / monitoring:** [Что логируется и какие события/сигналы контролируются]

## 4. Logging Restrictions (Ограничения на логирование)

- **What may be logged:** [Что можно логировать]
- **What must not be logged:** [Что нельзя логировать]
- **Masking / redaction rules:** [Какие правила маскирования действуют]

## 5. Vendor and Compliance Constraints (Ограничения по вендорам и compliance)

- **External vendors:** [OpenAI / cloud / etc.]
- **Allowed / restricted data:** [Rules]
- **Applicable obligations:** [Подтверждённые внутренние/внешние требования, источник и reviewer; не утверждать соответствие без проверки]

## 6. Security Controls (Контроли безопасности)

- **Encryption:** [At rest / in transit]
- **Secrets management:** [Как хранятся секреты]

## 7. Risks and Mitigations (Риски и митигации)

| Risk | Impact | Mitigation |
| :--- | :--- | :--- |
| [Risk] | [Impact] | [Mitigation] |

## 8. ML / LLM Trust Boundaries (По применимости)

- **Retrieval / tools / tenant boundaries:** [Где проверяются права на данные и инструменты]
- **Untrusted content:** [Документы и tool-output не переопределяют доверенные инструкции; какие проверки это подтверждают]
- **Agent actions:** [Если агент выполняет действия: разрешённые операции, полномочия, ограничения и наблюдаемость]
- **Vendor data lifecycle:** [Какие данные покидают контур, где хранятся, используются ли для обучения; подтверждённые условия поставщика / TBD]
- **Evidence:** [Проверки доступа, логирования и применимых границ; ссылка на отчёт / not-run]

Заполняйте применимые пункты. Отсутствие LLM не отменяет ограничения на данные классической ML-системы.
