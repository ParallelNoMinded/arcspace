package api

// Реестр архитектуры для промптов (ADR-040): каждая следующая схема получает
// идентификаторы уже готовых элементов, а не summary предыдущей. Выбор
// контейнера для C3 и истории для Sequence делает код, детерминированно,
// а не модель.

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// diagramOrder — порядок генерации: каждая схема опирается на предыдущие.
var diagramOrder = []string{"c1", "c2", "c3", "deploy", "er", "api", "sequence"}

// orderDiagramTypes — типы в порядке diagramOrder (неизвестные — в конце, как были).
func orderDiagramTypes(types []string) []string {
	rank := map[string]int{}
	for i, t := range diagramOrder {
		rank[t] = i
	}
	out := append([]string{}, types...)
	sort.SliceStable(out, func(i, j int) bool {
		ri, iok := rank[out[i]]
		rj, jok := rank[out[j]]
		if !iok || !jok {
			return iok && !jok
		}
		return ri < rj
	})
	return out
}

const registryHeader = `## Реестр архитектуры (ОБЯЗАТЕЛЕН)
Элементы ниже уже есть на других схемах проекта. Для них используй ТОЛЬКО эти id — 1-в-1, без переименований,
и те же названия и технологии. Новые элементы — только там, где это прямо разрешено правилами схемы.
`

func registryLine(e archElem) string {
	s := "- " + e.ID
	if e.Label != "" {
		s += " «" + e.Label + "»"
	}
	if e.Tech != "" {
		s += " [" + e.Tech + "]"
	}
	return s
}

func registrySection(title string, es []archElem) string {
	es = uniqElems(es)
	if len(es) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n" + title + ":\n")
	for _, e := range es {
		b.WriteString(registryLine(e) + "\n")
	}
	return b.String()
}

// c3TargetContainer — контейнер C2 для C3: сервис (не БД и не очередь) с
// наибольшим числом связей; при равенстве — первый по id.
func c3TargetContainer(c2 pumlDiagram) (archElem, bool) {
	deg := map[string]int{}
	for _, r := range c2.Rels {
		deg[canonID(r[0])]++
		deg[canonID(r[1])]++
	}
	var best archElem
	found := false
	for _, e := range elemsOfKind(c2.Elems, kindContainer) {
		if e.DB || e.Queue {
			continue
		}
		k := canonID(e.ID)
		if !found || deg[k] > deg[canonID(best.ID)] || (deg[k] == deg[canonID(best.ID)] && k < canonID(best.ID)) {
			best, found = e, true
		}
	}
	return best, found
}

// neighbours — элементы схемы, связанные Rel с id.
func neighbours(d pumlDiagram, id string) []archElem {
	k := canonID(id)
	ids := map[string]bool{}
	for _, r := range d.Rels {
		a, b := canonID(r[0]), canonID(r[1])
		if a == k {
			ids[b] = true
		}
		if b == k {
			ids[a] = true
		}
	}
	var out []archElem
	for _, e := range d.Elems {
		if ids[canonID(e.ID)] && e.Kind != kindBoundary {
			out = append(out, e)
		}
	}
	return out
}

var (
	// supportStoryRe — служебные истории (вход, среды, документация): не
	// ключевой сценарий системы.
	supportStoryRe = regexp.MustCompile(`(?i)вход|логин|авториз|аутентиф|регистрац|\bрол[иья]\b|login|auth|sign.?in|сред[аыу]?\b|инфраструкт|документац|обучени|передач|журнал|аудит`)
	optionStoryRe  = regexp.MustCompile(`(?i)опци|option`)
)

// sequenceStory — история для Sequence: ключевой сценарий, а не первая по
// порядку WBS. Балл — сколько элементов архитектуры (vocab: названия и id
// контейнеров, таблицы) история задействует; служебные истории и опции —
// в конце. При равенстве — порядок WBS.
func sequenceStory(stories []WBSStory, vocab []string) (WBSStory, bool) {
	if len(stories) == 0 {
		return WBSStory{}, false
	}
	keys := map[string]bool{}
	for _, v := range vocab {
		if k := strings.ToLower(strings.TrimSpace(v)); len([]rune(k)) >= 3 {
			keys[k] = true
		}
	}
	score := func(s WBSStory) int {
		text := strings.ToLower(s.Name + " " + s.Description + " " + s.AcceptanceCriteria)
		n := 0
		for k := range keys {
			if strings.Contains(text, k) {
				n++
			}
		}
		if supportStoryRe.MatchString(s.Name) {
			n -= 100
		}
		if optionStoryRe.MatchString(s.Name + " " + s.ComplexityLabel) {
			n -= 50
		}
		return n
	}
	best, bestScore := stories[0], score(stories[0])
	for _, s := range stories[1:] {
		if sc := score(s); sc > bestScore {
			best, bestScore = s, sc
		}
	}
	return best, true
}

// sequenceVocab — названия и id контейнеров C2 и таблиц ERD для выбора сценария.
func sequenceVocab(f archFacts) []string {
	var out []string
	for _, e := range elemsOfKind(f.C2.Elems, kindContainer) {
		out = append(out, e.Label, strings.ReplaceAll(e.ID, "_", " "))
	}
	for _, t := range f.ER.Tables {
		out = append(out, t.ID)
	}
	return out
}

