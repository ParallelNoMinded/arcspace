package api

// Метрика дрейфа между двумя генерациями (проектами) D ∈ [0, 1]: насколько
// разошлись архитектура и WBS. 0 — совпали, 1 — ничего общего. Детерминирована:
// сопоставление элементов жадное по (сходство desc, индекс A, индекс B), без LLM.
// Позиционные id (PHASE-001, US-003) не используются — сопоставление по
// содержимому: канонический id/название + основы слов + совпадение родителя.

import (
	"math"
	"sort"
	"strings"
)

const driftMetricVersion = "d2"

// Пороги вердикта дрейфа (при одинаковых вводных).
const (
	driftExcellent = 0.05
	driftOK        = 0.15
	driftWarn      = 0.25
)

type DriftComponent struct {
	Key        string   `json:"key"`
	Title      string   `json:"title"`
	Similarity float64  `json:"similarity"`
	Weight     float64  `json:"weight"`
	Applicable bool     `json:"applicable"`
	CountA     int      `json:"countA,omitempty"`
	CountB     int      `json:"countB,omitempty"`
	Matched    int      `json:"matched,omitempty"`
	OnlyA      []string `json:"onlyA,omitempty"`
	OnlyB      []string `json:"onlyB,omitempty"`
}

type DriftSection struct {
	Drift      float64          `json:"drift"`
	Applicable bool             `json:"applicable"`
	Components []DriftComponent `json:"components"`
}

type DriftReport struct {
	Version   string  `json:"version"`
	Drift     float64 `json:"drift"`
	Stability float64 `json:"stability"` // 100·(1 − drift)
	Verdict   string  `json:"verdict"`   // excellent|ok|warn|alarm|insufficient
	// SameInputs — PRD обоих проектов совпадает (по хэшу); nil — PRD нет.
	SameInputs    *bool        `json:"sameInputs,omitempty"`
	HoursA        float64      `json:"hoursA"`
	HoursB        float64      `json:"hoursB"`
	HoursDeltaPct float64      `json:"hoursDeltaPct"`
	Arch          DriftSection `json:"arch"`
	WBS           DriftSection `json:"wbs"`
}

// driftItem — сопоставляемый элемент: ключ (точное совпадение), название
// (нечёткое), родитель (бонус за совпавших родителей).
type driftItem struct {
	Key    string
	Label  string
	Parent string
	ID     string
}

const (
	driftParentBonus = 0.1
	simExactKey      = 2.0
	simExactLabel    = 1.5
)

// matchItems — детерминированное жадное сопоставление a↔b. parentMap —
// сопоставление родителей (id в A → id в B). exactOnly — только по ключу.
// Возвращает индекс в b для каждого a (−1 — нет пары).
func matchItems(a, b []driftItem, threshold float64, exactOnly bool, parentMap map[string]string) []int {
	type cand struct {
		i, j int
		sim  float64
	}
	var cs []cand
	if exactOnly {
		byKey := map[string][]int{}
		for j := range b {
			byKey[b[j].Key] = append(byKey[b[j].Key], j)
		}
		for i := range a {
			if a[i].Key == "" {
				continue
			}
			for _, j := range byKey[a[i].Key] {
				cs = append(cs, cand{i, j, simExactKey})
			}
		}
	} else {
		stemsB := make([]map[string]bool, len(b))
		labelB := make([]string, len(b))
		for j := range b {
			stemsB[j] = calibStems(b[j].Label)
			labelB[j] = canonID(b[j].Label)
		}
		for i := range a {
			stemsA := calibStems(a[i].Label)
			la := canonID(a[i].Label)
			pa, hasParent := "", false
			if a[i].Parent != "" && parentMap != nil {
				pa, hasParent = parentMap[a[i].Parent]
			}
			for j := range b {
				var sim float64
				switch {
				case a[i].Key != "" && a[i].Key == b[j].Key:
					sim = simExactKey
				case la != "" && la == labelB[j]:
					sim = simExactLabel
				default:
					sim = similarity(stemsA, stemsB[j])
				}
				if hasParent && pa == b[j].Parent {
					sim += driftParentBonus
				}
				if sim >= threshold {
					cs = append(cs, cand{i, j, sim})
				}
			}
		}
	}
	sort.SliceStable(cs, func(x, y int) bool {
		if cs[x].sim != cs[y].sim {
			return cs[x].sim > cs[y].sim
		}
		if cs[x].i != cs[y].i {
			return cs[x].i < cs[y].i
		}
		return cs[x].j < cs[y].j
	})
	res := make([]int, len(a))
	for i := range res {
		res[i] = -1
	}
	usedB := make([]bool, len(b))
	for _, c := range cs {
		if res[c.i] < 0 && !usedB[c.j] {
			res[c.i] = c.j
			usedB[c.j] = true
		}
	}
	return res
}

