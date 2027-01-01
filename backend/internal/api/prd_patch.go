package api

// Патч от прошлой версии PRD (ADR-043): новый анализ по новой версии PRD
// (новая ревизия в Сирине или явный базовый проект) не строит архитектуру и WBS
// заново, а меняет базовые там, где этого требует разница требований.
// Неизменённое переносится как есть: та же модель архитектуры, те же истории
// и их задачи. Разница требований детерминирована (строки PRD).

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"arcspace/backend/internal/ai"

	"github.com/jackc/pgx/v5/pgxpool"
)

// prdBaseline — базовый проект для патча.
type prdBaseline struct {
	ProjectID string
	PRD       string
	Model     *ArchModel
	Phases    []WBSPhase
	Epics     []WBSEpic
	Stories   []WBSStory
	Tasks     []WBSTask
	Sequence  *C4Diagram
	API       *C4Diagram
}

// PrdPatch — что патч сделал (result.prdPatch, видно в анализе).
type PrdPatch struct {
	BaseProjectID string   `json:"baseProjectId"`
	Added         []string `json:"added,omitempty"`
	Removed       []string `json:"removed,omitempty"`
	AddedCount    int      `json:"addedCount"`
	RemovedCount  int      `json:"removedCount"`
	Unchanged     bool     `json:"unchanged"`
	KeptStories   int      `json:"keptStories"`
	KeptTasks     int      `json:"keptTasks"`
}

// listMarkerRe — маркер заголовка, списка или нумерации в начале строки
// (цифры самого требования — «50 пользователей», «2FA» — не трогаются).
var listMarkerRe = regexp.MustCompile(`^(?:#+|[*\-•–>]|\d+(?:\.\d+)*[.)])\s+`)

// prdLines — значимые строки PRD (нормализованные), в порядке текста.
func prdLines(prd string) []string {
	var out []string
	for _, line := range strings.Split(prd, "\n") {
		l := strings.TrimSpace(line)
		for {
			s := listMarkerRe.ReplaceAllString(l, "")
			if s == l {
				break
			}
			l = s
		}
		if l = strings.Join(strings.Fields(l), " "); len([]rune(l)) >= 2 {
			out = append(out, l)
		}
	}
	return out
}

type reqDiff struct{ Added, Removed []string }

func (d reqDiff) empty() bool { return len(d.Added)+len(d.Removed) == 0 }

// diffRequirements — строки, добавленные и удалённые новой версией PRD
// (мультимножества: повтор строки учитывается).
func diffRequirements(oldPRD, newPRD string) reqDiff {
	count := map[string]int{}
	for _, l := range prdLines(oldPRD) {
		count[lowerNoYo(l)]++
	}
	var d reqDiff
	for _, l := range prdLines(newPRD) {
		k := lowerNoYo(l)
		if count[k] > 0 {
			count[k]--
			continue
		}
		d.Added = append(d.Added, l)
	}
	left := map[string]int{}
	for k, n := range count {
		left[k] = n
	}
	for _, l := range prdLines(oldPRD) {
		if k := lowerNoYo(l); left[k] > 0 {
			left[k]--
			d.Removed = append(d.Removed, l)
		}
	}
	return d
}

const diffTextLimit = 200

// text — разница требований для промпта.
func (d reqDiff) text() string {
	var b strings.Builder
	section := func(title string, xs []string) {
		if len(xs) == 0 {
			return
		}
		b.WriteString(title + ":\n")
		for i, x := range xs {
			if i == diffTextLimit {
				fmt.Fprintf(&b, "- … ещё %d\n", len(xs)-diffTextLimit)
				break
			}
			b.WriteString("- " + truncate(x, 400) + "\n")
		}
	}
	section("Добавлено в новой версии PRD", d.Added)
	section("Удалено из PRD", d.Removed)
	return strings.TrimSpace(b.String())
}

