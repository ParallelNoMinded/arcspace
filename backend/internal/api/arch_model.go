package api

// ArchModel — единая модель архитектуры проекта (ADR-041). LLM строит её один
// раз (JSON), а C1/C2/C3/Deploy/ER рисуются из неё кодом (arch_render.go):
// связность схем — по построению, повторная отрисовка — байт-в-байт.
// Фидбек правит модель (и перерисовываются все схемы), ручные правки PlantUML
// втягиваются в модель перед перерисовкой (absorbDiagramEdits).

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"

	"arcspace/backend/internal/ai"
)

const archModelVersion = 1

type ArchNode struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Виды контейнеров ArchModel.
const (
	ckService = "service"
	ckUI      = "ui"
	ckDB      = "db"
	ckQueue   = "queue"
	ckCache   = "cache"
)

type ArchContainer struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Tech        string `json:"tech"`
	Kind        string `json:"kind"` // service|ui|db|queue|cache
	Description string `json:"description,omitempty"`
}

type ArchRel struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Label    string `json:"label"`
	Protocol string `json:"protocol,omitempty"`
}

type ArchComponent struct {
	ID          string `json:"id"`
	ContainerID string `json:"containerId"`
	Name        string `json:"name"`
	Tech        string `json:"tech,omitempty"`
	Description string `json:"description,omitempty"`
	// Operations — операции API (ArchOperation.ID), которые реализует компонент.
	Operations []string `json:"operations,omitempty"`
}

type ArchField struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	PK      bool     `json:"pk,omitempty"`
	FK      string   `json:"fk,omitempty"` // id таблицы, на которую ссылается поле
	NotNull bool     `json:"notNull,omitempty"`
	Unique  bool     `json:"unique,omitempty"`
	Enum    []string `json:"enum,omitempty"`
	Default string   `json:"default,omitempty"`
}

type ArchTable struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Fields []ArchField `json:"fields"`
}

type ArchModel struct {
	Version int `json:"version"`
	// Rev — ревизия в проекте (оптимистичная блокировка: сохранение только
	// поверх той ревизии, что была прочитана; arch_model_flow.go).
	Rev                int             `json:"rev,omitempty"`
	System             ArchNode        `json:"system"`
	Actors             []ArchNode      `json:"actors"`
	Externals          []ArchNode      `json:"externals"`
	Containers         []ArchContainer `json:"containers"`
	Relations          []ArchRel       `json:"relations"`
	Components         []ArchComponent `json:"components,omitempty"`
	ComponentRelations []ArchRel       `json:"componentRelations,omitempty"`
	Tables             []ArchTable     `json:"tables,omitempty"`
	// Platform — из паспорта PRD (arch_platform.go), не от LLM.
	Platform *ArchPlatform `json:"platform,omitempty"`
	// Unstable — элементы, которые построило меньшинство прогонов консенсуса
	// (arch_consensus.go): в схемы не попали, ждут решения архитектора.
	Unstable []string `json:"unstable,omitempty"`
	// Operations и Scenarios — операции API и ключевые сценарии
	// (arch_operations.go, arch_scenarios.go): из них рисуются API и Sequence.
	Operations []ArchOperation `json:"operations,omitempty"`
	Scenarios  []ArchScenario  `json:"scenarios,omitempty"`
	// C3Container — сервис, который раскрывает C3 (выбор архитектора); пусто —
	// сервис с наибольшим числом связей.
	C3Container string `json:"c3Container,omitempty"`
	// Basis — отпечатки входов, по которым построена модель (artifact_staleness.go).
	Basis map[string]string `json:"basis,omitempty"`
	// Provenance — последнее изменение модели: модель LLM, промпт, действие, автор.
	Provenance *SchemaProvenance `json:"provenance,omitempty"`
}

var (
	techDBRe    = regexp.MustCompile(`(?i)postgres|mysql|maria|mongo|clickhouse|oracle|mssql|sqlite|cassandra|elastic|opensearch|greenplum|ydb|s3|minio|хранилищ|база данных|\bбд\b`)
	techCacheRe = regexp.MustCompile(`(?i)redis|memcache|valkey|кэш|cache`)
	techQueueRe = regexp.MustCompile(`(?i)kafka|rabbit|nats|activemq|sqs|очеред|queue`)
	techUIRe    = regexp.MustCompile(`(?i)react|vue|angular|svelte|next\.js|frontend|spa|web ?ui|интерфейс|фронтенд|мобильн`)
)