func itemName(it driftItem) string {
	if it.Label != "" {
		return it.Label
	}
	return it.Key
}

// jaccardComponent — сходство множеств через сопоставление.
func jaccardComponent(key, title string, w float64, a, b []driftItem, match []int) DriftComponent {
	c := DriftComponent{Key: key, Title: title, Weight: w, CountA: len(a), CountB: len(b),
		Applicable: len(a)+len(b) > 0}
	usedB := make([]bool, len(b))
	for i, j := range match {
		if j >= 0 {
			c.Matched++
			usedB[j] = true
		} else {
			c.OnlyA = append(c.OnlyA, itemName(a[i]))
		}
	}
	for j, u := range usedB {
		if !u {
			c.OnlyB = append(c.OnlyB, itemName(b[j]))
		}
	}
	sort.Strings(c.OnlyA)
	sort.Strings(c.OnlyB)
	c.OnlyA, c.OnlyB = capMisses(c.OnlyA), capMisses(c.OnlyB)
	if c.Applicable {
		c.Similarity = round3(float64(c.Matched) / float64(len(a)+len(b)-c.Matched))
	}
	return c
}

func sectionDrift(cs []DriftComponent) DriftSection {
	s := DriftSection{Components: cs}
	sum, wsum := 0.0, 0.0
	for _, c := range cs {
		if c.Applicable {
			sum += c.Weight * c.Similarity
			wsum += c.Weight
		}
	}
	if wsum > 0 {
		s.Applicable = true
		s.Drift = round3(1 - sum/wsum)
	}
	return s
}

// ─── Архитектура ───────────────────────────────────────────────────────────

type archKind struct {
	key, title string
	w          float64
}

var driftArchKinds = []archKind{
	{"containers", "Контейнеры C2", 0.15},
	{"externals", "Внешние системы", 0.05},
	{"actors", "Акторы", 0.05},
	{"systems", "Системы (C1)", 0},
	{"components", "Компоненты C3", 0.10},
	{"tables", "Таблицы ERD", 0.15},
	{"endpoints", "Эндпоинты OpenAPI", 0.10},
	{"deploy_nodes", "Узлы развёртывания", 0.05},
}

// Веса компонент архитектуры вне driftArchKinds (сумма всех — 1).
const (
	driftWeightRelations  = 0.25
	driftWeightDiagrams   = 0.05
	driftWeightAttributes = 0.05
)

func uniqElems(es []archElem) []archElem {
	seen := map[string]bool{}
	var out []archElem
	for _, e := range es {
		k := canonID(e.ID)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, e)
	}
	return out
}

func elemItems(es []archElem) []driftItem {
	out := make([]driftItem, 0, len(es))
	for _, e := range uniqElems(es) {
		lab := e.Label
		if lab == "" {
			lab = e.ID
		}
		out = append(out, driftItem{Key: canonID(e.ID), Label: lab, ID: e.ID})
	}
	return out
}

type archRun struct {
	facts archFacts
	kinds map[string][]driftItem
	elems map[string][]archElem // для атрибутов (tech)
}

func newArchRun(in CheckInput) archRun {
	f := extractArchFacts(in)
	all := append(append(append(append([]archElem{}, f.C1.Elems...), f.C2.Elems...), f.C3.Elems...), f.Deploy.Elems...)
	r := archRun{facts: f, kinds: map[string][]driftItem{}, elems: map[string][]archElem{}}
	set := func(k string, es []archElem) {
		r.elems[k] = uniqElems(es)
		r.kinds[k] = elemItems(es)
	}
	set("containers", elemsOfKind(f.C2.Elems, kindContainer))
	set("externals", elemsOfKind(all, kindExternal))
	set("actors", elemsOfKind(all, kindActor))
	set("systems", elemsOfKind(append(append([]archElem{}, f.C1.Elems...), f.C2.Elems...), kindSystem))
	set("components", elemsOfKind(f.C3.Elems, kindComponent))
	set("deploy_nodes", elemsOfKind(f.Deploy.Elems, kindNode))
	for _, t := range f.ER.Tables {
		lab := t.Label
		if lab == "" {
			lab = t.ID
		}
		r.kinds["tables"] = append(r.kinds["tables"], driftItem{Key: canonID(t.ID), Label: lab, ID: t.ID})
	}
	for _, ep := range f.API.Endpoints {
		k := ep.Method + " " + ep.Path
		r.kinds["endpoints"] = append(r.kinds["endpoints"], driftItem{Key: k, Label: k})
	}
	return r
}

