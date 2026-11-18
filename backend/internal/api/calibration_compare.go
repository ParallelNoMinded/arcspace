package api

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Калибровка Hermes (ADR-031): экспертная оценка из «Доли» (CSV-выгрузка
// проекта) сопоставляется с WBS проекта ArcSpace детерминированно, без ИИ —
// истории по названиям, задачи внутри истории по сходству слов. Результат —
// пары задач, работы, которые добавили или убрали эксперты, и метрики.

// ExpertTask — задача утверждённой оценки «Доли».
type ExpertTask struct {
	WBSCode        string  `json:"wbsCode,omitempty"`
	Phase          string  `json:"phase"`
	Epic           string  `json:"epic"`
	Story          string  `json:"story"`
	Task           string  `json:"task"`
	Role           string  `json:"role,omitempty"`
	Hours          float64 `json:"hours"`
	RiskMultiplier float64 `json:"riskMultiplier,omitempty"`
}

// parseDolyaCSV разбирает выгрузку «Доли» (src/lib/export/csv.ts): колонки по
// заголовку, разделитель , или ;, BOM, часы с запятой. Строки не уровня задачи
// (level ≠ 4) пропускаются.
func parseDolyaCSV(r io.Reader) ([]ExpertTask, string, error) {
	data, err := io.ReadAll(io.LimitReader(r, 10<<20))
	if err != nil {
		return nil, "", err
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	firstLine, _, _ := bufio.NewReader(bytes.NewReader(data)).ReadLine()
	cr := csv.NewReader(bytes.NewReader(data))
	if strings.Count(string(firstLine), ";") > strings.Count(string(firstLine), ",") {
		cr.Comma = ';'
	}
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, "", fmt.Errorf("CSV не читается: %w", err)
	}
	if len(rows) < 2 {
		return nil, "", fmt.Errorf("в CSV нет задач")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, need := range []string{"story_name", "task_name", "hours"} {
		if _, ok := col[need]; !ok {
			return nil, "", fmt.Errorf("нет колонки %q — нужна выгрузка проекта из «Доли» в CSV", need)
		}
	}
	get := func(row []string, name string) string {
		if i, ok := col[name]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	num := func(s string) float64 {
		f, err := strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), ",", "."), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0
		}
		return f
	}
	var tasks []ExpertTask
	project := ""
	for _, row := range rows[1:] {
		if lv := get(row, "level"); lv != "" && lv != "4" {
			continue
		}
		name := get(row, "task_name")
		if name == "" {
			continue
		}
		if project == "" {
			project = get(row, "project_name")
		}
		tasks = append(tasks, ExpertTask{
			WBSCode: get(row, "wbs_code"), Phase: get(row, "phase_name"), Epic: get(row, "epic_name"),
			Story: get(row, "story_name"), Task: name, Role: get(row, "role"),
			Hours: num(get(row, "hours")), RiskMultiplier: num(get(row, "risk_multiplier")),
		})
	}
	if len(tasks) == 0 {
		return nil, "", fmt.Errorf("в CSV нет задач")
	}
	return tasks, project, nil
}

// ─── Сопоставление ──────────────────────────────────────────────────────────