func inferContainerKind(c ArchContainer) string {
	s := c.Tech + " " + c.Name
	switch {
	case techCacheRe.MatchString(s):
		return ckCache
	case techQueueRe.MatchString(s):
		return ckQueue
	case techDBRe.MatchString(s):
		return ckDB
	case techUIRe.MatchString(s):
		return ckUI
	}
	return ckService
}

func cleanText(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer(`"`, "'", "\n", " ", "\r", " ").Replace(s)), " ")
}

// Normalize — канонические id, известные виды, без дублей и висячих ссылок,
// всё отсортировано: одна и та же модель всегда рисуется одинаково.
func (m *ArchModel) Normalize() {
	m.Version = archModelVersion
	m.System.ID = canonID(m.System.ID)
	if m.System.ID == "" {
		m.System.ID = "system"
	}
	m.System.Name, m.System.Description = cleanText(m.System.Name), cleanText(m.System.Description)
	used := map[string]bool{m.System.ID: true}

	normNodes := func(ns []ArchNode) []ArchNode {
		var out []ArchNode
		for _, n := range ns {
			n.ID = canonID(n.ID)
			if n.ID == "" || used[n.ID] {
				continue
			}
			used[n.ID] = true
			n.Name, n.Description = cleanText(n.Name), cleanText(n.Description)
			if n.Name == "" {
				n.Name = n.ID
			}
			out = append(out, n)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
		return out
	}
	m.Actors = normNodes(m.Actors)
	m.Externals = normNodes(m.Externals)

	var conts []ArchContainer
	renamed := map[string]string{} // контейнер с id системы → <id>_svc (связи к системе — к нему)
	for _, c := range m.Containers {
		c.ID = canonID(c.ID)
		if strings.HasPrefix(c.ID, "dn_") { // префикс узлов Deploy
			c.ID = "svc_" + c.ID
		}
		if c.ID == m.System.ID && !used[c.ID+"_svc"] {
			renamed[c.ID] = c.ID + "_svc"
			c.ID += "_svc"
		}
		if c.ID == "" || used[c.ID] {
			continue
		}
		used[c.ID] = true
		c.Name, c.Tech, c.Description = cleanText(c.Name), cleanText(c.Tech), cleanText(c.Description)
		if c.Name == "" {
			c.Name = c.ID
		}
		switch c.Kind {
		case ckService, ckUI, ckDB, ckQueue, ckCache:
		default:
			c.Kind = inferContainerKind(c)
		}
		conts = append(conts, c)
	}
	sort.Slice(conts, func(i, j int) bool { return conts[i].ID < conts[j].ID })
	m.Containers = conts

	contIDs := map[string]bool{}
	for _, c := range m.Containers {
		contIDs[c.ID] = true
	}
	var comps []ArchComponent
	for _, c := range m.Components {
		c.ID, c.ContainerID = canonID(c.ID), canonID(c.ContainerID)
		if c.ID == "" || used[c.ID] || !contIDs[c.ContainerID] {
			continue
		}
		used[c.ID] = true
		c.Name, c.Tech, c.Description = cleanText(c.Name), cleanText(c.Tech), cleanText(c.Description)
		if c.Name == "" {
			c.Name = c.ID
		}
		comps = append(comps, c)
	}
	sort.Slice(comps, func(i, j int) bool {
		if comps[i].ContainerID != comps[j].ContainerID {
			return comps[i].ContainerID < comps[j].ContainerID
		}
		return comps[i].ID < comps[j].ID
	})
	m.Components = comps

	// Связи C2 — между акторами, внешними системами и контейнерами; связи C3 —
	// ещё и с компонентами. Система и чужие уровни концами связей не бывают.
	l2 := map[string]bool{}
	for _, n := range m.Actors {
		l2[n.ID] = true
	}
	for _, n := range m.Externals {
		l2[n.ID] = true
	}
	for _, c := range m.Containers {
		l2[c.ID] = true
	}
	l3 := map[string]bool{}
	for k := range l2 {
		l3[k] = true
	}
	for _, c := range m.Components {
		l3[c.ID] = true
	}
	for i := range m.Relations {
		for _, p := range []*string{&m.Relations[i].From, &m.Relations[i].To} {
			if r, ok := renamed[canonID(*p)]; ok {
				*p = r
			}
		}
	}
	m.Relations = normRels(m.Relations, l2)
	m.ComponentRelations = normRels(m.ComponentRelations, l3)

	tableIDs := map[string]bool{}
	var tables []ArchTable
	for _, t := range m.Tables {
		t.ID = canonID(t.ID)
		if t.ID == "" || tableIDs[t.ID] {
			continue
		}
		tableIDs[t.ID] = true
		t.Name = cleanText(t.Name)
		if t.Name == "" {
			t.Name = t.ID
		}
		tables = append(tables, t)
	}
	sort.Slice(tables, func(i, j int) bool { return tables[i].ID < tables[j].ID })
	for i := range tables {
		seen := map[string]bool{}
		var fields []ArchField
		for _, f := range tables[i].Fields {
			f.Name = canonID(f.Name)
			if f.Name == "" || seen[f.Name] {
				continue
			}
			seen[f.Name] = true
			f.Type = strings.ToUpper(cleanText(f.Type))
			if f.Type == "" {
				f.Type = "TEXT"
			}
			if f.FK = canonID(f.FK); f.FK != "" && !tableIDs[f.FK] {
				f.FK = ""
			}
			var enum []string
			for _, v := range f.Enum {
				if v = strings.TrimSpace(strings.ReplaceAll(v, "'", "")); v != "" {
					enum = append(enum, v)
				}
			}
			f.Enum, f.Default = enum, cleanText(f.Default)
			fields = append(fields, f)
		}
		tables[i].Fields = fields
	}
	m.Tables = tables
	m.normalizeOperations()
	m.normalizeScenarios()
	opIDs := map[string]bool{}
	for _, op := range m.Operations {
		opIDs[op.ID] = true
	}
	for i := range m.Components {
		var ops []string
		for _, id := range m.Components[i].Operations {
			if id = canonID(id); opIDs[id] {
				ops = append(ops, id)
			}
		}
		m.Components[i].Operations = ops
	}
	if c, ok := m.container(canonID(m.C3Container)); ok && (c.Kind == ckService || c.Kind == ckUI) {
		m.C3Container = c.ID
	} else {
		m.C3Container = ""
	}
}

func normRels(rels []ArchRel, known map[string]bool) []ArchRel {
	seen := map[string]bool{}
	var out []ArchRel
	for _, r := range rels {
		r.From, r.To = canonID(r.From), canonID(r.To)
		if r.From == r.To || !known[r.From] || !known[r.To] {
			continue
		}
		k := r.From + "->" + r.To
		if seen[k] {
			continue
		}
		seen[k] = true
		r.Label, r.Protocol = cleanText(r.Label), cleanText(r.Protocol)
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].To < out[j].To
	})
	return out
}

