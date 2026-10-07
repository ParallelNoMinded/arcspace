# Changelog

## [Unreleased]

### Changed
- **WBS из PRD генерируется как в Доле (ADR-026)**: фазы из PRD больше не сворачиваются в одну «Прессейл». Вместо двух вызовов (извлечение с плоской схемой и подсказкой «фазы — обычно просто «Прессейл»», затем синтез) — один вызов с промптом Доли, перенесённым побайтово (`wbs_prd_dolya.go`): модель сама определяет, есть ли в PRD структура, сохраняет исходные названия фаз/эпиков/историй и все критерии приёмки дословно; отвечает вложенной схемой `phases → epics → stories`, а id и связи проставляет код. PRD передаётся целиком (до 60 000 символов) без предварительного сжатия, JSON-режим ответа с повтором без него для провайдеров, которые его не поддерживают. Удалены промпты `PTWbsExtract`/`PTWbsSynthesize` и `validateWBSStructure`.
- **WBS в стиле ArcSpace, только Дерево и Таблица (ADR-026)**: вид Outline удалён (`components/wbs/outline/*`), по умолчанию открывается Дерево; сохранённый режим `outline` в `localStorage` (`wbs-view-mode`) мигрирует в `tree`. Дерево, таблица, шапка с итогами, тулбар (генерация, экспорт, «В Долю», «В GitLab»), диалоги и примитивы `components/wbs/ui` переоформлены токенами дизайн-системы ArcSpace (`--bg-*`, `--text-*`, `--accent*`, `.badge-*`, моно-капс подписи) и корректны в тёмной и светлой темах; итоги по уровням выровнены в колонки. Таблица ag-grid переведена на Theming API (`themeQuartz.withParams` с CSS-переменными темы вместо легаси alpine), уровни строк подсвечены токенами. Блок переопределения палитры `.wbs-dolya` удалён из `index.css`. Логика, DnD, автосохранение, шорткаты таблицы и данные не менялись.
- **WBS идентична Доле (ADR-026)**: вкладка WBS заменена на редактор из project-estimator — три вида (Outline по умолчанию: inline-редактирование, Enter/Tab/Delete/↑↓/Alt-шорткаты, панель деталей с рисками; Дерево: DnD с переносом между родителями, WBS-коды 1.2.3.4, итоги часов/стоимости по уровням, клонирование, копирование фазы/эпика в другой проект; Таблица на ag-grid), те же поля (в т.ч. «Допущения» эпика) и формулы стоимости Доли (`customRate ?? ставка роли`, множители рисков по уровням). Правки сохраняются автоматически (`PUT wbs-flat`), кнопка «В БД» убрана. Генерация задач, экспорт, «В Долю» и «В GitLab» сохранены.
- **Роли Доли в каталоге arcspace (ADR-026)**: добавлены роли из project-estimator со ставками Доли — Старший архитектор 9000, Старший бэкенд-разработчик 7000, Старший фронтенд-разработчик 6500, Head of PMs 8000 ₽/ч и управленческие роли со ставкой 0 (CEO, Head of Division, Head of Delivery, Head of Architect, Head of BDMs, BDM, Финансы, Board). Роли есть в выборе роли задачи, в расчёте, экспорте и push в Долю; ИИ при генерации может назначать старшие исполнительские роли; синонимы распознают и английские названия ролей Доли. Ставки базовых 10 ролей не менялись.
- **Push в Долю передаёт больше данных (ADR-026)**: риски узлов (`POST /api/risks` после задач, привязка к id узлов в Доле, значения приводятся к ограничениям схемы Доли, id рисков — в `estimatorMapping.risks`), даты фазы, допущения эпика, сложность истории, критерии/ограничения, своя ставка, множитель риска и даты задачи.
- **Две роли вместо четырёх: developer + admin (ADR-024)**: удалены `viewer`/`architect`/`catalog_editor` из `auth.go`, всех гейтов `routes.go`, `auth_test.go` и фронтенд-проверок (`Header`, `DashboardPage`, `AgentPage`, `ProviderSelectPage`); `DefaultRole = developer`. Миграция `029_roles_two`: существующие не-админы → `developer`, CHECK/DEFAULT сужены до `('developer','admin')`. Сметные роли и `architectName` не затронуты.
- **ProviderSelectPage для разработчика (ADR-024)**: встроенные карточки провайдеров видны только админу; разработчик видит «Добавить своего провайдера», «Мои ключи» (свои записи + удаление + выбор кликом, включая кастомные провайдеры) и список общих моделей. Ключ разработчика пишется только в его personal vault (POST/PATCH без Share); Share — только админ. `handleProceed` больше не шлёт пустой PATCH. Удалены лишние тексты (подзаголовок, абзац про личный ключ, футер `PRD:`).
- **Доступ viewer к агентскому чату с общим openrouter**: гейты ролей для `/api/fcc/v1/messages`, `/api/fcc/v1/messages/count_tokens` и `/api/agent/sessions` снижены с architect до viewer; `/api/agent/claude-md` (чтение) — до viewer (запись осталась architect+). Сессии по-прежнему скоупены по email, admin-инструменты фильтруются по роли.
- **Отображение и привязка модели в чате**: GET `/api/fcc/providers` теперь возвращает `effectiveModel` (модель из vault пользователя → env-модель), в каталоге провайдеров, в меню выбора модели и на странице Provider Select показывается фактическая модель, а не `provider/model` из конфига (напр. `openrouter/free` вместо устаревшего `anthropic/claude-opus-5`). Выбранная в UI модель автоматически привязывается к сессии агента (изменение модели в интерфейсе активнее ранее сохранённой), начиная с первой отправки/нового треда.
- **Админ-управление пользовательскими ключами (vault)**: `PUT/POST /api/admin/vault/{owner}/{provider}` — выдача/замена ключа любому пользователю (с моделью по умолчанию, `DELETE` отзывал ключ и раньше); новый раздел «Ключи пользователей» в навигации (admin-only) с таблицей записей (личные/глобальные, маска последних 4 символов) и формой выдачи (выбор пользователя из `/api/admin/users`, провайдера из каталога, ключ и модель).
- **Диагностика upstream-ошибок кастомных openai-совместимых провайдеров**: ошибки `go-openai` теперь оборачиваются с именем провайдера, HTTP-статусом провайдера и разобранным hint из тела ответа (`upstreamErrorHint`) — и в не-стриминговом, и в стриминговом пути (включая mid-stream обрывы). Метрики/спаны регистрируют исходную ошибку.
- **Чистка legacy-кода БД**: удалён мёртвый `db.FetchAICredentials`, запрашивавший несуществующую таблицу `vault.secrets` (при каждом старте логировалось «vault offline, using env keys»); `db/supabase.go` переименован в `db/pool.go` — пул PostgreSQL без намёка на Supabase (нормативные каталоги по-прежнему ходят в Supabase REST).