// archRel — связь схемы: вкладка и канонические id концов. Вкладка входит в
// ключ: та же пара на другой схеме не заменяет пропавшую связь этой схемы.
type archRel struct{ tab, from, to string }

func (r archRun) rels() []archRel {
	var out []archRel
	for _, d := range []struct {
		tab  string
		rels [][2]string
	}{{"c1", r.facts.C1.Rels}, {"c2", r.facts.C2.Rels}, {"c3", r.facts.C3.Rels},
		{"deploy", r.facts.Deploy.Rels}, {"sequence", r.facts.Seq.Msgs}} {
		for _, rel := range d.rels {
			out = append(out, archRel{d.tab, canonID(rel[0]), canonID(rel[1])})
		}
	}
	return out
}

// presentTabs — какие из 7 артефактов есть.
func (r archRun) presentTabs() []driftItem {
	var out []driftItem
	f := r.facts
	for _, t := range []struct {
		tab string
		ok  bool
	}{{"c1", f.C1.Present}, {"c2", f.C2.Present}, {"c3", f.C3.Present}, {"deploy", f.Deploy.Present},
		{"sequence", f.Seq.Present}, {"er", f.ER.Present}, {"api", f.API.Present}} {
		if t.ok {
			out = append(out, driftItem{Key: t.tab, Label: t.tab})
		}
	}
	return out
}

func driftArch(a, b archRun) DriftSection {
	var cs []DriftComponent
	idMap := map[string]string{} // canon id в B → canon id в A
	matches := map[string][]int{}
	for _, k := range driftArchKinds {
		ia, ib := a.kinds[k.key], b.kinds[k.key]
		m := matchItems(ia, ib, 0.5, k.key == "endpoints", nil)
		matches[k.key] = m
		for i, j := range m {
			if j >= 0 && k.key != "endpoints" {
				idMap[ib[j].Key] = ia[i].Key
			}
		}
		cs = append(cs, jaccardComponent(k.key, k.title, k.w, ia, ib, m))
	}

	// Связи: концы B переводятся в id A через сопоставление элементов.
	relSet := func(rels []archRel, tr func(string) string) map[string]bool {
		s := map[string]bool{}
		for _, r := range rels {
			if r.from != r.to { // вызов самого себя в Sequence — не связь
				s[r.tab+": "+tr(r.from)+" -> "+tr(r.to)] = true
			}
		}
		return s
	}
	ra := relSet(a.rels(), func(s string) string { return s })
	// Несопоставленный id B остаётся как есть: элементы, которых нет в видах
	// сравнения (контейнер только в Deploy), совпадают по каноническому id.
	rb := relSet(b.rels(), func(s string) string {
		if m, ok := idMap[s]; ok {
			return m
		}
		return s
	})
	var ia, ib []driftItem
	for _, k := range sortedKeys(ra) {
		ia = append(ia, driftItem{Key: k, Label: k})
	}
	for _, k := range sortedKeys(rb) {
		ib = append(ib, driftItem{Key: k, Label: k})
	}
	cs = append(cs, jaccardComponent("relations", "Связи между элементами (по схемам)", driftWeightRelations, ia, ib, matchItems(ia, ib, 0, true, nil)))
	ta0, tb0 := a.presentTabs(), b.presentTabs()
	cs = append(cs, jaccardComponent("diagrams", "Состав схем", driftWeightDiagrams, ta0, tb0, matchItems(ta0, tb0, 0, true, nil)))

	// Атрибуты сопоставленных: технология контейнера, поля таблицы.
	attrSum, attrN := 0.0, 0
	var changed []string
	ca, cb := a.elems["containers"], b.elems["containers"]
	for i, j := range matches["containers"] {
		if j < 0 {
			continue
		}
		attrN++
		if canonID(ca[i].Tech) == canonID(cb[j].Tech) {
			attrSum++
		} else {
			changed = append(changed, ca[i].ID+": "+ca[i].Tech+" → "+cb[j].Tech)
		}
	}
	ta, tb := a.facts.ER.Tables, b.facts.ER.Tables
	for i, j := range matches["tables"] {
		if j < 0 {
			continue
		}
		attrN++
		fa, fb := map[string]bool{}, map[string]bool{}
		for _, x := range ta[i].Fields {
			fa[x] = true
		}
		for _, x := range tb[j].Fields {
			fb[x] = true
		}
		s := 1.0
		if len(fa)+len(fb) > 0 {
			s = similarity(fa, fb)
		}
		attrSum += s
		if s < 1 {
			changed = append(changed, "erd "+ta[i].ID+": поля")
		}
	}
	attr := DriftComponent{Key: "attributes", Title: "Технологии контейнеров и поля таблиц", Weight: driftWeightAttributes,
		Applicable: attrN > 0, Matched: attrN}
	if attrN > 0 {
		attr.Similarity = round3(attrSum / float64(attrN))
	}
	sort.Strings(changed)
	attr.OnlyB = capMisses(changed)
	cs = append(cs, attr)
	return sectionDrift(cs)
}