// Valid — модель пригодна для отрисовки: есть система и хотя бы один контейнер.
func (m *ArchModel) Valid() error {
	if strings.TrimSpace(m.System.Name) == "" {
		return fmt.Errorf("в модели нет системы")
	}
	if len(m.Containers) == 0 {
		return fmt.Errorf("в модели нет контейнеров")
	}
	return nil
}

func (m *ArchModel) container(id string) (ArchContainer, bool) {
	for _, c := range m.Containers {
		if c.ID == id {
			return c, true
		}
	}
	return ArchContainer{}, false
}

func (m *ArchModel) componentsOf(containerID string) []ArchComponent {
	var out []ArchComponent
	for _, c := range m.Components {
		if c.ContainerID == containerID {
			out = append(out, c)
		}
	}
	return out
}

// c3Target — контейнер для C3: сервис/UI с наибольшим числом связей, при
// равенстве — первый по id (модель отсортирована).
func (m *ArchModel) c3Target() (ArchContainer, bool) {
	if c, ok := m.container(m.C3Container); ok && m.C3Container != "" {
		return c, true
	}
	deg := map[string]int{}
	for _, r := range m.Relations {
		deg[r.From]++
		deg[r.To]++
	}
	var best ArchContainer
	found := false
	for _, c := range m.Containers {
		if c.Kind != ckService && c.Kind != ckUI {
			continue
		}
		if !found || deg[c.ID] > deg[best.ID] {
			best, found = c, true
		}
	}
	return best, found
}

func (m *ArchModel) clone() *ArchModel {
	b, _ := json.Marshal(m)
	var c ArchModel
	_ = json.Unmarshal(b, &c)
	return &c
}

