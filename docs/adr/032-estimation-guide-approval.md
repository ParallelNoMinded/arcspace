# ADR-032: Руководство по оценке с одобрением правок калибровки

**Статус:** Accepted · **Дата:** 2026-10-09 · **Связано:** ADR-030, ADR-031 (заменяет п. 4 и Consequences ADR-031)

## Context

В ADR-031 Hermes по итогам калибровки сам дописывал «Уроки» и «Ориентиры экспертов»
в свой навык оценки. Правка применялась сразу и без проверки: прогон на ошибочных или
синтетических данных портил навык, следующая генерация шла уже по нему, откат — вручную
через том Hermes. Нужно, чтобы правила оценки менялись только с одобрения человека из ArcSpace.

## Decision

1. **Руководство по оценке хранит ArcSpace** (`estimation_guide_versions`): каждая версия —
   полный набор правил `{id R1…, section benchmarks|lessons, text, confirmations, confidence}`.
   Версия 1 засевается ориентирами первой сверки с «Долей» (раньше они были в навыке).
   id правил не переиспользуются.
2. **Генерация WBS**: `get_wbs_task` отдаёт `estimation_guide` (markdown) и `guide_version`;
   навык `arcspace-wbs-estimation` требует следовать руководству (оно важнее общих правил
   навыка). `submit_wbs(guide_version)` → `wbsGeneration.guideVersion`, видно над WBS.
3. **Калибровка предлагает, а не меняет**: `get_calibration_task` отдаёт текущие правила
   и решения по прошлым предложениям (не повторять отклонённое); `submit_calibration_report`
   принимает `proposals[]` — `add` (section, text) / `update` (rule_id, полный текст) /
   `remove` (rule_id) с `evidence` и `confidence`. ArcSpace проверяет их по текущей версии
   и сохраняет в `calibration_proposals` вместе с текстом правила «было».
4. **Решение человека** (раздел «Калибровка», роль developer): по каждому предложению —
   «Принять» (можно поправить формулировку), «Отклонить» (с причиной, её увидит Hermes).
   Принятие — новая версия руководства (`update` увеличивает счётчик подтверждений);
   запись версий сериализована advisory-блокировкой. Повторный анализ прогона заменяет
   только нерешённые предложения.
5. **Вкладка «Руководство по оценке»**: действующие правила, история версий (кто, когда,
   что изменено), просмотр любой версии и откат — новая версия с правилами выбранной.
6. **Hermes не меняет навыки и не ведёт память**: `skills.write_approval: true` (любая
   запись откладывается и не применяется), память выключена и убрана из инструментов;
   `hermes-init` при каждом запуске перезаписывает навыки `arcspace` из репозитория.

7. **Корректировка Hermes — только администраторам**: калибровка и руководство по оценке
   (`/api/calibration/*`, `/api/estimation-guide*` — роль admin, для остальных 403), пункт меню
   «Калибровка Hermes» скрыт. Генерация WBS через Hermes доступна всем.

## Consequences

- Знания об оценке — в одном месте, с историей и откатом; ошибочный прогон ничего не
  меняет, пока его предложения не приняты.
- Навыки Hermes — только порядок работы, меняются через репозиторий (MR).
- Видно, по какой версии руководства сгенерирована каждая WBS, — можно сравнивать
  оценки до и после правки и проверять правило на прошлых проектах (следующий шаг).
- Hermes больше не учится «сам»: без решения человека калибровка не влияет на оценки.

## Files Affected

- `backend/internal/api/estimation_guide.go` (+ тест), `calibration.go`, `mcp_arcspace.go`,
  `wbs_submission.go`, `internal/db/pool.go` (миграция `032_estimation_guide`), `cmd/server/routes.go`
- `frontend/src/components/calibration/{ProposalList,EstimationGuideView}.tsx`, `pages/CalibrationPage.tsx` (+ тест),
  `services/calibrationApi.ts`, `components/wbs/HermesGenerationNote.tsx`
- `deploy/hermes/config.yaml`, `deploy/hermes/skills/arcspace/*/SKILL.md`, `deploy/hermes/README.md`, `docker-compose.yml`