// ─── WBS ───────────────────────────────────────────────────────────────────

func nameKey(s string) string {
	return strings.Join(strings.Fields(lowerNoYo(s)), " ")
}

func driftWBS(a, b qualityWBS) (DriftSection, float64, float64) {
	phItems := func(w qualityWBS) []driftItem {
		out := make([]driftItem, 0, len(w.Phases))
		for _, p := range w.Phases {
			out = append(out, driftItem{Key: nameKey(p.Name), Label: p.Name, ID: p.ID})
		}
		return out
	}
	epItems := func(w qualityWBS) []driftItem {
		out := make([]driftItem, 0, len(w.Epics))
		for _, e := range w.Epics {
			out = append(out, driftItem{Key: nameKey(e.Name), Label: e.Name, Parent: e.PhaseID, ID: e.ID})
		}
		return out
	}
	stItems := func(w qualityWBS) []driftItem {
		out := make([]driftItem, 0, len(w.Stories))
		for _, s := range w.Stories {
			out = append(out, driftItem{Key: nameKey(s.Name), Label: s.Name, Parent: s.EpicID, ID: s.ID})
		}
		return out
	}
	tkItems := func(w qualityWBS) []driftItem {
		out := make([]driftItem, 0, len(w.Tasks))
		for _, t := range w.Tasks {
			out = append(out, driftItem{Key: nameKey(t.Name), Label: t.Name, Parent: t.StoryID, ID: t.ID})
		}
		return out
	}
	idMap := func(ia, ib []driftItem, m []int) map[string]string {
		out := map[string]string{}
		for i, j := range m {
			if j >= 0 {
				out[ia[i].ID] = ib[j].ID
			}
		}
		return out
	}
	f1 := func(key, title string, w float64, ia, ib []driftItem, m []int) DriftComponent {
		c := jaccardComponent(key, title, w, ia, ib, m)
		if c.Applicable {
			c.Similarity = round3(2 * float64(c.Matched) / float64(len(ia)+len(ib)))
		}
		return c
	}

	pa, pb := phItems(a), phItems(b)
	mp := matchItems(pa, pb, 0.5, false, nil)
	ea, eb := epItems(a), epItems(b)
	me := matchItems(ea, eb, 0.5, false, idMap(pa, pb, mp))
	sa, sb := stItems(a), stItems(b)
	ms := matchItems(sa, sb, 0.5, false, idMap(ea, eb, me))
	ta, tb := tkItems(a), tkItems(b)
	mt := matchItems(ta, tb, 0.4, false, idMap(sa, sb, ms))

	cs := []DriftComponent{
		f1("phases", "Фазы (F1)", 0.05, pa, pb, mp),
		f1("epics", "Эпики (F1)", 0.10, ea, eb, me),
		f1("stories", "Стори (F1)", 0.20, sa, sb, ms),
		f1("tasks", "Задачи (F1)", 0.25, ta, tb, mt),
	}

	// Часы, нормативы и роли сопоставленных задач.
	var smape float64
	pairs, normOK, roleOK := 0, 0, 0
	var normDiff, roleDiff, hourDiff []string
	for i, j := range mt {
		if j < 0 {
			continue
		}
		x, y := a.Tasks[i], b.Tasks[j]
		pairs++
		if s := x.EstimatedHours + y.EstimatedHours; s > 0 {
			d := math.Abs(x.EstimatedHours-y.EstimatedHours) / (s / 2)
			smape += d
			if d > 0.2 {
				hourDiff = append(hourDiff, truncate(x.Name, 50)+": "+formatScale(x.EstimatedHours)+" → "+formatScale(y.EstimatedHours)+" ч")
			}
		}
		if x.NormID == y.NormID && math.Abs(x.NormScale-y.NormScale) < 1e-9 {
			normOK++
		} else {
			normDiff = append(normDiff, truncate(x.Name, 50))
		}
		if canonID(x.RoleName) == canonID(y.RoleName) {
			roleOK++
		} else {
			roleDiff = append(roleDiff, truncate(x.Name, 50)+": "+x.RoleName+" → "+y.RoleName)
		}
	}
	pairComp := func(key, title string, w, sim float64, diff []string) DriftComponent {
		sort.Strings(diff)
		c := DriftComponent{Key: key, Title: title, Weight: w, Applicable: pairs > 0, Matched: pairs, OnlyB: capMisses(diff)}
		if pairs > 0 {
			c.Similarity = round3(sim)
		}
		return c
	}
	if pairs > 0 {
		cs = append(cs,
			pairComp("hours", "Часы сопоставленных задач (1 − sMAPE)", 0.15, math.Max(0, 1-smape/float64(pairs)), hourDiff),
			pairComp("norms", "Тот же норматив и коэффициент", 0.10, float64(normOK)/float64(pairs), normDiff),
			pairComp("roles", "Та же роль исполнителя", 0.05, float64(roleOK)/float64(pairs), roleDiff),
		)
	} else {
		cs = append(cs, pairComp("hours", "Часы сопоставленных задач (1 − sMAPE)", 0.15, 0, nil),
			pairComp("norms", "Тот же норматив и коэффициент", 0.10, 0, nil),
			pairComp("roles", "Та же роль исполнителя", 0.05, 0, nil))
	}

	// Распределение часов по эпикам (1 − total variation).
	epicMapAB := idMap(ea, eb, me)
	epicMapBA := map[string]string{}
	for k, v := range epicMapAB {
		epicMapBA[v] = k
	}
	shares := func(w qualityWBS, key func(string) string) (map[string]float64, float64) {
		storyEpic := map[string]string{}
		for _, s := range w.Stories {
			storyEpic[s.ID] = s.EpicID
		}
		out, total := map[string]float64{}, 0.0
		for _, t := range w.Tasks {
			out[key(storyEpic[t.StoryID])] += t.EstimatedHours
			total += t.EstimatedHours
		}
		return out, total
	}
	ha, totA := shares(a, func(id string) string { return id })
	hb, totB := shares(b, func(id string) string {
		if m, ok := epicMapBA[id]; ok {
			return m
		}
		return "b:" + id
	})
	tvc := DriftComponent{Key: "epic_hours", Title: "Распределение часов по эпикам (1 − TV)", Weight: 0.10,
		Applicable: totA > 0 && totB > 0}
	if tvc.Applicable {
		keys := map[string]bool{}
		for k := range ha {
			keys[k] = true
		}
		for k := range hb {
			keys[k] = true
		}
		tv := 0.0
		for _, k := range sortedKeys(keys) {
			tv += math.Abs(ha[k]/totA - hb[k]/totB)
		}
		tvc.Similarity = round3(1 - tv/2)
	}
	cs = append(cs, tvc)
	return sectionDrift(cs), totA, totB
}