func (m *ArchModel) equal(o *ArchModel) bool {
	a, _ := json.Marshal(m)
	b, _ := json.Marshal(o)
	return string(a) == string(b)
}

func parseArchModel(raw string) (*ArchModel, error) {
	var m ArchModel
	if err := json.Unmarshal([]byte(cleanAIJSON(raw)), &m); err != nil {
		var wrap struct {
			Model ArchModel `json:"archModel"`
		}
		if err2 := json.Unmarshal([]byte(cleanAIJSON(raw)), &wrap); err2 != nil {
			return nil, fmt.Errorf("разбор ArchModel: %w", err)
		}
		m = wrap.Model
	}
	m.Normalize()
	if err := m.Valid(); err != nil {
		return nil, err
	}
	return &m, nil
}

// ─── Промпты ─────────────────────────────────────────────────────────────────

const archModelSchema = `{
  "system": {"id": "platform", "name": "Название системы", "description": "Назначение"},
  "actors": [{"id": "manager", "name": "Роль", "description": "Цель роли"}],
  "externals": [{"id": "crm", "name": "Внешняя система", "description": "Что даёт"}],
  "containers": [{"id": "api_gateway", "name": "API-шлюз", "tech": "FastAPI / Python", "kind": "service|ui|db|queue|cache", "description": "Обязанность"}],
  "relations": [{"from": "manager", "to": "web_ui", "label": "Действие", "protocol": "HTTPS"}],
  "tables": [{"id": "campaign", "name": "Кампания", "fields": [
    {"name": "id", "type": "UUID", "pk": true},
    {"name": "owner_id", "type": "UUID", "fk": "user", "notNull": true},
    {"name": "status", "type": "VARCHAR(20)", "enum": ["draft", "active"], "default": "draft"}]}]
}`

const archModelRules = `Правила модели:
- id — lowercase snake_case латиницей, уникальны во всей модели; name и description — по-русски.
- actors — все роли пользователей из PRD; externals — все внешние системы и интеграции из PRD.
- containers — развёртываемые единицы системы: сервисы (service), интерфейсы (ui), базы данных (db), очереди (queue), кэши (cache). tech — реальная технология ("PostgreSQL", "Redis", "FastAPI / Python"); версию указывай, только если она есть в PRD.
- Код, присланный пользователями (автопроверка, запуск SQL/скриптов), исполняет отдельный контейнер-песочница — не сервис API и не БД.
- relations — между actors, externals и containers (не с system): у каждого контейнера хотя бы одна связь; интерфейс ходит в БД только через сервис; label — бизнес-действие, protocol — HTTPS, gRPC, SQL, AMQP и т.п.
- tables — таблицы основной БД для сущностей PRD (до 12): поля с SQL-типами, первичный ключ, внешние ключи (fk — id таблицы; поле <таблица>_id), enum — значения статусов.
- Облако, регион и среды в модель не пиши: их берёт из PRD код.
- Не придумывай того, чего нет в PRD; пустые массивы допустимы.`

func buildArchModelPrompt(requirements, registry string) string {
	var b strings.Builder
	b.WriteString("## Модель архитектуры системы (ArchModel)\n\n")
	b.WriteString("По требованиям построй ОДНУ модель архитектуры: из неё код нарисует схемы C1, C2, C3, Deploy и ERD.\n\n")
	b.WriteString("## Requirements (PRD)\n" + requirements + "\n\n")
	if strings.TrimSpace(registry) != "" {
		b.WriteString("## Уже существующие схемы проекта\nСохрани id, названия и технологии их элементов, если требования им не противоречат:\n" + registry + "\n\n")
	}
	b.WriteString(archModelRules + "\n\n")
	b.WriteString("Return ONLY valid JSON without markdown fences or explanations, exactly this shape:\n" + archModelSchema + "\n")
	return b.String()
}