- **GPU-калькулятор v5 — рефакторинг gpucalc на модульную архитектуру со стратегиями внимания, мультинода PP, guardrails и graceful auto-remediation**: пакет реорганизован в `model_spec.go` / `hf_normalizer.go` / `attention.go` / `physics.go` / `solver.go` / `calculator.go`. **Стратегии внимания (Strategy Pattern)**: `standard_gqa`, `sliding_window` (SWA: full·seq + windowed·min(window, seq)), `mla` (DeepSeek: латент kv_lora_rank+rope без ×2), `linear_hybrid` (Qwen3-Next/GatedDeltaNet, Jamba: классический KV только у full-attention слоёв + константное рекуррентное состояние линейных слоёв — не растёт с контекстом). HF-import захватывает рекуррентное состояние `linear_num_value_heads·linear_value_head_dim·linear_key_head_dim` из config.json. **Pipeline Parallelism (мультинода)**: когда веса+overhead не помещаются в одну ноду при TP=8 (MiniMax-M3 427B), солвер перебирает (TP=8, PP=2/4) с учётом пузыря 1F1B (ppEff 0.95/0.90) и честно предупреждает, что межузловые коммуникации не моделируются. **Guardrails задержки**: без пользовательского SLA батч не раздувается за пределы капа профиля — latency ≤10 c (чат), throughput ≤20 c (RAG); knee-of-throughput отбрасывает батч, дающий прирост RPS <3% при росте задержки >15%. **Graceful auto-remediation вместо экрана с нулями**: при Feasible=false солвер возвращает `RemediationAdvice` (MinGPUsNeeded, SuggestedTopology, QuantizationAlternative FP8/INT4, Reason). Физика: десятичная BW (ГБ/с ×10⁹, прежний ×1024³ завышал decode на 7.4%); decode-шаг MoE читает shared + routed·(1−(1−k/E)^B) + KV·B; `TotalOutputTPS ≡ clusterRPS·OutTokens` (сквозной поток учитывает TTFT). DTO дополнены (`pipeline_parallel`, `remediation`) без ломки существующих полей. Миграция `015_gpu_calc_v5` (инлайн 027): `linear_state_per_layer`. Тесты: +уровень DoD (MoE-префилл ≤300 мс на TP=2, SWA <MHA, MLA ≤70 КБ/токен, MiniMax-M3 FP16→FP8 на те же 8 GPU, тождество TotalTPS) и регресс SWA/MoE/dense/бюджет.
- **GPU-калькулятор v4.2 — совместный подбор TP и батча вместо «первого влезшего»**: старый алгоритм брал минимальный TP, где помещаются веса (для 51.75 GiB весов — TP=1), упирался KV-кэшем в maxBatch=7 и добирал нагрузку только репликами — синтетический профиль получал 21×A100 / 29.4 c при том, что собственные формулы допускали 10 GPU (TP=2) и 8 GPU при бюджете. Теперь sizeModel перебирает допустимые (TP ∈ {1,2,4,8}, делящие KV-головы; батч 1..профиль) и выбирает: покрыть RPS → минимизировать GPU → минимальная latency; при бюджете, не покрывающем RPS, максимизирует ёмкость и честно пишет «покрывает X из Y RPS» (раньше при бюджете 8 выбирал 8×TP=1 = 1.91 RPS вместо доступных 4.72). Феасибилити: батч больше VRAM-лимита отбрасывает кандидата вместо молчаливого maxBatch=1; полная недопустимость — отдельный warning. Альтернативы квантования считаются через тот же оптимизатор; «SLA ok» показывается только при заданном SLA (иначе зелёная карточка выглядела как гарантия), в UI добавлен красный бейдж «SLA нарушен». Тесты: регресс-тесты на 21 GPU и бюджет 8 (синтетический профиль 51.75 GiB: 21→10 GPU без бюджета, 4.72 RPS вместо 1.91 при бюджете), физические сравнения (SWA/MoE/dense, батч/TPOT) переведены на фиксированную топологию — сравнение разных выбранных кластеров было некорректно по построению. Ограничение: формулы остались оценочными (prefill только первого запроса, единый quant для весов и KV), выбор оптимален в пределах сетки кандидатов, не на железе.
- **GPU-калькулятор v4.1 — MoE-модель decode-трафика + UX хранилища ключей**: живой кейс Qwen3.6-35B-A3B (256 экспертов, 8/токен) считался dense — движок предполагал чтение всех 67 ГиБ весов каждым шагом decode: 8× A100 / 21.1 c / 27.6 ток/с. Теперь decode-трафик шага = shared + routed·(1−(1−k/E)^B) + KV·B: на батче 32 затрагивается ≈64% routed-весов, на батче 8 ≈23% (поток на пользователя кратно выше), B=1 читает ровно активные параметры (~5× легче dense-предположения). TTFT — по активным параметрам (строки каталога до v4.1 имели active_params=0 → завышение 10×: 2.57 c вместо 0.22 c). Миграция 013_gpu_calc_v41 (инлайн 026): num_experts, experts_per_tok, shared_params (0 = dense); HF-import захватывает num_experts/num_experts_per_tok из text_config и вычисляет shared ≈ 12·h²·L; бейдж модели «MoE 256×8». Ожидание для кейса (5 RPS, throughput, A100): 6× A100 (TP=2, 3 реплики) / ~14.5 c / ~36 ток/с; путь вниз — карточки альтернатив квантования (INT4 → 2 GPU). UI: панель «Мои ключи» свёрнута по умолчанию, скрыта для viewer (раньше — молчаливый 403 при сохранении) и при отключённом vault (503), бейдж «глобальный» → «общий (админ)» с tooltip о приоритете личного ключа, ошибки сохранения различают 401 (SSO-сессия) / 403 (нужна роль architect) / 503 (задайте VAULT_MASTER_KEY). Тесты: +4 юнит (MoE-трафик на батчах 32/8 против dense, acceptance Qwen3.6-A3B: TP=2, ≤8 GPU, <18 c, TTFT ≤0.5, dense-фолбэк строк каталога без MoE-полей, парсер num_experts/per_tok).
- **GPU-калькулятор v4 — современные архитектуры внимания + стратегия внедрения под заданный RPS**: живой кейс google/gemma-4-31B-it (FP16, ctx 8192, 5 RPS) требовал 28x A100 80GB — движок считал KV-кэш по формуле полного внимания, игнорируя sliding-window (у Gemma 50 из 60 слоёв оконные, окно 1024 — завышение KV в 3.8×, каскад: maxBatch 12→replicas 14). Теперь: **SWA** (слой-токены = full·seq + windowed·min(window, seq)), **MLA** (DeepSeek: латент kv_lora_rank+rope на токен/слой без ×2 — иначе завышение ~57×), **MoE** (TTFT по активным параметрам: Qwen3-A3B ~3.3B из 30B — префилл честнее ~9×, VRAM по полным весам), **VRAM-margin 90%** под батч (аналог gpu_memory_utilization=0.9; было 99.8% занято и OOM-риск), **потери NCCL при TP** (tpEff 1.0/0.92/0.85/0.78 для TP 1/2/4/8), предупреждения: consumer-GPU без NVLink при TP≥2, высокая latency (>15 c), превышение бюджета. Новое: **бюджет max_gpus** (при превышении конфигурация урезается с честным разрывом RPS), **DeploymentStrategy** (поэтапный план: этап 1 → цена масштабирования GPU на 1 RPS → итог/автоскейлинг по KV-util; варианты закрытия разрыва: квантование, сокращение контекста, асинхронная очередь, prefix-кэш, спекулятивный декодинг, H100-класс), **QuantAlternatives** (карточки «а если квантовать» FP8/INT4: GPU/latency/поток/RPS/влезает-в-бюджет/SLA), бейджи моделей SWA/MoE/MLA в каталоге. Миграция 012_gpu_calc_v4 (инлайн 025): sliding_window, full_attn_layers, active_params, mla_kv_per_token (0 = dense с полным вниманием); HF-import парсит text_config.layer_types/sliding_window/num_experts(+per_tok)/kv_lora_rank (фолбэк без layer_types — все слои полные, консервативно). Seed-моделям заданы явные дефолты профиля (5 RPS / 8192 ctx — явные нули обходили DEFAULT БД и включали скрытые фолбэки). MCP-тулза: max_gpus. Тесты: +7 юнит (Gemma-acceptance ≤14 GPU и честный latency-warning вместо 28, MoE-TTFT ≥5×, MLA-формула ~57× выигрыш, tpEff-таблица, бюджет+стратегия+альтернативы, стратегия без бюджета, SWA-формула 3.78×) + 2 юнит-парсера (Gemma text_config, MLA) + live HF (Gemma: SWA=1024/10 full-слоёв; Qwen3-A3B: active_params; DeepSeek: MLA=576); итог 14 юнит + 9 live.
- **GPU-калькулятор v3 — физическая модель TTFT/TPOT вместо закона Литтла на входе (рефакторинг gpucalc)**: старая модель принимала AvgLatency как вход (для Qwen2.5-32B FP16 при 5 RPS требовала 168x A100 80GB — завышение ~20x). Теперь задержка — следствие физики инференса: префилл TTFT = 2·Params·Ctx/(TP·TFLOPS·MFU) (compute-bound, MFU 0.40), decode TPOT(B) = (WeightsBytes/TP + KVPerSeqBytes·B/TP)/(BandwidthBytesSec·MBU) (memory-bound, MBU 0.65), Latency = TTFT + OutputTokens·TPOT, ёмкость реплики = B/Latency, реплики закрывают целевые RPS, число занятых реплик = ceil(concurrency/B) — простаивающие больше не попадают в смету (регресс-тест фиксирует ≤ 12 GPU вместо 168). TP только степени двойки {1,2,4,8}, делящая KV-головы нацело; рабочий батч по профилю (latency ≤ 8, throughput ≤ 32); Speed-of-Light Gate предупреждает о физически недостижимом SLA вместо раздувания кластера. Миграция 011_gpu_calc_v2: колонки tflops_fp16/tflops_fp8 + исправление bandwidth существующих GPU (A100 считалась 1000 ГБ/с из-за NULL-дефолта миграции 010 — занижение вдвое; теперь 2039/312, H100 3350/989/1978, L40S 864/366/733, 4090 1008/165/330) + SET NOT NULL. HF-import: приоритет config.num_parameters над байтами safetensors (для FP8-чекпоинтов params завышались до 2x), дефолты профиля нагрузки при импорте (5 RPS / ctx 8192), поддержка сокращённой записи owner/model. UI — двухколоночный инженерный дашборд: карточки моделей, квантование FP16/FP8/INT4, слайдер RPS и чипы контекста/ответа, профили Low Latency/Throughput, SLA-порог с локаль-стойким парсингом (запятая), выбор GPU, hero-карточка топологии, TTFT/TPOT/latency/поток, VRAM stack bar (веса/KV/оверхед/свободно), инженерные детали; вкладки Модели/GPU/HF-Import сохранены (в GPU добавлены TFLOPS). MCP-тулза get_calculator_results: avg_latency → output_tokens/mode/max_latency_sla. Тесты: calculator_test.go (7: регресс 168 GPU, монотонность B/TPOT, SLA-warning, кратность TP, профили батча, дефолты, warning о незаполненной архитектуре) + 8 live-тестов HF-import.- **GPU-калькулятор v2 — двухкритериальная модель (ТЗ п.3)**: раньше считалась только VRAM (веса + KV×ceil(RPS·latency) + overhead), поэтому рост latency раздувал KV-кэш одной GPU («странно: latency ↑ → GPU ↑»). Теперь, помимо VRAM-лимита батча (maxBatch(N) = (VRAM − (w+ov)/N)/(kv/N)), учитывается пропускная способность памяти GPU: `gpu_hardware.bandwidth_gb_s` (миграция `010_gpu_bandwidth`, seed: RTX 3090/4090 ≈ 936, A6000 ≈ 768, A100 ≈ 2039 ГБ/с); decode-скорость реплики `tokensPerSec(N,B) = BW/(w/(N·B) + kv/N)` — memory-bound, веса и KV шардятся тензорным параллелизмом (N ≤ 8); подбор минимального N по обоим критериям при реальном батче min(maxBatch, concurrency), недостающие RPS/конкурентность закрываются репликами (replicas). Результат: breakdown (KV/запрос, max batch, ток/с, RPS-потолок реплики, реплики, батч/реплику); UI — input «Токенов в ответе», поле BW в GPUsTab, пояснение закона Литтла; зелёным/янтарным подсвечивается, покрывает ли подобранная конфигурация targetRPS. Тесты: `calculator_test.go` (6 сценариев: закон Литтла, TP-шардинг VRAM, throughput-шардинг, реплики при жёстком VRAM, дефолты).
- **Мониторинг: observability-стек подключается и в нативном dev-режиме (ТЗ п.4)**: otel-collector публиковал OTLP-порты только внутри сети compose (`expose`), поэтому бэкенд, запущенный через `start-dev.ps1`, физически не мог отправлять трейсы/логи — все вкладки «Мониторинг» оставались пустыми. Теперь otel-collector публикует `4317/4318` на хост, Prometheus скрейпит и нативный бэкенд (`host.docker.internal:9090`), пустые состояния вкладок (Обзор/Jobs/LLM/Логи) содержат готовую инструкцию запуска стека и настройки `.env` (вкладка Jobs честно сообщает про доступ только для admin), в `manual/07-configuration.md` добавлен раздел «Наблюдаемость» с полной таблицей переменных и рецептом (`docker compose -f docker-compose.yml -f docker-compose.observability.yml up -d` + `GRAFANA_URL/PHOENIX_URL/TEMPO_URL/OTEL_EXPORTER_OTLP_ENDPOINT`).
- **Роль исполнителя в задачах: проставляется при генерации и передаётся в Долю (ТЗ п.1)**: push в Долю ставил всем задачам один `defaultRoleID`, игнорируя `roleName` задачи. Теперь `pushWBSTasks` маппит каноническую роль каждой задачи на roleId estimator'а (фолбэк на default для незнакомых ролей, warning в лог); роли, запрошенные у ИИ, нормализуются к каноническим (`wbs_roles.go`: словарь синонимов + эвристика по ключевым словам названия/описания для задач без роли — включая placeholder-задачи); промпт генерации задач требует roleName строго из списка 10 ролей; в CSV/Excel/PDF-экспорт WBS добавлена колонка «Роль» (ADR-008 обновлён); в WBS-редакторе задачи без роли показывают нейтральный бейдж «без роли». Тесты: `wbs_roles_test.go`.
- **Диагностика ошибок AI-чата (открытый вопрос «upstream error: 402»)**: причина 402 — модель из Vault-записи молча подменяла модель, выбранную в UI (прокси подставлял `userModel` из Vault безусловно). Теперь модель Vault применяется только если модель не указана явно в запросе (Claude Code CLI), а явный выбор `provider/model` из чата всегда приоритетен; ключ Vault по-прежнему приоритетнее env. Ошибка прокси (`upstream error: NNN`) теперь содержит фактические `provider`, `model`, источник ключа (`keySource: env | vault:last4`) и короткую причину из тела провайдера (`hint` — message/metadata.raw OpenRouter, обрезано до 300 символов); стриминговый путь стал проверять статус провайдера до `message_start` (раньше 402/429 «проглатывались» и чат получал пустой ответ). Фронтенд показывает всё это в сообщении об ошибке чата («Ошибка AI: … — модель/провайдер/ключ/hint»). Тесты: `upstream_error_test.go` (hint, last4).
- **Диаграммы рисовались чёрными/серыми линиями и текстом на тёмном фоне (особенно Sequence)**: блок skinparams темы инжектился сразу после `@startuml`, а включаемые ниже `!include <C4/…>` stdlib-стили C4-PlantUML перебивали наши цвета. Теперь DARK/LIGHT_SKINPARAMS вставляются после последнего `!include` (наши параметры гарантированно приоритетны) и расширены недостающими параметрами: `ArrowFontColor`, `DefaultFontColor`, `Title*`, `Legend*`, `CaptionFontColor`, `Header/FooterFontColor`, `SequenceLifeLine*` (линии жизни и activation-бары), `Box*`, `CircledCharacterFontColor` — палитры симметрично подобраны для тёмной и светлой тем.

