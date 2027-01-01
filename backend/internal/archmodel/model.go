package archmodel

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"arcspace/backend/internal/c4puml"
)

const archModelVersion = 1

type Node struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Виды контейнеров модели.
const (
	KindService = "service"
	KindUI      = "ui"
	KindDB      = "db"
	KindQueue   = "queue"
	KindCache   = "cache"
)

type Container struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Tech        string `json:"tech"`
	Kind        string `json:"kind"` // service|ui|db|queue|cache
	Description string `json:"description,omitempty"`
	// Platform — площадка размещения контейнера (Cloud.ru, Yandex Cloud,
	// on-prem). Пусто — площадка из паспорта PRD (одна на всю систему).
	Platform string `json:"platform,omitempty"`
}

type Rel struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Label    string `json:"label"`
	Protocol string `json:"protocol,omitempty"`
}

type Component struct {
	ID          string `json:"id"`
	ContainerID string `json:"containerId"`
	Name        string `json:"name"`
	Tech        string `json:"tech,omitempty"`
	Description string `json:"description,omitempty"`
	// Operations — операции API (ArchOperation.ID), которые реализует компонент.
	Operations []string `json:"operations,omitempty"`
}

type Field struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	PK      bool     `json:"pk,omitempty"`
	FK      string   `json:"fk,omitempty"` // id таблицы, на которую ссылается поле
	NotNull bool     `json:"notNull,omitempty"`
	Unique  bool     `json:"unique,omitempty"`
	Enum    []string `json:"enum,omitempty"`
	Default string   `json:"default,omitempty"`
}

// UnmarshalJSON сохраняет числовые и логические SQL DEFAULT как текст.
// json.RawMessage позволяет не округлять большие целые через float64.
func (f *Field) UnmarshalJSON(data []byte) error {
	type plain Field
	wire := struct {
		*plain
		Default json.RawMessage `json:"default"`
	}{plain: (*plain)(f)}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	if len(wire.Default) == 0 {
		return nil
	}
	switch wire.Default[0] {
	case 't', 'f', '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		f.Default = string(wire.Default)
		return nil
	default:
		return json.Unmarshal(wire.Default, &f.Default)
	}
}

type Table struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Fields []Field `json:"fields"`
}

type Model struct {
	Version int `json:"version"`
	// Rev — ревизия в проекте (оптимистичная блокировка: сохранение только
	// поверх той ревизии, что была прочитана; api/arch_model_flow.go).
	Rev                int         `json:"rev,omitempty"`
	System             Node        `json:"system"`
	Actors             []Node      `json:"actors"`
	Externals          []Node      `json:"externals"`
	Containers         []Container `json:"containers"`
	Relations          []Rel       `json:"relations"`
	Components         []Component `json:"components,omitempty"`
	ComponentRelations []Rel       `json:"componentRelations,omitempty"`
	Tables             []Table     `json:"tables,omitempty"`
	// Platform — из паспорта PRD (platform.go), не от LLM.
	Platform *Platform `json:"platform,omitempty"`
	// Unstable — элементы, которые построило меньшинство прогонов консенсуса
	// (api/arch_consensus.go): в схемы не попали, ждут решения архитектора.
	Unstable []string `json:"unstable,omitempty"`
	// Operations и Scenarios — операции API и ключевые сценарии
	// (operations.go, scenarios.go): из них рисуются API и Sequence.
	Operations []Operation `json:"operations,omitempty"`
	Scenarios  []Scenario  `json:"scenarios,omitempty"`
	// C3Container — сервис, который раскрывает C3 (выбор архитектора); пусто —
	// сервис с наибольшим числом связей.
	C3Container string `json:"c3Container,omitempty"`
	// Basis — отпечатки входов, по которым построена модель (api/artifact_staleness.go).
	Basis map[string]string `json:"basis,omitempty"`
	// Provenance — последнее изменение модели: модель LLM, промпт, действие, автор.
	Provenance *Provenance `json:"provenance,omitempty"`
}

var (
	techDBRe    = regexp.MustCompile(`(?i)postgres|mysql|maria|mongo|clickhouse|oracle|mssql|sqlite|cassandra|elastic|opensearch|greenplum|ydb|s3|minio|хранилищ|база данных|\bбд\b`)
	techCacheRe = regexp.MustCompile(`(?i)redis|memcache|valkey|кэш|cache`)
	techQueueRe = regexp.MustCompile(`(?i)kafka|rabbit|nats|activemq|sqs|очеред|queue`)
	techUIRe    = regexp.MustCompile(`(?i)react|vue|angular|svelte|next\.js|frontend|spa|web ?ui|интерфейс|фронтенд|мобильн`)
)