func buildArchModelUpdatePrompt(current *ArchModel, feedback, requirements string) string {
	cur, _ := json.MarshalIndent(current, "", "  ")
	var b strings.Builder
	b.WriteString("## Правка модели архитектуры (ArchModel) по фидбеку\n\n")
	b.WriteString("Ниже — ТЕКУЩАЯ модель (единственный источник правды) и фидбек архитектора. Внеси ТОЛЬКО изменения, которых требует фидбек.\n")
	b.WriteString("Всё остальное — без изменений: те же id, названия, технологии, связи и таблицы. Не переименовывай и не удаляй то, о чём фидбек не говорит.\n\n")
	b.WriteString("## Текущая модель\n" + string(cur) + "\n\n")
	b.WriteString("## Фидбек\n" + strings.TrimSpace(feedback) + "\n\n")
	if strings.TrimSpace(requirements) != "" {
		b.WriteString("## Требования (только фон)\n" + requirements + "\n\n")
	}
	b.WriteString(archModelRules + "\n\n")
	b.WriteString("Return ONLY the FULL updated model as valid JSON (same shape as the current model, components and componentRelations included).\n")
	return b.String()
}

func buildComponentsPrompt(m *ArchModel, target ArchContainer, requirements string) string {
	var nb strings.Builder
	for _, r := range m.Relations {
		other := ""
		switch target.ID {
		case r.From:
			other = r.To
		case r.To:
			other = r.From
		default:
			continue
		}
		nb.WriteString(fmt.Sprintf("- %s: %s (%s)\n", other, r.Label, r.Protocol))
	}
	var b strings.Builder
	b.WriteString("## Компоненты контейнера (C3) для модели архитектуры\n\n")
	b.WriteString(fmt.Sprintf("Контейнер: %s «%s» [%s] — %s\n\n", target.ID, target.Name, target.Tech, target.Description))
	b.WriteString("Связи контейнера (id соседей используй в relations 1-в-1):\n" + nb.String() + "\n")
	var ob strings.Builder
	for _, op := range m.Operations {
		if op.ContainerID == target.ID {
			ob.WriteString(fmt.Sprintf("- %s: %s %s — %s (истории %s)\n", op.ID, op.Method, op.Path, op.Summary, strings.Join(op.Stories, ", ")))
		}
	}
	if ob.Len() > 0 {
		b.WriteString("Операции API контейнера (каждая — в operations ровно одного компонента, id 1-в-1):\n" + ob.String() + "\n")
	}
	b.WriteString("## Requirements (PRD)\n" + requirements + "\n\n")
	b.WriteString(`Разложи контейнер на 3-10 компонентов (контроллеры, сервисы, репозитории, клиенты интеграций).
- id компонентов — lowercase snake_case латиницей, не совпадают с id соседей; name и description — по-русски; tech — технология.
- Компонент — часть ЭТОГО контейнера. Другие контейнеры и внешние системы — не компоненты: к ним идут связи.
- relations: между компонентами и от компонентов к соседям из списка выше; каждый сосед связан хотя бы с одним компонентом.

Return ONLY valid JSON without markdown fences:
{"components": [{"id": "call_router", "name": "Маршрутизатор", "tech": "Python", "description": "Обязанность", "operations": ["route_call"]}],
 "relations": [{"from": "call_router", "to": "pg_db", "label": "Сохраняет звонок", "protocol": "SQL"}]}
`)
	return b.String()
}

func callArchModelAI(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, prompt, purpose string, providerName ...string) (string, error) {
	resp, err := callAIWithChunkingPurposeWithResponseFormat(ctx, queue, router, prompt, purpose,
		MaxResponseTokens, &ai.ResponseFormat{Type: ai.ResponseFormatJSONObject}, providerName...)
	if err != nil && ctx.Err() == nil {
		// Не все провайдеры принимают response_format — повтор без него.
		resp, err = callAIWithChunkingPurposeWithResponseFormat(ctx, queue, router, prompt, purpose, MaxResponseTokens, nil, providerName...)
	}
	if err != nil {
		return "", err
	}
	if resp == nil {
		return "", fmt.Errorf("пустой ответ модели")
	}
	return resp.Content, nil
}

// generateArchModel — модель по PRD (один повтор при битом ответе).
func generateArchModel(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, requirements, registry string, providerName ...string) (*ArchModel, error) {
	prompt := buildArchModelPrompt(requirements, registry)
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		actx := ctx
		if attempt > 0 {
			actx = WithFreshGeneration(ctx) // повтор в обход кэша: там тот же битый ответ
		}
		raw, err := callArchModelAI(actx, queue, router, prompt, "arch.model", providerName...)
		if err != nil {
			return nil, err
		}
		m, err := parseArchModel(raw)
		if err == nil {
			attachPlatform(m, requirements)
			return m, nil
		}
		lastErr = err
		slog.Warn("arch model: bad response", "attempt", attempt+1, "error", err, "raw_preview", truncate(raw, 300))
	}
	return nil, lastErr
}