// ComputeDrift — дрейф между двумя проектами (генерациями).
func ComputeDrift(a, b CheckInput) DriftReport {
	rep := DriftReport{Version: driftMetricVersion}
	if strings.TrimSpace(a.PRD) != "" && strings.TrimSpace(b.PRD) != "" {
		same := requirementsHash(a.PRD) == requirementsHash(b.PRD)
		rep.SameInputs = &same
	}
	rep.Arch = driftArch(newArchRun(a), newArchRun(b))
	var wbsSec DriftSection
	wbsSec, rep.HoursA, rep.HoursB = driftWBS(qualityWBSFrom(a), qualityWBSFrom(b))
	rep.WBS = wbsSec
	rep.HoursA, rep.HoursB = roundHours2(rep.HoursA), roundHours2(rep.HoursB)
	if mx := math.Max(rep.HoursA, rep.HoursB); mx > 0 {
		rep.HoursDeltaPct = math.Round(1000*math.Abs(rep.HoursA-rep.HoursB)/mx) / 10
	}

	// Итог — худшая из частей: неизменная WBS не должна вдвое занижать
	// дрейф архитектуры (и наоборот).
	worst, n := 0.0, 0
	for _, s := range []DriftSection{rep.Arch, rep.WBS} {
		if s.Applicable {
			worst = math.Max(worst, s.Drift)
			n++
		}
	}
	if n == 0 {
		rep.Verdict = "insufficient"
		return rep
	}
	rep.Drift = round3(worst)
	rep.Stability = math.Round(1000*(1-rep.Drift)) / 10
	switch {
	case rep.Drift <= driftExcellent:
		rep.Verdict = "excellent"
	case rep.Drift <= driftOK:
		rep.Verdict = "ok"
	case rep.Drift <= driftWarn:
		rep.Verdict = "warn"
	default:
		rep.Verdict = "alarm"
	}
	return rep
}

func roundHours2(h float64) float64 { return math.Round(h*100) / 100 }