// findPrdBaseline — базовый проект: явный, иначе для PRD из Сирина — последний
// проект по тому же документу. nil — патча нет (обычный анализ).
func findPrdBaseline(ctx context.Context, pool *pgxpool.Pool, req EnqueueAnalysisReq) *prdBaseline {
	if pool == nil {
		return nil
	}
	id := strings.TrimSpace(req.BaseProjectID)
	if id == "" && req.PrdSource != nil && req.PrdSource.System == "sirin" && req.PrdSource.DocumentID != "" {
		// осознанно игнорируем: проекта с таким документом может не быть —
		// тогда id останется пустым и ниже вернётся nil.
		// осознанно игнорируем: ошибка не влияет на результат операции.
		_ = pool.QueryRow(ctx,
			`SELECT id FROM saved_projects
			 WHERE result->'prdSource'->>'system' = 'sirin' AND result->'prdSource'->>'documentId' = $1
			   AND (result ? 'archModel' OR jsonb_array_length(COALESCE(result->'wbsStories', '[]'::jsonb)) > 0)
			 ORDER BY updated_at DESC LIMIT 1`, req.PrdSource.DocumentID).Scan(&id)
	}
	if !isUUID(id) {
		return nil
	}
	var resultJSON []byte
	var prd string
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE(result, '{}'::jsonb), COALESCE(requirements, '') FROM saved_projects WHERE id=$1`, id).
		Scan(&resultJSON, &prd); err != nil {
		slog.Warn("prd patch: base project not loaded", "project", id, "error", err)
		return nil
	}
	var res AnalysisResponse
	if err := json.Unmarshal(resultJSON, &res); err != nil {
		return nil
	}
	b := &prdBaseline{ProjectID: id, PRD: prd, Model: res.ArchModel, Phases: res.WBSPhases, Epics: res.WBSEpics,
		Stories: res.WBSStories, Tasks: res.WBSTasks, Sequence: res.Sequence, API: res.API}
	if b.Model != nil && b.Model.Valid() != nil {
		b.Model = nil
	}
	if b.Model == nil && len(b.Stories) == 0 {
		return nil // опереться не на что
	}
	return b
}

// patchArchModel — модель архитектуры новой версии PRD от базовой.
func patchArchModel(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, base *ArchModel, d reqDiff, requirements string) (*ArchModel, error) {
	if d.empty() {
		m := base.Clone()
		m.Rev = 0
		return m, nil
	}
	fb := "Требования изменились (новая версия PRD против прошлой). Внеси в модель ТОЛЬКО изменения, которых требует эта разница.\n" + d.text()
	m, err := updateArchModel(ctx, queue, router, base, fb, requirements)
	if err != nil {
		return nil, err
	}
	m.Rev = 0
	return m, nil
}

func toDolyaScope(phases []WBSPhase, epics []WBSEpic, stories []WBSStory) dolyaScope {
	s := dolyaScope{Mode: "extracted"}
	for _, p := range phases {
		dp := dolyaPhase{Name: flexText(p.Name), Description: flexText(p.Description)}
		for _, e := range epics {
			if e.PhaseID != p.ID {
				continue
			}
			de := dolyaEpic{Name: flexText(e.Name), Description: flexText(e.Description),
				BusinessValue: flexText(e.BusinessValue), Assumptions: flexText(e.Assumptions)}
			for _, st := range stories {
				if st.EpicID == e.ID {
					de.Stories = append(de.Stories, dolyaStory{Name: flexText(st.Name), Description: flexText(st.Description),
						AcceptanceCriteria: flexText(st.AcceptanceCriteria), Constraints: flexText(st.Constraints)})
				}
			}
			dp.Epics = append(dp.Epics, de)
		}
		s.Phases = append(s.Phases, dp)
	}
	return s
}

func buildWBSPatchPrompt(base dolyaScope, d reqDiff, prd string) string {
	cur, _ := json.MarshalIndent(base, "", "  ")
	return "Ниже — структура проекта (фазы → эпики → истории) по ПРОШЛОЙ версии PRD — единственный источник правды — " +
		"и разница между прошлой и новой версией PRD.\n\n## Текущая структура\n" + string(cur) +
		"\n\n## Разница требований\n" + d.text() +
		"\n\n## Новая версия PRD (фон)\n" + dolyaPrdUserPrompt(prd) +
		"\n\nВерни ПОЛНУЮ структуру в том же JSON-формате (mode, projectTitle, projectSummary, phases → epics → stories).\n" +
		"- Фазы, эпики и истории, которых разница не касается, — ДОСЛОВНО: те же названия, описания, критерии и порядок.\n" +
		"- Новые требования — новые истории (и эпики, если нужно) в подходящем месте; затронутые изменёнными — поправь;\n" +
		"  истории, чьи требования удалены, — убери.\n" +
		"- Ничего не переименовывай и не переформулируй без причины из разницы.\n" +
		"Return ONLY valid JSON."
}

// patchWBS — структура WBS новой версии PRD от базовой (пустая разница — копия).
func patchWBS(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, b *prdBaseline, d reqDiff, prd, provider string) ([]WBSPhase, []WBSEpic, []WBSStory, error) {
	if d.empty() {
		return b.Phases, b.Epics, b.Stories, nil
	}
	req := ai.CompletionRequest{
		Messages: []ai.Message{
			{Role: "system", Content: dolyaPrdSystemPrompt},
			{Role: "user", Content: buildWBSPatchPrompt(toDolyaScope(b.Phases, b.Epics, b.Stories), d, prd)},
		},
		Temperature: GenerationTemperature, Deterministic: true,
		MaxTokens: MaxResponseTokens, Purpose: "wbs.prd",
		ResponseFormat: &ai.ResponseFormat{Type: ai.ResponseFormatJSONObject},
	}
	var scope dolyaScope
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		actx := ctx
		if attempt > 0 {
			actx = WithFreshGeneration(ctx)
		}
		resp, cerr := completeGeneration(actx, queue, router, provider, req)
		if cerr != nil {
			return nil, nil, nil, cerr
		}
		if scope, err = parseDolyaScope(resp.Content); err == nil {
			break
		}
	}
	if err != nil {
		return nil, nil, nil, err
	}
	phases, epics, stories := flattenDolyaScope(scope)
	return phases, epics, stories, nil
}

func storyKey(s WBSStory) string {
	return nameKey(s.Name) + "\x00" + nameKey(s.Description) + "\x00" + nameKey(s.AcceptanceCriteria)
}

// carryTasks — задачи базовых историй, которые перешли в новую структуру без
// изменений (то же название, описание и критерии), с новыми storyId; id задач
// перенумерованы подряд внутри трека (дальше догенерация берёт len+1).
func carryTasks(base []WBSStory, baseTasks []WBSTask, stories []WBSStory) ([]WBSTask, int) {
	// Одинаковые истории сопоставляются по порядку, один к одному.
	byKey := map[string][]string{}
	for _, s := range stories {
		byKey[storyKey(s)] = append(byKey[storyKey(s)], s.ID)
	}
	mapID := map[string]string{}
	for _, s := range base {
		if q := byKey[storyKey(s)]; len(q) > 0 {
			mapID[s.ID] = q[0]
			byKey[storyKey(s)] = q[1:]
		}
	}
	kept := map[string]bool{}
	next := map[string]int{}
	var out []WBSTask
	for _, t := range baseTasks {
		sid, ok := mapID[t.StoryID]
		if !ok {
			continue
		}
		tr := taskTrack(t)
		next[tr]++
		t.ID = fmt.Sprintf("%s-%04d", taskIDPrefix(tr), next[tr])
		t.StoryID = sid
		out = append(out, t)
		kept[sid] = true
	}
	return out, len(kept)
}

// completeCarriedTasks — задачи для новых и изменённых историй (треки, что
// были у базового проекта) с оценкой по нормированию. Перенесённые задачи —
// как есть: часы не переоцениваются (ручные правки и смена каталога не в счёт).
func completeCarriedTasks(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, stories []WBSStory, tasks []WBSTask, normIdx normIndex) []WBSTask {
	byTrack := map[string][]WBSTask{}
	carried := map[string]bool{}
	for _, t := range tasks {
		byTrack[taskTrack(t)] = append(byTrack[taskTrack(t)], t)
		carried[t.ID] = true
	}
	var out []WBSTask
	for _, tr := range []string{TrackFull, TrackAI} {
		tt, ok := byTrack[tr]
		if !ok {
			continue
		}
		minTasks := 2
		if tr == TrackAI {
			minTasks = 1
		}
		tt = ensureTasksPerStoryTrack(ctx, queue, router, stories, tt, minTasks, normIdx, tr)
		var fresh []WBSTask
		for _, t := range tt {
			if carried[t.ID] {
				out = append(out, t)
			} else {
				fresh = append(fresh, t)
			}
		}
		out = append(out, applyTrackEstimates(tr, fresh, normIdx)...)
	}
	return out
}