// updateArchModel — модель с учётом фидбека; компоненты, о которых модель
// забыла, сохраняются из текущей.
func updateArchModel(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, cur *ArchModel, feedback, requirements string) (*ArchModel, error) {
	prompt := buildArchModelUpdatePrompt(cur, feedback, requirements)
	raw, err := callArchModelAI(ctx, queue, router, prompt, "arch.model.update")
	if err != nil {
		return nil, err
	}
	m, err := parseArchModel(raw)
	if err != nil {
		// Повтор в обход кэша: валидный JSON без модели закэширован.
		if raw, err = callArchModelAI(WithFreshGeneration(ctx), queue, router, prompt, "arch.model.update"); err != nil {
			return nil, err
		}
		if m, err = parseArchModel(raw); err != nil {
			return nil, err
		}
	}
	if m.Platform == nil {
		m.Platform = cur.Platform // платформу ставит код, LLM её не возвращает
	}
	if len(m.Components) == 0 && len(cur.Components) > 0 {
		m.Components, m.ComponentRelations = cur.Components, cur.ComponentRelations
		m.Normalize()
	}
	return m, nil
}

// ensureComponents — компоненты контейнера C3 (LLM, один раз; потом из модели).
func ensureComponents(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, m *ArchModel, requirements string) (bool, error) {
	target, ok := m.c3Target()
	if !ok {
		return false, fmt.Errorf("в модели нет сервиса для C3")
	}
	if len(m.componentsOf(target.ID)) > 0 {
		return false, nil
	}
	prompt := buildComponentsPrompt(m, target, requirements)
	var out struct {
		Components []ArchComponent `json:"components"`
		Relations  []ArchRel       `json:"relations"`
	}
	for attempt := 0; ; attempt++ {
		actx := ctx
		if attempt > 0 {
			actx = WithFreshGeneration(ctx)
		}
		raw, err := callArchModelAI(actx, queue, router, prompt, "arch.components")
		if err != nil {
			return false, err
		}
		out.Components, out.Relations = nil, nil
		err = json.Unmarshal([]byte(cleanAIJSON(raw)), &out)
		if err == nil {
			out.Components, out.Relations = dropContainerClones(m, target, out.Components, out.Relations)
		}
		if err == nil && len(out.Components) > 0 {
			break
		}
		if attempt > 0 {
			if err != nil {
				return false, fmt.Errorf("разбор компонентов: %w", err)
			}
			return false, fmt.Errorf("модель не вернула компонентов")
		}
	}
	for i := range out.Components {
		out.Components[i].ContainerID = target.ID
	}
	m.Components = append(m.Components, out.Components...)
	m.ComponentRelations = append(m.ComponentRelations, out.Relations...)
	m.Normalize()
	if len(m.componentsOf(target.ID)) == 0 {
		return false, fmt.Errorf("модель не вернула компонентов")
	}
	return true, nil
}

var compNameKeyRe = regexp.MustCompile(`[^\p{L}\p{N}]+`)

func compNameKey(s string) string { return compNameKeyRe.ReplaceAllString(strings.ToLower(s), "") }

// dropContainerClones убирает «компоненты», которые на деле — другие
// контейнеры или внешние системы модели (совпадение id или названия): C3
// декомпозирует один контейнер, а не перерисовывает C2. Связи с таким
// компонентом переводятся на настоящий контейнер.
func dropContainerClones(m *ArchModel, target ArchContainer, comps []ArchComponent, rels []ArchRel) ([]ArchComponent, []ArchRel) {
	byID, byName := map[string]string{}, map[string]string{}
	add := func(id, name string) {
		if id == target.ID {
			return
		}
		byID[id] = id
		if k := compNameKey(name); k != "" {
			byName[k] = id
		}
	}
	for _, c := range m.Containers {
		add(c.ID, c.Name)
	}
	for _, e := range m.Externals {
		add(e.ID, e.Name)
	}
	remap := map[string]string{}
	var kept []ArchComponent
	for _, c := range comps {
		id := canonID(c.ID)
		if real, ok := byID[id]; ok {
			remap[id] = real
			continue
		}
		if real, ok := byName[compNameKey(c.Name)]; ok {
			remap[id] = real
			continue
		}
		kept = append(kept, c)
	}
	if len(remap) == 0 {
		return comps, rels
	}
	slog.Warn("arch components: dropped C2 elements returned as components", "container", target.ID, "dropped", len(remap))
	out := make([]ArchRel, 0, len(rels))
	for _, r := range rels {
		if to, ok := remap[canonID(r.From)]; ok {
			r.From = to
		}
		if to, ok := remap[canonID(r.To)]; ok {
			r.To = to
		}
		out = append(out, r)
	}
	return kept, out
}