const registryStoriesLimit = 40

// diagramContextFor — реестр для промпта схемы tab по уже готовым артефактам.
// Пусто — реестра нет (тогда промпт строится по одному PRD).
func diagramContextFor(tab string, in CheckInput, stories []WBSStory) string {
	f := extractArchFacts(in)
	c1c2 := append(append([]archElem{}, f.C1.Elems...), f.C2.Elems...)
	var b strings.Builder
	switch tab {
	case "c2":
		b.WriteString(registrySection("Акторы C1 (Person — снаружи границы)", elemsOfKind(f.C1.Elems, kindActor)))
		b.WriteString(registrySection("Система C1 (её id — id System_Boundary)", elemsOfKind(f.C1.Elems, kindSystem)))
		b.WriteString(registrySection("Внешние системы C1 (System_Ext — все до одной, снаружи границы)", elemsOfKind(f.C1.Elems, kindExternal)))
	case "c3":
		target, ok := c3TargetContainer(f.C2)
		if !ok {
			return ""
		}
		b.WriteString(fmt.Sprintf("\nДекомпозируй контейнер C2 %s: Container_Boundary(%s, %q) — id границы = id контейнера.\n",
			registryLine(target)[2:], target.ID, target.Label))
		b.WriteString(registrySection("Связанные с ним элементы C2 (снаружи границы, те же id и макросы)", neighbours(f.C2, target.ID)))
	case "deploy":
		b.WriteString(registrySection("Контейнеры C2 (каждый ровно один раз внутри Deployment_Node, те же id)", elemsOfKind(f.C2.Elems, kindContainer)))
		b.WriteString(registrySection("Внешние системы (System_Ext вне узлов, те же id)", elemsOfKind(c1c2, kindExternal)))
	case "er":
		var dbs []archElem
		for _, e := range elemsOfKind(f.C2.Elems, kindContainer) {
			if e.DB && !nonDBTechRe.MatchString(e.Tech+" "+e.Label) {
				dbs = append(dbs, e)
			}
		}
		b.WriteString(registrySection("Базы данных C2 (таблицы ERD хранятся в них)", dbs))
		b.WriteString(storiesSection(stories))
	case "api":
		if len(f.ER.Tables) > 0 {
			b.WriteString("\nТаблицы ERD (имена ресурсов и поля схем — из них; операции — по историям ниже, у каждой x-stories):\n")
			for _, t := range f.ER.Tables {
				line := "- " + t.ID
				if len(t.Fields) > 0 {
					line += ": " + strings.Join(t.Fields, ", ")
				}
				b.WriteString(line + "\n")
			}
		}
		b.WriteString(registrySection("Контейнеры C2 (API реализует сервис из этого списка)", elemsOfKind(f.C2.Elems, kindContainer)))
		b.WriteString(storiesSection(stories))
	case "sequence":
		if s, ok := sequenceStory(stories, sequenceVocab(f)); ok {
			b.WriteString(fmt.Sprintf("\nСценарий: история %s «%s».\n%s\n", s.ID, s.Name, truncate(s.Description+" "+s.AcceptanceCriteria, 600)))
		}
		b.WriteString(registrySection("Участники — только из этого списка (participant/actor/database с теми же id, label — в кавычках)",
			append(elemsOfKind(c1c2, kindActor, kindContainer, kindExternal), elemsOfKind(f.C3.Elems, kindComponent)...)))
		if len(f.API.Endpoints) > 0 {
			b.WriteString("\nЭндпоинты OpenAPI (вызовы к API — только они, в формате \"METHOD /path\"):\n")
			for _, ep := range f.API.Endpoints {
				b.WriteString("- " + ep.Method + " " + ep.Path + "\n")
			}
		}
	default:
		return ""
	}
	body := b.String()
	if strings.TrimSpace(body) == "" {
		return ""
	}
	return registryHeader + body
}

func storiesSection(stories []WBSStory) string {
	if len(stories) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nИстории WBS (сущности и операции берутся из них):\n")
	for i, s := range stories {
		if i == registryStoriesLimit {
			b.WriteString(fmt.Sprintf("- … ещё %d\n", len(stories)-registryStoriesLimit))
			break
		}
		b.WriteString("- " + s.ID + " " + s.Name + "\n")
	}
	return b.String()
}

// tasksArchContext — реестр архитектуры для промпта задач WBS: id, которые
// задачи указывают в archRefs. Пусто — схем и спеки нет.
func tasksArchContext(in CheckInput) string {
	a := archContextFrom(in)
	if a.empty() {
		return ""
	}
	var b strings.Builder
	b.WriteString("Architecture registry / Реестр архитектуры (называй задачи этими терминами; в \"archRefs\" — id из этих списков, которые задача создаёт или меняет):\n")
	list := func(title string, xs []string) {
		if len(xs) > 0 {
			b.WriteString("- " + title + ": " + strings.Join(xs, ", ") + "\n")
		}
	}
	list("контейнеры", a.Containers)
	list("внешние системы", a.ExternalSystems)
	list("таблицы", a.Tables)
	list("пути API", a.APIPaths)
	if a.HasUI {
		b.WriteString("- в архитектуре есть пользовательский интерфейс — нужны задачи фронтенда\n")
	}
	return b.String()
}