### Added
- **Риски на узлах WBS (ADR-026)**: риски фазы/эпика/истории/задачи (тип, влияние, вероятность, множитель) хранятся в `result.wbsRisks` и учитываются в стоимости; риски удалённых узлов чистятся на сервере.
- **Постоянные ссылки на проекты и шаринг (ADR-025)**: у каждого проекта теперь свой адрес `/p/<id>` — его можно открыть напрямую, обновить страницу (F5) и пользоваться кнопками «назад/вперёд» браузера без сброса на лендинг. В шапке проекта появилась кнопка «Поделиться»: она копирует ссылку, которую откроет любой коллега, вошедший через SSO. Навигация переведена на клиентский роутинг; deep link по прямой ссылке работает за счёт SPA-fallback на бэкенде.
- **Живая проверка ключа провайдера (ADR-024)**: новый `POST /api/fcc/providers/{name}/test` (доступ developer+) — минимальный completion-запрос (`MaxTokens=1`, таймаут 90с), ключ сначала из personal vault вызывающего, иначе глобальный; ответ всегда 200 + `{ok, model?, latencyMs?, error?}`. На карточке провайдера кнопка «Проверить» с результатом.
- **Маркер версии сборки**: новый публичный `GET /api/version` отдаёт коммит и время сборки из `debug.ReadBuildInfo`; фронт пишет их в консоль при старте (`[arcspace] backend ...`) — всегда видно, какой код реально обслуживает прод.

