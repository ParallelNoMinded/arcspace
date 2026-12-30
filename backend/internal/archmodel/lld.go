package archmodel

import (
	"fmt"
	"sort"
	"strings"

	"arcspace/backend/internal/catalog"
)

// LLD-детализация компонента (F4): внутренняя схема контейнера из модели.
//
// По связям контейнера строятся слои: контроллеры (операции API), сервисы
// (бизнес-логика), репозитории (таблицы БД), события (очереди), кэш.
// Ничего не выдумывается: слои выводятся из операций, таблиц и связей модели.

// LLD — детализация контейнера.
type LLD struct {
	ContainerID   string   `json:"containerId"`
	ContainerName string   `json:"containerName"`
	Tech          string   `json:"tech,omitempty"`
	Kind          string   `json:"kind,omitempty"`
	// Controllers — операции API контейнера (контроллеры).
	Controllers []LLDController `json:"controllers,omitempty"`
	// Services — сервисы (бизнес-логика): по одной на домен операции.
	Services []LLDService `json:"services,omitempty"`
	// Repositories — репозитории: по одному на таблицу, связанную с контейнером.
	Repositories []LLDRepository `json:"repositories,omitempty"`
	// Events — события: очереди и кэш, с которыми связан контейнер.
	Events []LLDEvent `json:"events,omitempty"`
	// Dependencies — внешние зависимости контейнера (другие контейнеры, внешние системы).
	Dependencies []LLDDependency `json:"dependencies,omitempty"`
	// Puml — схема компонентов контейнера в PlantUML.
	Puml string `json:"puml,omitempty"`
	// Mermaid — та же схема в Mermaid.
	Mermaid string `json:"mermaid,omitempty"`
	// AltText — словесное описание для доступности.
	AltText string `json:"altText,omitempty"`
}

// LLDController — операция API как контроллер.
type LLDController struct {
	ID      string `json:"id"`
	Method  string `json:"method"`
	Path    string `json:"path"`
	Summary string `json:"summary,omitempty"`
	// Service — сервис, который обрабатывает операцию.
	Service string `json:"service,omitempty"`
	// Tables — таблицы, которые затрагивает операция.
	Tables []string `json:"tables,omitempty"`
}

// LLDService — сервис бизнес-логики.
type LLDService struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Controllers — операции, которые он обрабатывает.
	Controllers []string `json:"controllers,omitempty"`
	// Repositories — репозитории, которые он использует.
	Repositories []string `json:"repositories,omitempty"`
}

// LLDRepository — репозиторий таблицы.
type LLDRepository struct {
	ID    string `json:"id"`
	Table string `json:"table"`
	Name  string `json:"name"`
	// Fields — число полей таблицы.
	Fields int `json:"fields"`
}

// LLDEvent — событие (очередь или кэш).
type LLDEvent struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // queue|cache
}

// LLDDependency — внешняя зависимость контейнера.
type LLDDependency struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"` // container|external|actor
	// Label — подпись связи.
	Label string `json:"label,omitempty"`
}