// calibStems — основы слов для сравнения названий (4 буквы, без стоп-слов).
func calibStems(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(lowerNoYo(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len([]rune(w)) < 2 || calibStop[w] {
			continue
		}
		if r := []rune(w); len(r) > 4 {
			w = string(r[:4])
		}
		out[w] = true
	}
	return out
}

var calibStop = map[string]bool{"для": true, "или": true, "и": true, "в": true, "на": true, "по": true, "с": true, "к": true, "из": true, "от": true, "до": true, "the": true, "and": true, "for": true}

// similarity — коэффициент Жаккара основ слов.
func similarity(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for w := range a {
		if b[w] {
			inter++
		}
	}
	return float64(inter) / float64(len(a)+len(b)-inter)
}

const (
	storyMatchThreshold = 0.5
	taskMatchThreshold  = 0.25
)

// CalibTaskRef — задача одной из сторон сравнения.
type CalibTaskRef struct {
	Epic  string  `json:"epic"`
	Story string  `json:"story"`
	Task  string  `json:"task"`
	Role  string  `json:"role,omitempty"`
	Hours float64 `json:"hours"`
	Norm  string  `json:"norm,omitempty"`
}

// CalibPair — сопоставленные задачи ArcSpace и экспертов.
type CalibPair struct {
	Epic        string  `json:"epic"`
	Story       string  `json:"story"`
	ArcTask     string  `json:"arcTask"`
	ArcHours    float64 `json:"arcHours"`
	ArcRole     string  `json:"arcRole,omitempty"`
	ArcNorm     string  `json:"arcNorm,omitempty"`
	ExpertTask  string  `json:"expertTask"`
	ExpertHours float64 `json:"expertHours"`
	ExpertRole  string  `json:"expertRole,omitempty"`
	Similarity  float64 `json:"similarity"`
}

// CalibGroupStat — часы по эпику или роли с обеих сторон.
type CalibGroupStat struct {
	Name        string  `json:"name"`
	ArcHours    float64 `json:"arcHours"`
	ExpertHours float64 `json:"expertHours"`
	ArcTasks    int     `json:"arcTasks"`
	ExpertTasks int     `json:"expertTasks"`
}

// CalibMetrics — сводные метрики сравнения.
type CalibMetrics struct {
	ArcHours            float64 `json:"arcHours"`
	ExpertHours         float64 `json:"expertHours"`
	DeltaPercent        float64 `json:"deltaPercent" jsonschema:"(ArcSpace − эксперты) / эксперты × 100"`
	ArcTasks            int     `json:"arcTasks"`
	ExpertTasks         int     `json:"expertTasks"`
	ArcStories          int     `json:"arcStories"`
	ExpertStories       int     `json:"expertStories"`
	MatchedStories      int     `json:"matchedStories"`
	MatchedTasks        int     `json:"matchedTasks"`
	Recall              float64 `json:"recall" jsonschema:"доля задач экспертов, найденных у ArcSpace"`
	Precision           float64 `json:"precision" jsonschema:"доля задач ArcSpace, оставленных экспертами"`
	PairMAPE            float64 `json:"pairMape" jsonschema:"средняя ошибка часов по сопоставленным задачам, %"`
	PairMedianRatio     float64 `json:"pairMedianRatio" jsonschema:"медиана часов ArcSpace / экспертов по парам"`
	ArcMedianHours      float64 `json:"arcMedianHours"`
	ExpertMedianHours   float64 `json:"expertMedianHours"`
	ArcTasksPerStory    float64 `json:"arcTasksPerStory"`
	ExpertTasksPerStory float64 `json:"expertTasksPerStory"`
}

// CalibComparison — результат сравнения.
type CalibComparison struct {
	MLDelivery *MLCalibrationSnapshot `json:"mlDelivery,omitempty"`
	Track      string                 `json:"track"`
	Metrics    CalibMetrics           `json:"metrics"`
	ByEpic     []CalibGroupStat       `json:"byEpic"`
	ByRole     []CalibGroupStat       `json:"byRole"`
	Pairs      []CalibPair            `json:"pairs"`
	Added      []CalibTaskRef         `json:"added" jsonschema:"работы, которые есть у экспертов и нет у ArcSpace"`
	Removed    []CalibTaskRef         `json:"removed" jsonschema:"работы ArcSpace, которых нет у экспертов"`
}

type arcStoryRef struct {
	epic, story string
	stems       map[string]bool
	tasks       []WBSTask
}

type expertStoryRef struct {
	epic, story string
	stems       map[string]bool
	tasks       []ExpertTask
}

// compareWithExpert сопоставляет задачи набора track проекта с экспертными.
func compareWithExpert(resp *AnalysisResponse, track string, expert []ExpertTask) CalibComparison {
	cmp := CalibComparison{Track: track}
	epicName := map[string]string{}
	for _, e := range resp.WBSEpics {
		epicName[e.ID] = e.Name
	}
	var arcStories []*arcStoryRef
	byStory := map[string]*arcStoryRef{}
	for _, s := range resp.WBSStories {
		ref := &arcStoryRef{epic: epicName[s.EpicID], story: s.Name, stems: calibStems(s.Name)}
		arcStories = append(arcStories, ref)
		byStory[s.ID] = ref
	}
	var arcTasks []WBSTask
	for _, t := range resp.WBSTasks {
		if taskTrack(t) != track {
			continue
		}
		if ref := byStory[t.StoryID]; ref != nil {
			ref.tasks = append(ref.tasks, t)
			arcTasks = append(arcTasks, t)
		}
	}
	var expStories []*expertStoryRef
	expIdx := map[string]*expertStoryRef{}
	for _, t := range expert {
		key := t.Epic + "\x00" + t.Story
		ref := expIdx[key]
		if ref == nil {
			ref = &expertStoryRef{epic: t.Epic, story: t.Story, stems: calibStems(t.Story)}
			expIdx[key] = ref
			expStories = append(expStories, ref)
		}
		ref.tasks = append(ref.tasks, t)
	}

	// Истории: точное совпадение названия, затем лучшее сходство (жадно).
	matchedArc := map[*arcStoryRef]*expertStoryRef{}
	usedExp := map[*expertStoryRef]bool{}
	type cand struct {
		a   *arcStoryRef
		e   *expertStoryRef
		sim float64
	}
	var cands []cand
	for _, a := range arcStories {
		for _, e := range expStories {
			sim := similarity(a.stems, e.stems)
			if lowerNoYo(a.story) == lowerNoYo(e.story) {
				sim = 2
			}
			if sim >= storyMatchThreshold {
				cands = append(cands, cand{a, e, sim})
			}
		}
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].sim > cands[j].sim })
	for _, c := range cands {
		if matchedArc[c.a] != nil || usedExp[c.e] {
			continue
		}
		matchedArc[c.a] = c.e
		usedExp[c.e] = true
	}

	ref := func(epic, story string, t WBSTask) CalibTaskRef {
		return CalibTaskRef{Epic: epic, Story: story, Task: t.Name, Role: t.RoleName, Hours: t.EstimatedHours, Norm: t.NormID}
	}
	eref := func(t ExpertTask) CalibTaskRef {
		return CalibTaskRef{Epic: t.Epic, Story: t.Story, Task: t.Task, Role: normalizeTaskRole(t.Role), Hours: t.Hours}
	}

	// Задачи внутри сопоставленных историй.
	for _, a := range arcStories {
		e := matchedArc[a]
		if e == nil {
			for _, t := range a.tasks {
				cmp.Removed = append(cmp.Removed, ref(a.epic, a.story, t))
			}
			continue
		}
		type tc struct {
			i, j int
			sim  float64
		}
		var tcs []tc
		for i, t := range a.tasks {
			ts := calibStems(t.Name)
			for j, x := range e.tasks {
				if sim := similarity(ts, calibStems(x.Task)); sim >= taskMatchThreshold {
					tcs = append(tcs, tc{i, j, sim})
				}
			}
		}
		sort.SliceStable(tcs, func(i, j int) bool { return tcs[i].sim > tcs[j].sim })
		usedA, usedE := map[int]bool{}, map[int]bool{}
		for _, c := range tcs {
			if usedA[c.i] || usedE[c.j] {
				continue
			}
			usedA[c.i], usedE[c.j] = true, true
			t, x := a.tasks[c.i], e.tasks[c.j]
			cmp.Pairs = append(cmp.Pairs, CalibPair{Epic: e.epic, Story: e.story, ArcTask: t.Name, ArcHours: t.EstimatedHours,
				ArcRole: t.RoleName, ArcNorm: t.NormID, ExpertTask: x.Task, ExpertHours: x.Hours, ExpertRole: normalizeTaskRole(x.Role),
				Similarity: math.Round(c.sim*100) / 100})
		}
		for i, t := range a.tasks {
			if !usedA[i] {
				cmp.Removed = append(cmp.Removed, ref(a.epic, a.story, t))
			}
		}
		for j, x := range e.tasks {
			if !usedE[j] {
				cmp.Added = append(cmp.Added, eref(x))
			}
		}
	}
	for _, e := range expStories {
		if !usedExp[e] {
			for _, x := range e.tasks {
				cmp.Added = append(cmp.Added, eref(x))
			}
		}
	}

	// Метрики.
	m := &cmp.Metrics
	var arcH, expH []float64
	for _, t := range arcTasks {
		m.ArcHours += t.EstimatedHours
		arcH = append(arcH, t.EstimatedHours)
	}
	for _, t := range expert {
		m.ExpertHours += t.Hours
		expH = append(expH, t.Hours)
	}
	m.ArcHours, m.ExpertHours = roundHours(m.ArcHours), roundHours(m.ExpertHours)
	if m.ExpertHours > 0 {
		m.DeltaPercent = math.Round((m.ArcHours-m.ExpertHours)/m.ExpertHours*1000) / 10
	}
	m.ArcTasks, m.ExpertTasks = len(arcTasks), len(expert)
	m.ArcStories, m.ExpertStories = len(arcStories), len(expStories)
	m.MatchedStories, m.MatchedTasks = len(matchedArc), len(cmp.Pairs)
	if m.ExpertTasks > 0 {
		m.Recall = math.Round(float64(m.MatchedTasks)/float64(m.ExpertTasks)*100) / 100
	}
	if m.ArcTasks > 0 {
		m.Precision = math.Round(float64(m.MatchedTasks)/float64(m.ArcTasks)*100) / 100
	}
	var ape, ratios []float64
	for _, p := range cmp.Pairs {
		if p.ExpertHours > 0 {
			ape = append(ape, math.Abs(p.ArcHours-p.ExpertHours)/p.ExpertHours*100)
			ratios = append(ratios, p.ArcHours/p.ExpertHours)
		}
	}
	m.PairMAPE = math.Round(mean(ape)*10) / 10
	m.PairMedianRatio = math.Round(median(ratios)*100) / 100
	m.ArcMedianHours, m.ExpertMedianHours = median(arcH), median(expH)
	if m.ArcStories > 0 {
		m.ArcTasksPerStory = math.Round(float64(m.ArcTasks)/float64(m.ArcStories)*10) / 10
	}
	if m.ExpertStories > 0 {
		m.ExpertTasksPerStory = math.Round(float64(m.ExpertTasks)/float64(m.ExpertStories)*10) / 10
	}

	// По ролям и эпикам (эпики — по названиям экспертов; несопоставленные — свои).
	roles := map[string]*CalibGroupStat{}
	role := func(name string) *CalibGroupStat {
		n := normalizeTaskRole(name)
		if n == "" {
			n = "без роли"
		}
		if roles[n] == nil {
			roles[n] = &CalibGroupStat{Name: n}
		}
		return roles[n]
	}
	epics := map[string]*CalibGroupStat{}
	epic := func(name string) *CalibGroupStat {
		if epics[name] == nil {
			epics[name] = &CalibGroupStat{Name: name}
		}
		return epics[name]
	}
	arcEpicFor := map[string]string{}
	for a, e := range matchedArc {
		arcEpicFor[a.epic] = e.epic
	}
	for _, a := range arcStories {
		name := a.epic
		if mapped, ok := arcEpicFor[a.epic]; ok {
			name = mapped
		}
		for _, t := range a.tasks {
			r := role(t.RoleName)
			r.ArcHours += t.EstimatedHours
			r.ArcTasks++
			g := epic(name)
			g.ArcHours += t.EstimatedHours
			g.ArcTasks++
		}
	}
	for _, t := range expert {
		r := role(t.Role)
		r.ExpertHours += t.Hours
		r.ExpertTasks++
		g := epic(t.Epic)
		g.ExpertHours += t.Hours
		g.ExpertTasks++
	}
	cmp.ByRole = sortedGroups(roles)
	cmp.ByEpic = sortedGroups(epics)
	return cmp
}

func sortedGroups(m map[string]*CalibGroupStat) []CalibGroupStat {
	out := make([]CalibGroupStat, 0, len(m))
	for _, g := range m {
		g.ArcHours, g.ExpertHours = roundHours(g.ArcHours), roundHours(g.ExpertHours)
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ExpertHours != out[j].ExpertHours {
			return out[i].ExpertHours > out[j].ExpertHours
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	c := append([]float64(nil), xs...)
	sort.Float64s(c)
	n := len(c)
	if n%2 == 1 {
		return c[n/2]
	}
	return (c[n/2-1] + c[n/2]) / 2
}