### Fixed
- **Белый экран / не работала навигация из проекта (логотип, «Список проектов»)**: дашборд уходил в бесконечный цикл рендера (React #185 «Maximum update depth exceeded») и падал в ErrorBoundary, из-за чего клики по логотипу и меню не срабатывали. Причина — `costSlide` в `DashboardPage` пересоздавался на каждом рендере и гонял эффект `useSlidesWithDiagrams`; проявлялось, когда загружен справочник нормативов (`totalTraditional > 0`), то есть на проде почти всегда. `costSlide`/`presentationSlides` мемоизированы, а хук `useSlidesWithDiagrams` теперь пересобирает слайды только при реальном изменении контента.
- **WBS пропадала после генерации**: общее автосохранение проекта (`PUT /api/projects/{id}` из `saveCurrentProjectData` — при генерации C3/Deploy/…-вкладок, перегенерации, переключении и закрытии вкладок проекта) отправляло снимок WBS из состояния анализа и затирало WBS в БД: после «Перегенерировать» снимок пуст, после «Сгенерировать задачи» в нём нет задач. Теперь фронт не шлёт `wbs*` в общий PUT, а бэкенд игнорирует `wbsPhases/wbsEpics/wbsStories/wbsTasks/wbsRisks` в этом PUT — WBS пишется только через `wbs-flat`. Кроме того, виды Outline (по умолчанию) и Таблица держали свою копию дерева и не перечитывали её после «Сгенерировать задачи» и загрузки с сервера — сгенерированная WBS не появлялась до перезагрузки страницы; теперь они обновляются по ревизии `wbs-store`.
- **Список проектов молча показывал пустоту**: `ProjectList` при загрузке/ошибке/пустом списке возвращал `null` — теперь видимые состояния (загрузка, текст ошибки с кнопкой «повторить», «проектов пока нет»). Добавлен навигационный регресс-тест (`App.navigation.test.tsx`: меню проектов, логотип).
- **Перегенерация deploy падала на многострочном JSON**: модели иногда кладут PlantUML с реальными переводами строк внутрь JSON-строки `pumlCode` — стандартный `Unmarshal` такое отвергает. Добавлен терпимый сканер (`parseC4Lenient`, регрессионный тест `TestParseC4Response_MultilineJSONString`).
- **Deploy-диаграммы рисовали AWS**: в инструкции deploy-промпта явно запрещены AWS/GCP/Azure — только Yandex Cloud и Cloud.ru.
- **Push в Долю ставил задачам роль по умолчанию (ADR-026)**: роли Доли сопоставлялись только по `name`, который в Доле английский («Analyst»), — теперь и по `labelRu`; в `roleId` уходит `internalId` (для PM/Team Lead `id` в `/api/roles` — slug, а не FK).
- **Первая генерация deploy/всех диаграмм могла падать при транзиентной ошибке провайдера**: `diagramProcessor` и `diagramAllProcessor` делали одну попытку и бросали ошибку/пропускали диаграмму. Теперь транзиентный сбой генерации ретраится один раз (пауза 500 мс) до обработки — разовый «первая попытка» 402/5xx провайдера больше не съедает задание.
- **SSO через Authentik**: в Docker Compose провайдер oauth2-proxy заменён с `gitlab` на `oidc`, чтобы новый вход использовал OIDC discovery, а не GitLab userinfo API (404 при callback приводил к 500). Для применения требуется пересоздать только oauth2-proxy и проверить новый вход; issuer должен быть задан через `OAUTH2_ISSUER_URL`. Секреты и настройки cookie не изменены.

- **Экспорт диаграмм выводился на непрозрачном фоне (то на белом, то на тёмном)**: PNG-экспорт в редакторе зависел от текущей темы (`skinparam BackgroundColor` «запекался» в SVG), а экспорт слайдов принудительно заливал фон `#ffffff`. Теперь все экспортные пути — PNG/SVG в редакторе, диаграммы в PPTX/PDF (`renderDiagramPng`) и PNG в GitLab-экспорте — всегда отдают прозрачный фон: `renderPuml` получил режим `transparent` (skinparam `BackgroundColor transparent` поверх блока темы), новый хелпер `services/svgExport.ts#prepareSvgForExport` снимает «запечённый» фон из SVG (style корня + полноэкранный rect), canvas больше не заливается белым; в GitLab-экспорте прозрачный фон инжектится только для рендера PNG (`.puml` в репозитории остаётся без изменений).

### Removed
- **Старый `WBSTreeEditor`** и неиспользуемые `domain/calculations.ts`, `domain/tree-builder.ts` (ADR-026); вместе со старым диалогом задачи убрана ручная привязка норматива.

## [0.9.1] — 2026-08-04

### Fixed
- **Агентский чат падал с «upstream error: 410»**: `ModelRouter.Resolve` игнорировал модель из запроса и подставлял env-модель, а для NVIDIA-моделей с вложенным слэшем обрезал префикс `nvidia/` — API отвечал 410 Gone. Теперь модель из запроса (`provider/model`) используется как есть, для провайдера NVIDIA имя нормализуется префиксом `nvidia/` (`mcp.NormalizeNvidiaModel`), а HTTP 410 добавлен в retryable-статусы — при снятой основной модели запрос фолбэчится на запасную (Model2) вместо 502.
- **Основная генерация работала только через фолбэк на другой провайдер**: `CompleteWithFallback` перебирал всех провайдеров, маскируя ту же проблему с bare-именами NVIDIA.
- **Названия сохранённых проектов не отображались**: `saved_projects` не хранила `title` — в списке «Сохранённые проекты» и на вкладках дашборда вместо названия показывался email автора или кусок требований. Добавлена колонка `title` (миграция `013_saved_projects_title`), воркер сохраняет `projectName` в `title` (авто-сейв и обновление по `projectId`), API принимает/возвращает `title` (для старых проектов — фолбэк на первые 60 символов требований), фронт показывает `title || author || "Без имени"`.
- **Экспорт WBS в «Долю» падал с 502 на длинных названиях**: API Доли (Pydantic) ограничивает `name` 200 символами, а имена фаз/эпиков/историй/тасок отправлялись как есть — при длинном названии падал весь экспорт («estimator status 400: too_big, maximum: 200»). Добавлен `truncateName` (усечение по рунам с многоточием, UTF-8-safe), применяется к имени проекта, фаз, эпиков, историй и тасок; для историй полное название переносится в `description`, если она пуста. Тесты: `estimator_export_test.go`.
- **AI-задания могли висеть часами**: на выполнение job не было жёсткого дедлайна, а при недоступном провайдере запросы перебирались с таймаутом 15-20 минут каждый — анализ мог крутиться 4+ часа со спиннером «обработка». Добавлен общий дедлайн job (`AI_JOB_MAX_DURATION`, по умолчанию 600 секунд): по истечении задача завершается со статусом failed и ошибкой «job timeout». Reclaimer дополнительно помечает failed задачи, висящие дольше дедлайна (страховка от блокирующих вызовов, игнорирующих отмену контекста). Таймауты провайдеров сокращены: `TimeoutPerProvider` 900 → 120 секунд, `HTTPClientTimeout` 1200 → 300 секунд — зависший провайдер теперь быстро отдаёт управление фолбэку.

## [0.9.0] — 2026-08-03

### Added
- **Серверная очередь AI-заданий (job-модель)**: пакет `backend/internal/jobs` — `Store` (PgStore) + `Manager` (воркеры, подписки, cancel, reclaimer). Таблицы `analysis_jobs` + `analysis_job_events` (миграция `012_analysis_jobs`).
- **Все долгие AI-операции переведены на очередь**: analyze-stream, re-analyze, diagram, WBS-generate возвращают `202 {jobId, position}` вместо синхронного выполнения. Результат сохраняет воркер (analyze авто-сохраняет в `saved_projects`, re-analyze обновляет `saved_projects` по `projectId`).
- **SSE-стрим `GET /api/jobs/{id}/stream`**: реплей сохранённых событий из БД + live-подписка + 2s poll ticker для терминальных событий. Пропущенные события не теряются.
- **Status/Cancel**: `GET /api/jobs/{id}` — статус/результат; `DELETE /api/jobs/{id}` — отмена (queued сразу, running через cancel-контекст, `AI_JOB_WORKERS` по умолчанию 4).
- **Fallback без БД**: при `dbConn == nil` роуты откатываются к прежним синхронным обработчикам (`StreamAnalyzeHandler`, `ReAnalyzeHandler`, `DiagramHandler`, `GenerateTasks`).
- **Тесты**: `internal/jobs/manager_test.go` (5 тестов: enqueue/run, fail, subscribe, cancel, author) и `internal/api/handlers_jobs_test.go` (202, 400, SSE done, 404).
- **ADR-009**: серверная очередь AI-заданий (job-модель).

### Changed
- **Фронтенд**: `createAnalysisJob/getJob/cancelJob/waitForJobResult/streamJob` в `api.ts`; `streamAnalyze` создаёт job и транслирует SSE (первое событие `queued` с позицией); `reAnalyze`/`fetchDiagram` ждут терминальный результат через `waitForJobResult`; `generateTasks` в `wbsFlatApi.ts` — через `{jobId}`. Результат анализы открывается по `projectId` из done-события.
- **WBS generate-tasks**: `GenerateTasks` → тонкий HTTP-враппер над `generateTasksCore` (404 — проект не найден, 400 — нет стори, 500 — остальное).
- **`wbs_flat.go`** — рефакторинг в пользу `generateTasksCore` для переиспользования в воркере.

### Fixed
- **Analyze возвращал 0 задач**: если модель отвечала текстом вместо JSON (длинный контекст из 24 стори), `generateTasksFromStories` возвращал nil. Теперь: ретрай с усечёнными описаниями стори (≤100 символов) + фолбэк `ensureTasksPerStory` (гарантированные ≥2 задачи на стори, плейсхолдеры без AI).
- **События jobs не записывались в БД** (`invalid input syntax for type json`): в simple protocol (PgBouncer) pgx кодирует `[]byte` как bytea hex (`\x...`). `dataRequired` возвращает `string` — JSON-текст.
- **Живые jobs помечались failed через 3 мин**: `TouchHeartbeat` не вызывался в `runJob`. Добавлен heartbeat каждые 30 сек — reclaimer не трогает работающие задачи.
- **Гонка в подписке менеджера**: если job завершён до вызова `Subscribe`, терминальное событие (done/failed/canceled) эмитится в канал подписки, а не только транслируется живым подписчикам.

### Changed
- **Tasks-промпт**: добавлено жёсткое требование «отвечай только валидным JSON, без пояснений и markdown» — профилактика текстовых ответов модели.

## [0.8.0] — 2026-07-19

### Added
- **GPU Calculator**: полный калькулятор инференса — модели, GPU, расчёт с sizing.
- **Per-model defaults**: `default_rps`, `default_latency`, `default_context_len` в `gpu_models`. Если глобальные поля расчёта не заданы — берутся из модели.
- **HF Import**: `GET /api/gpu-calc/hf-import?url=...` — импорт модели с HuggingFace по URL.
- **EdgeEditModal**: двойной клик на ребре → модалка редактирования label, type, direction. Персистентность через hash.
- **Straight arrows**: кнопка ── в тулбаре — заменяет кривые Безье (`C`) на прямые линии (`L`). Оригинал хранится в `data-orig-d`.
- **Edge-drag**: при перетаскивании узла ребро тянется за ним (mousedown/mousemove на node, path follow).
- **Auto-migrations**: `db.RunMigrations()` на старте — идемпотентное выполнение 005+007 SQL.
- **SizingResult sync**: snake_case JSON, поле `NumGPUs`, quant=4 по умолчанию.
- **HF Import — raw config.json**: два HTTP-запроса (`/api/models` для safetensors + `raw/config.json` для архитектуры), merge-style text_config для MoE, поддержка `head_dim`.

### Removed
- **D2 полностью удалён**: удалены `d2Parser.ts`, `d2Transform.ts`, `layout.ts`, SVGEdges, SVGNodes, SVGContainers, svg-utils, useDragDrop. ~1400 строк.
- **SeedDefaults() больше не вызывается**: seed-данные вставлены в миграции (`ON CONFLICT DO NOTHING`).

### Changed
- **Весь рендер схем — backend PlantUML SVG**: useDerivedData только PlantUML regex, useAnalyze — inline PlantUML regex.
- **App.tsx**: onSetDiagram — синхронизация редактора с диаграммой. DashboardPage onCodeChange по tab.
- **C3+ всегда PlantUML**: apiInstructions() с полным YAML-примером.
- **SVGCanvas**: переписан под minimal props (без D2-типов).
- **useDerivedData**, **DiagramContext** — упрощены (без D2).
- **quant по умолчанию 4** — если не указан в запросе.
- **ADR-008**: HF Import — raw config.json.

### New Files
- `frontend/src/components/EdgeEditModal.tsx` — модалка редактирования ребра.
- `backend/internal/gpucalc/hfimport.go` — HuggingFace import handler.
- `backend/migrations/005_gpu_calc.sql` — таблицы gpu_models, gpu_hardware + seed.
- `backend/migrations/007_gpu_calc_defaults.sql` — per-model defaults.

### Fixed
- MoE-модели (Qwen3) не импортировались — `text_config` nesting не парсился API.
- `config` с HuggingFace API не содержит всех архитектурных полей — переключено на raw config.json.

## [0.7.1] — 2026-07-19

### Fixed
- **WBS генерировал только эпики**: объединённый промпт Epics+Stories не давал модель `glm-5.2` генерировать стори. Откат к раздельным вызовам: Phase 1 — Epics (с C1 и Other), Phase 2 — C2 + Stories параллельно. Phase 3 — Tasks.
- **Не генерировались риски/слайды**: `ValidateAIResponse` (ожидал C4) для `PTOther` — заменён на `parseArrayResponse` для каждого поля отдельно.
- **Валидация длины резала на 30000** хардкодом: `handlers_analysis_analyze.go:23` — исправлено на `MaxRequirementsLength` (100000).

### Changed
- **MaxRequirementsLength**: 30000 → 100000.
- **Retry удалён**: `callAIWithRetry` убран.
- **ADR-007**: актуализирован под текущее состояние.

## [0.7.0] — 2026-07-17

### Added
- **Интерактивное редактирование WBS**: ✏ редактирование, ✕ удаление, ➕ добавление эпиков/стори/задач через модальные окна. Каскадное удаление (эпик → стори + задачи, стори → задачи).
- **ModalEditEpic** / **ModalEditStory** / **ModalEditTask** — три модалки с полными формами для всех полей (включая DoR/DoD списки, tech mapping, acceptance criteria).
- **TaskItem.id** — уникальный ID для каждой задачи (TASK-NNN / TASK-timestamp), стабильная идентификация при CRUD.
- **9 mutation функций** в `useAnalyze`: updateEpic/deleteEpic/addEpic, updateStory/deleteStory/addStory, updateTask/deleteTask/addTask.
- **Confirm delete modal** — подтверждение удаления с каскадным предупреждением.
- **Mandatory epics**: Дизайн (EPIC-DESIGN), Инфраструктура (EPIC-INFRA), Тестирование (EPIC-QA) — автоматически препендятся к проектным эпикам. AI генерирует только 2-5 проектных.
- **≥5 задач на стори**: промпт задач усилен — минимум 5 задач на каждую user story, категорийный баланс (Backend/Frontend/DevOps/Data/Security).
- **Флаг `isNew`**: задачи без совпадения в каталоге нормативов помечаются `isNew: true` → на фронте бейдж `NEW`.
- **Enterprise Friction Matrix**: 6 доменов (A-F), 21 параметр, расчет I_corp с relevance по категориям (Backend/Frontend/DevOps/Data/Security/Integration).
- **FrictionPage** (`/friction`): отдельная страница настройки матрицы — коллапсируемые секции, radio-кнопки для вариантов, relevance слайдеры, live preview I_corp.
- **WBS enrich pipeline**: cross-reference задач с normative_tasks в БД, application I_corp к часам задач.
- **ADR-005**: WBS enhancement — mandatory epics, min 5 tasks, norm cross-ref, friction matrix.

### Changed
- `prompt_types.go`: `buildEpicsPrompt` — AI генерирует только проектные эпики. `buildTasksPrompt` — ≥5 задач на стори, normId вместо свободного normative.
- `types.go`: `TaskItem.NormID` + `TaskItem.IsNew`; `MandatoryEpics` константа.
- `handlers_analysis_analyze.go`: препенд MandatoryEpics → result.Epics; вызов `crossReferenceTasksWithNorms`; вызов `applyIcorpToTasks`.
- `DashboardPage.tsx`: кнопка "⚙ Friction" в таб-баре.
- `WBSTreeView.tsx`: бейдж `NEW` для `task.isNew`.
- `opencode.json`: skills.allow обновлён.

### New Files
- `backend/internal/friction/friction_matrix.go` — модель данных + расчет I_corp.
- `backend/internal/friction/friction_config.go` — загрузка/сохранение из PostgreSQL.
- `backend/internal/api/handlers_wbs_enrich.go` — cross-reference + I_corp application.
- `backend/internal/api/handlers_friction.go` — GET/PUT /api/friction-config.
- `backend/migrations/004_friction_config.sql` — таблица friction_config.
- `frontend/src/pages/FrictionPage.tsx` — форма настройки матрицы.

## [0.6.2] — 2026-07-17

### Added
- `.opencode/skills/project-rules/SKILL.md` — persistent rules: mandatory CHANGELOG updates + ADR creation before task completion.
- `docs/adr/README.md` — ADR index table with links to all records.
- ADR-004: OpenCode persistent rules — meta-ADR documenting the skill-based rule system.
- `opencode.json`: added `project-rules/**` and `decision-log/**` to skills.allow.

## [0.6.1] — 2026-07-16

### Fixed
- **C4-генерация полностью сломана**: `C4PromptForType` собирал промпт без инструкции вернуть JSON. AI отвечал сырым D2-кодом, `parseC4Response` не мог распарсить → падение на `DefaultAnalysis()` (= заглушка). Добавлен `baseJSONInstruction` в конец промпта: AI теперь возвращает `{"d2Code": "...", "summary": "..."}`.
- **Buttons too small**: увеличены padding и font-size во всех кнопках (Header, Landing, DashboardPage, SVGCanvas) — `px-3 py-1.5 text-[10px]` → `px-4 py-2 text-xs` и т.д.
- **Light theme accent**: голубой `#0891b2` заменён на темно-синий `#1d4ed8` (blue-700).
- **Spinner на главной**: увеличен (w-16 → w-20), добавлен `animate-glow-pulse` — пульсирующее свечение по краям.

### Added
- `d2Parser.ts`: парсинг `|md` блоков с C4-синтаксисом (extraction label из `## Header`, technology из `[Container: Tech]`, props из `| { shape: c4-person }`).
- `d2Transform.ts`: экспорт `getD2Shape()` / `getC4CssClass()` для C4-форм.
- `index.css`: CSS-переменные `--c4-*` и классы для c4-person, c4-container, c4-database и т.д.
- `handlers_analysis_enrich.go`: `techTagRe` расширен на `[Container: Tech]` / `[Component: Tech]`; добавлена `injectNormativeAnnotations()`.
- ADR-002: C4 prompt JSON output instruction.

### Changed
- `prompt_types.go.BuildPrompt`: C4-диаграммы диспатчатся через `C4PromptForType()` вместо устаревших `buildC*Prompt()`.
- `handlers_analysis_analyze.go` + `handlers_analysis_reanalyze.go`: вызов `injectNormativeAnnotations()` после enrich.
- `prompts_c4.go` переписан: `C4ArchitectSystemPrompt` содержал инструкции для ВСЕХ типов C4 (2d-2e). AI смешивал C1, C2, C3 в один монолитный C2. Убран type-specific код из общего промпта, перемещён в `c1Instructions()`, `c2Instructions()`, `c3Instructions()`, `deployInstructions()`, `sequenceInstructions()`, `erInstructions()`, `apiInstructions()`. Каждая инструкция начинается с `CRITICAL: You MUST generate {TYPE}, NOT {other types}`.
- Кнопки: `--bg-elevated` в светлой теме → `#1e40af` (dark blue), `--accent` → `#1e3a8a`. Все `bg-elevated`/`bg-accent` кнопки получают белый текст на тёмно-синем фоне.
- Спиннер на главной увеличен x2: w-20 → w-40, w-14 → w-28, w-5 → w-10.
- ADR-003: разделение C4-промптов — type-specific контент вынесен из общего system prompt.
- CSS-переменные светлой темы: `--svg-node-stroke`, `--svg-container-*` переведены на blue-300 `#93c5fd`.

## [0.6.0] — 2026-07-16

### Fixed
- Нормативы не привязывались к C4-схеме: AI генерирует D2 с инлайн-блоками (`web: "X" { technology: "Y" }`), а парсер `customParseD2` их не распознавал. Добавлен парсинг инлайн-блоков.
- Фронтенд игнорировал `matchedTasks` из бэкенда: `updateFromAnalysis` не сохранял их, `useDerivedData` не использовал. Проведены matchedTasks от анализа до компонента NormativePanel.
- `ReAnalyzeHandler` не вызывал `enrichWithMatchedTasks` — при ре-анализе нормативы не привязывались.
- `useNorms.ts` обрезал все поля кроме `id`/`title`/`category`/`difficultyLevel`/`baseHours`. Сохранены все поля (DOD/DOR, vibecodingHours и др.).
- `NormativeTask` интерфейс в `api.ts` был неполным — добавлены недостающие поля.
- `NormativePanel.tsx`: дублирован DoD-секция (копипаста, lines 194-206).

### Added
- ADR-012: привязка нормативов к C4-схеме — исправление парсера и проводка matchedTasks.
- ADR-013: BDD-верификация — замена мока на реальный AI-эндпоинт.
- Backend `POST /api/bdd/evaluate` — принимает normId, bdd, normTitle; вызывает AI для оценки корректности BDD-сценария; возвращает pass/logs.
- Frontend `useBDDSimulator` — реальный вызов API вместо мока; логи отображаются из ответа бэкенда.
- `bddScenario` — проведён через AnalyzeState → updateFromAnalysis → safe → handleRunBdd (fallback для norm.bdd).

### Changed
- `NormativePanel.tsx`: убран `[MOCK SIMULATOR]` → `[AI EVALUATED]`.

### Fixed
- BDD-сценарий из AI-анализа не доходил до UI — `updateFromAnalysis` не сохранял `bddScenario`. Добавлен в state и safe.
- `useNorms.ts` обрезал все поля кроме базовых — сохранены `dor`, `dod`, `dodItems`, `dorItems`, `vibecodingHours` и др.
- `NormativePanel.tsx`: удалён дубликат DoD-секции (copy-paste, lines 194-206).

### Changed
- **Light theme contrast**: заменены hardcoded `text-cyan-300`/`text-cyan-400`/`bg-cyan-950` на CSS-переменные `.text-accent`/`.accent-bg`, адаптирующиеся под тему.
- Кнопки-градиенты (`from-cyan-600 to-blue-700`) заменены на `bg-accent` — единый accent-цвет без привязки к схеме.
- Кнопки C4-табов переведены на `text-accent`/`accent-bg` — контраст в светлой теме исправлен.

### Added
- C4-табы: под строкой вкладок отображается описание уровня (C1→System Context, C2→Container и т.д.).
- ADR-014: WBS-декомпозиция — дерево Эпики→Стори→Задачи.

### Infrastructure
- `.env.example` — создан по образу `.env` с заглушками, снят с `.gitignore`.
- `docker-compose.yml` — добавлены passthrough для NVIDIA, DeepSeek, Google, Anthropic провайдеров.
- GitHub Actions удалён; `.gitlab-ci.yml` создан в корне: lint (go vet + tsc + vitest) → test (go test) → docker build & push в `registry.gitlab.raftds.com/architects/arcspace` → deploy-k8s (manual gate).
- `deploy/` — полный набор K8s манифестов (namespace, configmap, secret, deployment, service, ingress, kustomization).
- Backend: Phase 3 в AnalyzeHandler — вызов `PTTasks` промпта после Stories, парсинг `[]TaskItem` в `AnalysisResponse.Tasks`.
- `TaskItem` расширен полями `StoryID`/`EpicID` для привязки к декомпозиции.
- Промпт `PTTasks` усилен: каждая задача обязана иметь минимум 3 DoR и 3 DoD.
- Frontend: `WBSTreeView` component — иерархическое дерево с раскрытием эпиков/стори, отображением DOR/DOD counters.
- `epics`, `stories`, `tasks` проведены через AnalyzeState → safe → NormsContext → DashboardPage.

## [0.5.0] — 2026-07-14

### Added
- Светлая тема (ThemeContext): `<ThemeProvider>`, `useTheme()`, тоггл через Header sun/moon
- CSS-переменные для полной темизации: `--bg-*`, `--text-*`, `--border-*`, `--svg-*`, `--accent-*`
- Theme utility классы: `bg-page`, `bg-panel`, `bg-elevated`, `bg-card`, `bg-input`, `text-primary`, `text-secondary`, `text-muted`, `text-heading`, `border-panel`, `border-subtle`
- SVG-canvas theme utility классы: `svg-node-fill`, `svg-node-stroke`, `svg-node-text`, `svg-container-fill`, `svg-container-stroke`, `svg-container-header`, `svg-edge-stroke`, `svg-edge-label-bg`
- `isProductView` привязан к теме: `theme === "light"` (т.е. светлая тема = продуктовый вид)

### Changed
- Все 20+ компонентов переведены с хардкодных Tailwind-цветов (`bg-slate-*`, `text-slate-*`, `border-slate-*`) на CSS-переменные
- `Header.tsx`: `onToggleProductView` → `toggleTheme` (sun/moon иконки)
- `DashboardPage.tsx`: `onSetIsProductView` → `onToggleTheme`, заменены цвета во всех секциях
- `SVGCanvas.tsx`: заменены фоны, fill/stroke в SVG-элементах, тулбар, хелп-панель
- `D2Editor.tsx`, `Landing.tsx`, `NormativePanel.tsx`, `RiskPanel.tsx` — заменены цвета
- `AgentPanel.tsx`, `AgentPage.tsx`, `PresentationModal.tsx`, `AddNormModal.tsx`, `RegenerateModal.tsx` — заменены цвета
- `FileTree.tsx`, `FilePreview.tsx`, `ErrorBoundary.tsx`, `AnalyzerOverlay.tsx`, `Footer.tsx` — заменены цвета
- `index.css`: переходы `transition: background-color 0.2s, color 0.2s` для плавного переключения

## [0.4.0] — 2026-07-14

### Changed
- Реструктуризация репозитория: корень расчищен, код разделён на `frontend/`, `backend/`, `architecture/`
- Все frontend-файлы (`src/`, `index.html`, `package.json`, `tsconfig.json`, `vite.config.ts`, `node_modules/`, `dist/`) перемещены в `frontend/`
- `vite.config.ts` — обновлён `@` alias с `'.'` на `'src'`
- `tsconfig.json` — обновлён `@/*` path mapping с `./*` на `./src/*`
- `start-dev.ps1` — обновлены пути до `frontend/`
- `.gitignore`, `.dockerignore` — обновлены пути
- README.md — обновлена инструкция по запуску и ссылки на документацию
- Создан корневой `go.work` для Go workspace (модуль `./backend`)

### Removed
- Удалены из корня тестовые скрипты (`_*.mjs`), артефакты запросов/ответов (`_*.json`, `reqbody.txt`, `response.json`, `test_req.json`)
- Удалены Go-тесты и бинарники (`dbcheck*.go`, `dbcheck*.linux`, `test_pgx.go`)
- Удалены корневые `go.mod`/`go.sum` (`module db_test`)
- Удалён `server.log`
- Удалён `d2-v0.7.1-linux-amd64.tar.gz` из корня (перемещён в `scripts/d2/`)

### Added
- SVG-фавикон `frontend/public/favicon.svg` в стиле логотипа AS
- Добавлен `<link rel="icon">` в `index.html`

### Fixed
- C3/Deploy/Sequence/ER/API-схемы не отображались при выборе таба — `currentD2Code` падал в общий `d2Code` вместо `diagrams[tab]`
- Layer-контейнеры рендерились как плоские блоки вместо рамок — промпт использовал `layer: "Layer" { ... }`, что в D2 является reserved keyword для композиции, а не для визуальных рамок
- Нормативы не подтягивались из БД — `NormItem.bdd` и `NormItem.recipe` были обязательными, но backend их не возвращает (таблицы удалены миграцией 003). Сделаны опциональными + null-safe рендеринг
- Экспорт SVG/PNG не работал при активной backend SVG — `exportSvg`/`exportPng` искали `#svg_canvas`, которого нет в backend-ветке
- PNG-экспорт заливал фон `#040817`, создавая тёмные полосы сквозь полупрозрачные элементы
- Экспортированный SVG не имел `width`/`height`, из-за чего PNG рендерился в 300×150
- Все рёбра на схемах были однотипными кривыми `->` — не было различий между однонаправленными, двунаправленными и прямыми связями
- Sequence-диаграммы не могли отображать обратные ответы (использовался текст `"<--"` вместо D2-синтаксиса `<-`)

### Added
- Поддержка 4 типов стрелок в D2-парсере: `->` (ltr), `<-` (rtl), `<->` (bidirectional), `--` (undirected/straight)
- `ParsedEdge.direction` — тип направления ребра
- `markerStart` + `markerEnd` в SVGCanvas для корректного отображения направления
- Прямые линии (`L` path) для неориентированных связей `--`
- ADR-011: архитектурное решение по типам связей

### Moved
- `metadata.json`, `Таблица трудозатрат.xlsx` → `assets/`
- `CHANGELOG.md` → `docs/`
- `d2-v0.7.1-linux-amd64.tar.gz` → `scripts/d2/`

## [0.3.0] — 2026-07-14

### Added
- Авто-рендер backend SVG через debounced `useEffect` (500ms) при любом изменении D2-кода
- Иерархический лейаут в клиентском фоллбэке (`layout.ts`): контейнеры позиционируются отдельно, дети — внутри контейнера
- Кнопка сворачивания панели D2-редактора (`isCodeCollapsed` с иконкой `PanelRightClose`/`PanelRightOpen`)
- `layoutNodesInArea()` — обобщённая функция позиционирования в заданной области (переиспользуется для корневых узлов и детей контейнера)

### Changed
- `src/App.tsx` — добавлен `useEffect` с `useRef(cancelRef)` для отмены устаревших вызовов `/api/render-d2` при быстром наборе
- `src/utils/layout.ts` — полная переработка: `getLayoutCoordList` рекурсивно раскладывает контейнеры и их детей
- `src/pages/DashboardPage.tsx` — сворачиваемая левая панель, тогглер-разделитель с иконкой
- `src/components/SVGCanvas.tsx` — контейнерная группа использует координаты из нового лейаута

### Fixed
- Схема больше не выглядит «хаотично разбросанной» — иерархия контейнеров отображается как в backend ELK, так и в клиентском фоллбэке
- При редактировании D2-кода в редакторе бэкенд автоматически перекомпилирует SVG (если доступен)
- Убрана иконка `Cpu` (неиспользуемый импорт), добавлены `PanelRightClose`, `PanelRightOpen`