func InferContainerKind(c Container) string {
	s := c.Tech + " " + c.Name
	switch {
	case techCacheRe.MatchString(s):
		return KindCache
	case techQueueRe.MatchString(s):
		return KindQueue
	case techDBRe.MatchString(s):
		return KindDB
	case techUIRe.MatchString(s):
		return KindUI
	}
	return KindService
}

func CleanText(s string) string {
	return strings.Join(strings.Fields(strings.NewReplacer(`"`, "'", "\n", " ", "\r", " ").Replace(s)), " ")
}

// Normalize — канонические id, известные виды, без дублей и висячих ссылок,
// всё отсортировано: одна и та же модель всегда рисуется одинаково.
func (m *Model) Normalize() {
	m.Version = archModelVersion
	m.System.ID = c4puml.CanonID(m.System.ID)
	if m.System.ID == "" {
		m.System.ID = "system"
	}
	m.System.Name, m.System.Description = CleanText(m.System.Name), CleanText(m.System.Description)
	used := map[string]bool{m.System.ID: true}

	normNodes := func(ns []Node) []Node {
		var out []Node
		for _, n := range ns {
			n.ID = c4puml.CanonID(n.ID)
			if n.ID == "" || used[n.ID] {
				continue
			}
			used[n.ID] = true
			n.Name, n.Description = CleanText(n.Name), CleanText(n.Description)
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

	var conts []Container
	renamed := map[string]string{} // контейнер с id системы → <id>_svc (связи к системе — к нему)
	for _, c := range m.Containers {
		c.ID = c4puml.CanonID(c.ID)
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
		c.Name, c.Tech, c.Description = CleanText(c.Name), CleanText(c.Tech), CleanText(c.Description)
		if c.Name == "" {
			c.Name = c.ID
		}
		switch c.Kind {
		case KindService, KindUI, KindDB, KindQueue, KindCache:
		default:
			c.Kind = InferContainerKind(c)
		}
		conts = append(conts, c)
	}
	sort.Slice(conts, func(i, j int) bool { return conts[i].ID < conts[j].ID })
	m.Containers = conts

	contIDs := map[string]bool{}
	for _, c := range m.Containers {
		contIDs[c.ID] = true
	}
	var comps []Component
	for _, c := range m.Components {
		c.ID, c.ContainerID = c4puml.CanonID(c.ID), c4puml.CanonID(c.ContainerID)
		if c.ID == "" || used[c.ID] || !contIDs[c.ContainerID] {
			continue
		}
		used[c.ID] = true
		c.Name, c.Tech, c.Description = CleanText(c.Name), CleanText(c.Tech), CleanText(c.Description)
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
			if r, ok := renamed[c4puml.CanonID(*p)]; ok {
				*p = r
			}
		}
	}
	m.Relations = normRels(m.Relations, l2)
	m.ComponentRelations = normRels(m.ComponentRelations, l3)

	tableIDs := map[string]bool{}
	var tables []Table
	for _, t := range m.Tables {
		t.ID = c4puml.CanonID(t.ID)
		if t.ID == "" || tableIDs[t.ID] {
			continue
		}
		tableIDs[t.ID] = true
		t.Name = CleanText(t.Name)
		if t.Name == "" {
			t.Name = t.ID
		}
		tables = append(tables, t)
	}
	sort.Slice(tables, func(i, j int) bool { return tables[i].ID < tables[j].ID })
	for i := range tables {
		seen := map[string]bool{}
		var fields []Field
		for _, f := range tables[i].Fields {
			f.Name = c4puml.CanonID(f.Name)
			if f.Name == "" || seen[f.Name] {
				continue
			}
			seen[f.Name] = true
			f.Type = strings.ToUpper(CleanText(f.Type))
			if f.Type == "" {
				f.Type = "TEXT"
			}
			if f.FK = c4puml.CanonID(f.FK); f.FK != "" && !tableIDs[f.FK] {
				f.FK = ""
			}
			var enum []string
			for _, v := range f.Enum {
				if v = strings.TrimSpace(strings.ReplaceAll(v, "'", "")); v != "" {
					enum = append(enum, v)
				}
			}
			f.Enum, f.Default = enum, CleanText(f.Default)
			fields = append(fields, f)
		}
		tables[i].Fields = fields
	}
	m.Tables = tables
	m.NormalizeOperations()
	m.NormalizeScenarios()
	opIDs := map[string]bool{}
	for _, op := range m.Operations {
		opIDs[op.ID] = true
	}
	for i := range m.Components {
		var ops []string
		for _, id := range m.Components[i].Operations {
			if id = c4puml.CanonID(id); opIDs[id] {
				ops = append(ops, id)
			}
		}
		m.Components[i].Operations = ops
	}
	if c, ok := m.ContainerByID(c4puml.CanonID(m.C3Container)); ok && (c.Kind == KindService || c.Kind == KindUI) {
		m.C3Container = c.ID
	} else {
		m.C3Container = ""
	}
}

func normRels(rels []Rel, known map[string]bool) []Rel {
	seen := map[string]bool{}
	var out []Rel
	for _, r := range rels {
		r.From, r.To = c4puml.CanonID(r.From), c4puml.CanonID(r.To)
		if r.From == r.To || !known[r.From] || !known[r.To] {
			continue
		}
		k := r.From + "->" + r.To
		if seen[k] {
			continue
		}
		seen[k] = true
		r.Label, r.Protocol = CleanText(r.Label), CleanText(r.Protocol)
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
func (m *Model) Valid() error {
	if strings.TrimSpace(m.System.Name) == "" {
		return fmt.Errorf("в модели нет системы")
	}
	if len(m.Containers) == 0 {
		return fmt.Errorf("в модели нет контейнеров")
	}
	return nil
}

func (m *Model) ContainerByID(id string) (Container, bool) {
	for _, c := range m.Containers {
		if c.ID == id {
			return c, true
		}
	}
	return Container{}, false
}

func (m *Model) ComponentsOf(containerID string) []Component {
	var out []Component
	for _, c := range m.Components {
		if c.ContainerID == containerID {
			out = append(out, c)
		}
	}
	return out
}

// c3Target — контейнер для C3: сервис/UI с наибольшим числом связей, при
// равенстве — первый по id (модель отсортирована).
func (m *Model) C3Target() (Container, bool) {
	if c, ok := m.ContainerByID(m.C3Container); ok && m.C3Container != "" {
		return c, true
	}
	deg := map[string]int{}
	for _, r := range m.Relations {
		deg[r.From]++
		deg[r.To]++
	}
	var best Container
	found := false
	for _, c := range m.Containers {
		if c.Kind != KindService && c.Kind != KindUI {
			continue
		}
		if !found || deg[c.ID] > deg[best.ID] {
			best, found = c, true
		}
	}
	return best, found
}

func (m *Model) Clone() *Model {
	b, _ := json.Marshal(m)
	var c Model
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(b, &c)
	return &c
}

func (m *Model) Equal(o *Model) bool {
	a, _ := json.Marshal(m)
	b, _ := json.Marshal(o)
	return string(a) == string(b)
}

// DropComponentsOf убирает компоненты контейнера и их связи.
func DropComponentsOf(m *Model, containerID string) bool {
	gone := map[string]bool{}
	var keep []Component
	for _, c := range m.Components {
		if c.ContainerID == containerID {
			gone[c.ID] = true
			continue
		}
		keep = append(keep, c)
	}
	if len(gone) == 0 {
		return false
	}
	m.Components = keep
	var rels []Rel
	for _, r := range m.ComponentRelations {
		if !gone[r.From] && !gone[r.To] {
			rels = append(rels, r)
		}
	}
	m.ComponentRelations = rels
	return true
}

// SchemaProvenance — происхождение схемы или модели архитектуры.
type Provenance struct {
	LLM           string            `json:"llm,omitempty"`           // провайдер · модель
	PromptVersion string            `json:"promptVersion,omitempty"` // promptcore.Version
	Action        string            `json:"action,omitempty"`        // analysis|generate|feedback|fresh|repair|batch|tech-mapping
	By            string            `json:"by,omitempty"`
	At            time.Time         `json:"at"`
	Inputs        map[string]string `json:"inputs,omitempty"` // отпечатки входов (artifacts)
}