// ─── Ручные правки PlantUML → модель ─────────────────────────────────────────

var relFullRe = regexp.MustCompile(`(?m)^\s*(?:Bi)?Rel\w*\(\s*([A-Za-z0-9_]+)\s*,\s*([A-Za-z0-9_]+)\s*(?:,\s*"([^"]*)")?(?:\s*,\s*"([^"]*)")?`)

// absorbDiagramEdits втягивает в модель элементы и связи, которые архитектор
// добавил вручную в PlantUML схем, нарисованных из модели (tab → код). Код,
// совпадающий с отрисовкой, пропускается. Удаления не втягиваются: отсутствие
// элемента на одной схеме — не повод убрать его из всей архитектуры.
// Возвращает true, если модель изменилась.
func absorbDiagramEdits(m *ArchModel, diagrams map[string]string) bool {
	before := m.clone()
	known := map[string]bool{m.System.ID: true}
	for _, a := range m.Actors {
		known[a.ID] = true
	}
	for _, e := range m.Externals {
		known[e.ID] = true
	}
	for _, c := range m.Containers {
		known[c.ID] = true
	}
	for _, c := range m.Components {
		known[c.ID] = true
	}
	for _, tab := range []string{"c1", "c2", "c3", "deploy"} {
		code := diagrams[tab]
		if strings.TrimSpace(code) == "" {
			continue
		}
		if d := renderModelTab(m, tab); d != nil && code == d.PumlCode {
			continue
		}
		d := parseC4(code)
		boundary := ""
		for _, e := range d.Elems {
			if e.ContainerBoundary {
				boundary = canonID(e.ID)
			}
		}
		for _, e := range d.Elems {
			id := canonID(e.ID)
			if id == "" || known[id] {
				continue
			}
			switch e.Kind {
			case kindActor:
				m.Actors = append(m.Actors, ArchNode{ID: id, Name: e.Label})
			case kindExternal:
				m.Externals = append(m.Externals, ArchNode{ID: id, Name: e.Label})
			case kindContainer:
				c := ArchContainer{ID: id, Name: e.Label, Tech: e.Tech}
				switch {
				case e.DB:
					c.Kind = ckDB
				case e.Queue:
					c.Kind = inferContainerKind(c)
					if c.Kind != ckCache {
						c.Kind = ckQueue
					}
				}
				m.Containers = append(m.Containers, c)
			case kindComponent:
				parent := canonID(e.Parent)
				if parent == "" {
					parent = boundary
				}
				m.Components = append(m.Components, ArchComponent{ID: id, ContainerID: parent, Name: e.Label, Tech: e.Tech})
			default:
				continue
			}
			known[id] = true
		}
		for _, r := range relFullRe.FindAllStringSubmatch(code, -1) {
			rel := ArchRel{From: canonID(r[1]), To: canonID(r[2]), Label: r[3], Protocol: r[4]}
			if tab == "c3" {
				m.ComponentRelations = append(m.ComponentRelations, rel)
			} else if tab != "c1" {
				m.Relations = append(m.Relations, rel)
			}
		}
	}
	// ERD без таблиц в модели (LLM-путь) втягивается целиком.
	erRendered := ""
	if d := renderModelTab(m, "er"); d != nil {
		erRendered = d.PumlCode
	}
	if code := diagrams["er"]; strings.TrimSpace(code) != "" && code != erRendered {
		have := map[string]bool{}
		for _, t := range m.Tables {
			have[t.ID] = true
		}
		for _, t := range parseER(code).Tables {
			id := canonID(t.ID)
			if id == "" || have[id] {
				continue
			}
			nt := ArchTable{ID: id, Name: t.Label}
			for _, f := range t.Fields {
				nt.Fields = append(nt.Fields, ArchField{Name: f, Type: "TEXT"})
			}
			m.Tables = append(m.Tables, nt)
			have[id] = true
		}
	}
	m.Normalize()
	return !m.equal(before)
}