// BuildLLD строит детализацию контейнера из модели. Второй результат false —
// контейнер не найден.
func (m *Model) BuildLLD(containerID string) (*LLD, bool) {
	if m == nil {
		return nil, false
	}
	c, ok := m.ContainerByID(containerID)
	if !ok {
		return nil, false
	}
	lld := &LLD{
		ContainerID:   c.ID,
		ContainerName: c.Name,
		Tech:          c.Tech,
		Kind:          c.Kind,
	}

	// Операции контейнера → контроллеры и сервисы.
	ops := make([]Operation, 0)
	for _, op := range m.Operations {
		if op.ContainerID == c.ID {
			ops = append(ops, op)
		}
	}
	sort.Slice(ops, func(i, j int) bool {
		if ops[i].Path != ops[j].Path {
			return ops[i].Path < ops[j].Path
		}
		return ops[i].Method < ops[j].Method
	})

	// Сервисы: по одному на первый сегмент пути (домен).
	svcByDomain := map[string]*LLDService{}
	var svcOrder []string
	repoByTable := map[string]bool{}
	for _, op := range ops {
		domain := pathDomain(op.Path)
		svcID := "svc_" + domain
		svc, exists := svcByDomain[svcID]
		if !exists {
			svc = &LLDService{ID: svcID, Name: "Сервис " + domain}
			svcByDomain[svcID] = svc
			svcOrder = append(svcOrder, svcID)
		}
		svc.Controllers = append(svc.Controllers, op.ID)
		for _, t := range op.Tables {
			repoID := "repo_" + t
			if !repoByTable[t] {
				repoByTable[t] = true
			}
			if !containsStr(svc.Repositories, repoID) {
				svc.Repositories = append(svc.Repositories, repoID)
			}
		}
		lld.Controllers = append(lld.Controllers, LLDController{
			ID:      op.ID,
			Method:  op.Method,
			Path:    op.Path,
			Summary: op.Summary,
			Service: svcID,
			Tables:  op.Tables,
		})
	}
	sort.Strings(svcOrder)
	for _, id := range svcOrder {
		lld.Services = append(lld.Services, *svcByDomain[id])
	}

	// Репозитории: таблицы из операций + таблицы, связанные с контейнером по связям.
	tables := map[string]bool{}
	for t := range repoByTable {
		tables[t] = true
	}
	for _, r := range m.Relations {
		if r.From == c.ID || r.To == c.ID {
			other := r.To
			if r.To == c.ID {
				other = r.From
			}
			if _, ok := m.tableByID(other); ok {
				tables[other] = true
			}
		}
	}
	tableIDs := make([]string, 0, len(tables))
	for t := range tables {
		tableIDs = append(tableIDs, t)
	}
	sort.Strings(tableIDs)
	for _, t := range tableIDs {
		tbl, _ := m.tableByID(t)
		lld.Repositories = append(lld.Repositories, LLDRepository{
			ID:     "repo_" + t,
			Table:  t,
			Name:   "Репозиторий " + tbl.Name,
			Fields: len(tbl.Fields),
		})
	}

	// События и зависимости: соседи контейнера по связям.
	seen := map[string]bool{}
	for _, r := range m.Relations {
		other := ""
		label := r.Label
		switch c.ID {
		case r.From:
			other = r.To
		case r.To:
			other = r.From
		}
		if other == "" || seen[other] {
			continue
		}
		seen[other] = true
		if oc, ok := m.ContainerByID(other); ok {
			switch oc.Kind {
			case KindQueue, KindCache:
				lld.Events = append(lld.Events, LLDEvent{ID: oc.ID, Name: oc.Name, Kind: oc.Kind})
				continue
			case KindDB:
				continue // БД — в репозиториях, не в зависимостях
			}
			lld.Dependencies = append(lld.Dependencies, LLDDependency{
				ID: oc.ID, Name: oc.Name, Kind: "container", Label: label,
			})
			continue
		}
		if _, ok := m.tableByID(other); ok {
			continue // таблицы уже в репозиториях
		}
		if e, ok := m.externalByID(other); ok {
			lld.Dependencies = append(lld.Dependencies, LLDDependency{
				ID: e.ID, Name: e.Name, Kind: "external", Label: label,
			})
			continue
		}
		if a, ok := m.actorByID(other); ok {
			lld.Dependencies = append(lld.Dependencies, LLDDependency{
				ID: a.ID, Name: a.Name, Kind: "actor", Label: label,
			})
		}
	}
	sort.Slice(lld.Dependencies, func(i, j int) bool { return lld.Dependencies[i].ID < lld.Dependencies[j].ID })
	sort.Slice(lld.Events, func(i, j int) bool { return lld.Events[i].ID < lld.Events[j].ID })

	lld.Puml = lld.renderPuml()
	lld.Mermaid = lld.renderMermaid()
	lld.AltText = lld.altText()
	return lld, true
}

// pathDomain — домен из пути операции: первый непустой сегмент.
func pathDomain(path string) string {
	for _, seg := range strings.Split(path, "/") {
		if seg = strings.TrimSpace(seg); seg != "" {
			return seg
		}
	}
	return "root"
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func (m *Model) tableByID(id string) (Table, bool) {
	for _, t := range m.Tables {
		if t.ID == id {
			return t, true
		}
	}
	return Table{}, false
}

func (m *Model) externalByID(id string) (Node, bool) {
	for _, e := range m.Externals {
		if e.ID == id {
			return e, true
		}
	}
	return Node{}, false
}

func (m *Model) actorByID(id string) (Node, bool) {
	for _, a := range m.Actors {
		if a.ID == id {
			return a, true
		}
	}
	return Node{}, false
}

// renderPuml — схема компонентов контейнера в PlantUML.
func (l *LLD) renderPuml() string {
	var b strings.Builder
	b.WriteString("@startuml\n!include <C4/C4_Component>\nLAYOUT_TOP_DOWN()\n\n")
	b.WriteString(fmt.Sprintf("Container_Boundary(%s, %s) {\n", l.ContainerID, q(l.ContainerName)))
	for _, ctrl := range l.Controllers {
		b.WriteString(fmt.Sprintf("  Component(%s, %s, %s)\n", ctrl.ID, q(ctrl.Method+" "+ctrl.Path), q(ctrl.Summary)))
	}
	for _, svc := range l.Services {
		b.WriteString(fmt.Sprintf("  Component(%s, %s, %s)\n", svc.ID, q(svc.Name), q("Бизнес-логика")))
	}
	for _, repo := range l.Repositories {
		b.WriteString(fmt.Sprintf("  Component(%s, %s, %s)\n", repo.ID, q(repo.Name), q("Доступ к данным")))
	}
	b.WriteString("}\n\n")
	for _, ctrl := range l.Controllers {
		if ctrl.Service != "" {
			b.WriteString(fmt.Sprintf("Rel(%s, %s, %s)\n", ctrl.ID, ctrl.Service, q("Вызывает")))
		}
	}
	for _, svc := range l.Services {
		for _, repo := range svc.Repositories {
			b.WriteString(fmt.Sprintf("Rel(%s, %s, %s)\n", svc.ID, repo, q("Читает и пишет")))
		}
	}
	for _, ev := range l.Events {
		b.WriteString(fmt.Sprintf("Component(%s, %s, %s)\n", ev.ID, q(ev.Name), q("Событие")))
	}
	for _, dep := range l.Dependencies {
		b.WriteString(fmt.Sprintf("Component(%s, %s, %s)\n", dep.ID, q(dep.Name), q("Зависимость")))
	}
	b.WriteString("SHOW_LEGEND()\n@enduml")
	return b.String()
}

// renderMermaid — та же схема в Mermaid.
func (l *LLD) renderMermaid() string {
	var b strings.Builder
	b.WriteString("flowchart TD\n")
	b.WriteString(fmt.Sprintf("  subgraph %s[%s]\n", mermaidID(l.ContainerID), mermaidText(l.ContainerName)))
	for _, ctrl := range l.Controllers {
		b.WriteString(fmt.Sprintf("    %s[%s]\n", mermaidID(ctrl.ID), mermaidText(ctrl.Method+" "+ctrl.Path)))
	}
	for _, svc := range l.Services {
		b.WriteString(fmt.Sprintf("    %s[%s]\n", mermaidID(svc.ID), mermaidText(svc.Name)))
	}
	for _, repo := range l.Repositories {
		b.WriteString(fmt.Sprintf("    %s[%s]\n", mermaidID(repo.ID), mermaidText(repo.Name)))
	}
	b.WriteString("  end\n")
	for _, ctrl := range l.Controllers {
		if ctrl.Service != "" {
			b.WriteString(fmt.Sprintf("  %s --> %s\n", mermaidID(ctrl.ID), mermaidID(ctrl.Service)))
		}
	}
	for _, svc := range l.Services {
		for _, repo := range svc.Repositories {
			b.WriteString(fmt.Sprintf("  %s --> %s\n", mermaidID(svc.ID), mermaidID(repo)))
		}
	}
	for _, ev := range l.Events {
		b.WriteString(fmt.Sprintf("  %s[%s]\n", mermaidID(ev.ID), mermaidText(ev.Name)))
	}
	for _, dep := range l.Dependencies {
		b.WriteString(fmt.Sprintf("  %s[%s]\n", mermaidID(dep.ID), mermaidText(dep.Name)))
	}
	return b.String()
}

// altText — словесное описание LLD.
func (l *LLD) altText() string {
	var b strings.Builder
	b.WriteString("Детализация контейнера " + CleanText(l.ContainerName))
	if l.Tech != "" {
		b.WriteString(" (" + CleanText(l.Tech) + ")")
	}
	b.WriteString(". ")
	b.WriteString(fmt.Sprintf("Контроллеров: %d, сервисов: %d, репозиториев: %d", len(l.Controllers), len(l.Services), len(l.Repositories)))
	if len(l.Events) > 0 {
		b.WriteString(fmt.Sprintf(", событий: %d", len(l.Events)))
	}
	if len(l.Dependencies) > 0 {
		b.WriteString(fmt.Sprintf(", зависимостей: %d", len(l.Dependencies)))
	}
	b.WriteString(".")
	return b.String()
}

// CatalogKind — тип компонента каталога для контейнера модели.
func CatalogKind(c Container) catalog.Kind {
	switch c.Kind {
	case KindUI:
		return catalog.KindUI
	case KindDB:
		return catalog.KindDB
	case KindCache:
		return catalog.KindCache
	case KindQueue:
		return catalog.KindQueue
	}
	if comp, ok := catalog.Resolve(c.Tech + " " + c.Name); ok {
		return comp.Kind
	}
	return catalog.KindService
}
