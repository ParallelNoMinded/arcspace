package api

// План обязательных работ (internal/wbsplan): что граф проекта требует от
// WBS, что уже покрыто задачами, сколько часов не хватает по нормативам, и
// калибровка сгенерированного WBS по эталону архитектора. Адаптер —
// единственное место, где api знает о wbsplan.
//
//   GET  /api/projects/{id}/wbs-plan            — план и калибровка
//   PUT  /api/projects/{id}/wbs-plan/reference  — эталонный WBS архитектора
//   POST /api/projects/{id}/wbs-plan/apply      — добавить недостающие работы в WBS

import (
	"arcspace/backend/internal/wbsapi"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"arcspace/backend/internal/archgraph"
	"arcspace/backend/internal/wbsplan"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Эпик и истории, куда попадают работы платформы, добавленные из плана.
const (
	platformEpicID   = "EP-PLATFORM"
	platformEpicName = "Платформа и эксплуатация"
)

type wbsPlanResponse struct {
	Plan        wbsplan.Plan         `json:"plan"`
	Calibration *wbsplan.Calibration `json:"calibration,omitempty"`
	Reference   int                  `json:"referenceTasks"`
}

func planNorms(ctx context.Context) []wbsplan.Norm {
	var out []wbsplan.Norm
	for _, n := range loadNormCatalogForGeneration(ctx, nil) {
		out = append(out, wbsplan.Norm{ID: n.ID, Title: n.Title, Category: n.Category, BaseHours: n.BaseHours})
	}
	return out
}

// generatedPlanTasks — задачи полной разработки проекта с фазами для калибровки.
func generatedPlanTasks(resp AnalysisResponse) []wbsplan.Task {
	phase := map[string]string{}
	for _, p := range resp.WBSPhases {
		phase[p.ID] = p.Name
	}
	epic := map[string]WBSEpic{}
	for _, e := range resp.WBSEpics {
		epic[e.ID] = e
	}
	story := map[string]WBSStory{}
	for _, s := range resp.WBSStories {
		story[s.ID] = s
	}
	var out []wbsplan.Task
	for _, t := range resp.WBSTasks {
		if t.Track == TrackAI {
			continue
		}
		s := story[t.StoryID]
		e := epic[s.EpicID]
		out = append(out, wbsplan.Task{Phase: phase[e.PhaseID], Epic: e.Name, Story: s.Name, Name: t.Name, Hours: t.EstimatedHours})
	}
	return out
}

// parseReferenceWBS — эталон: плоский список задач {phase, epic, story, name,
// hours} или выгрузка WBS проекта {phases, epics, stories, tasks}.
func parseReferenceWBS(body []byte) ([]wbsplan.Task, error) {
	var in struct {
		Phases  []WBSPhase `json:"phases"`
		Epics   []WBSEpic  `json:"epics"`
		Stories []WBSStory `json:"stories"`
		Tasks   []struct {
			wbsplan.Task
			StoryID        string  `json:"storyId"`
			EstimatedHours float64 `json:"estimatedHours"`
			Track          string  `json:"track"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, err
	}
	resp := AnalysisResponse{WBSPhases: in.Phases, WBSEpics: in.Epics, WBSStories: in.Stories}
	var out []wbsplan.Task
	for _, t := range in.Tasks {
		if t.Track == TrackAI || strings.TrimSpace(t.Name) == "" {
			continue
		}
		task := t.Task
		if task.Hours == 0 {
			task.Hours = t.EstimatedHours
		}
		if t.StoryID != "" && task.Phase == "" {
			resp.WBSTasks = []WBSTask{{StoryID: t.StoryID, Name: task.Name, EstimatedHours: task.Hours}}
			if g := generatedPlanTasks(resp); len(g) == 1 {
				task = g[0]
			}
		}
		out = append(out, task)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("в эталоне нет задач")
	}
	return out, nil
}

// loadWBSPlan — граф, план, калибровка и результат проекта.
func loadWBSPlan(ctx context.Context, pool *pgxpool.Pool, projectID string) (wbsPlanResponse, AnalysisResponse, error) {
	var resultJSON []byte
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE(result, '{}'::jsonb) FROM saved_projects WHERE id=$1`, projectID).Scan(&resultJSON); err != nil {
		return wbsPlanResponse{}, AnalysisResponse{}, err
	}
	g, err := loadProjectGraph(ctx, pool, projectID)
	if err != nil {
		return wbsPlanResponse{}, AnalysisResponse{}, err
	}
	var resp AnalysisResponse
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(resultJSON, &resp)
	var extra struct {
		Reference []wbsplan.Task `json:"wbsReference"`
	}
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(resultJSON, &extra)
	out := wbsPlanResponse{Plan: wbsplan.Build(g, planNorms(ctx)), Reference: len(extra.Reference)}
	if len(extra.Reference) > 0 {
		c := wbsplan.Calibrate(generatedPlanTasks(resp), extra.Reference)
		out.Calibration = &c
	}
	return out, resp, nil
}

func (h *ProjectHandler) handleWBSPlan(w http.ResponseWriter, r *http.Request, projectID string, parts []string) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	action := ""
	if len(parts) >= 3 {
		action = strings.Trim(parts[2], "/")
	}
	switch {
	case action == "" && r.Method == http.MethodGet:
		out, _, err := loadWBSPlan(ctx, h.Pool, projectID)
		if err != nil {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, out)
	case action == "reference" && r.Method == http.MethodPut:
		var body json.RawMessage
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&body); err != nil {
			JSONError(w, "invalid json", http.StatusBadRequest)
			return
		}
		ref, err := parseReferenceWBS(body)
		if err != nil {
			JSONError(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := saveProjectResultKeys(ctx, h.Pool, projectID, map[string]any{"wbsReference": ref}); err != nil {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		out, _, err := loadWBSPlan(ctx, h.Pool, projectID)
		if err != nil {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, out)
	case action == "apply" && r.Method == http.MethodPost:
		var body struct {
			Items []string `json:"items"`
		}
		// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body)
		added, err := applyWBSPlan(ctx, h.Pool, projectID, body.Items)
		if err != nil {
			JSONError(w, err.Error(), http.StatusBadRequest)
			return
		}
		snapshotProjectGraph(ctx, h.Pool, projectID, "", "wbs plan")
		out, _, err := loadWBSPlan(ctx, h.Pool, projectID)
		if err != nil {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"added": added, "plan": out.Plan, "calibration": out.Calibration})
	default:
		JSONError(w, "not found", http.StatusNotFound)
	}
}

// applyWBSPlan добавляет в WBS задачи на непокрытые работы плана: ids —
// выбранные работы; пусто — все непокрытые работы с решённой мерой. Работы,
// чья мера не задана ни PRD, ни решением, по умолчанию не добавляются: сначала
// решение в паспорте.
func applyWBSPlan(ctx context.Context, pool *pgxpool.Pool, projectID string, ids []string) (int, error) {
	out, resp, err := loadWBSPlan(ctx, pool, projectID)
	if err != nil {
		return 0, fmt.Errorf("project not found")
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var picked []wbsplan.Item
	for _, it := range out.Plan.Items {
		if it.Covered() {
			continue
		}
		if (len(want) == 0 && it.Decided) || want[it.ID] {
			picked = append(picked, it)
		}
	}
	if len(picked) == 0 {
		return 0, nil
	}
	resp.WBSPhases, resp.WBSEpics, resp.WBSStories, resp.WBSTasks = addPlanTasks(resp.WBSPhases, resp.WBSEpics, resp.WBSStories, resp.WBSTasks, picked)
	err = saveProjectResultKeys(ctx, pool, projectID, map[string]any{
		"wbsPhases": resp.WBSPhases, "wbsEpics": resp.WBSEpics, "wbsStories": resp.WBSStories, "wbsTasks": resp.WBSTasks,
	})
	return len(picked), err
}

// Префиксы id задач и историй, добавленных из «Плана работ»: перегенерация задач их не трогает.
const (
	planTaskPrefix  = wbsapi.PlanTaskPrefix
	planStoryPrefix = "ST-PLAT-"
)

// withoutPlanStories убирает истории «Плана работ» из генерации: их задачи уже есть, модель их задублировала бы.
func withoutPlanStories(stories []WBSStory) []WBSStory {
	out := make([]WBSStory, 0, len(stories))
	for _, s := range stories {
		if !strings.HasPrefix(s.ID, planStoryPrefix) {
			out = append(out, s)
		}
	}
	return out
}

// addPlanTasks — эпик платформы в первой фазе, история на область плана,
// задача на работу с нормативом и ссылкой на элемент архитектуры.
func addPlanTasks(phases []WBSPhase, epics []WBSEpic, stories []WBSStory, tasks []WBSTask, items []wbsplan.Item) ([]WBSPhase, []WBSEpic, []WBSStory, []WBSTask) {
	hasEpic := false
	for _, e := range epics {
		hasEpic = hasEpic || e.ID == platformEpicID
	}
	if !hasEpic {
		if len(phases) == 0 {
			phases = append(phases, WBSPhase{ID: "PH-1", Name: "Реализация"})
		}
		epics = append(epics, WBSEpic{ID: platformEpicID, PhaseID: phases[0].ID, Name: platformEpicName,
			Description: "Обязательные работы по графу архитектуры: контейнеры, хранилища, среды, безопасность, наблюдаемость, поставка",
			OrderIndex:  len(epics)})
	}
	storyOf := map[string]string{}
	for _, s := range stories {
		if s.EpicID == platformEpicID {
			storyOf[s.Name] = s.ID
		}
	}
	used := map[string]bool{}
	for _, t := range tasks {
		used[t.ID] = true
	}
	n := 0
	nextID := func() string {
		for {
			n++
			id := fmt.Sprintf("%s%d", planTaskPrefix, n)
			if !used[id] {
				used[id] = true
				return id
			}
		}
	}
	for _, it := range items {
		name := platformEpicName + ": " + strings.ToLower(it.Area)
		sid, ok := storyOf[name]
		if !ok {
			sid = fmt.Sprintf("%s%d", planStoryPrefix, len(storyOf)+1)
			storyOf[name] = sid
			stories = append(stories, WBSStory{ID: sid, EpicID: platformEpicID, Name: name, OrderIndex: len(stories)})
		}
		t := WBSTask{ID: nextID(), StoryID: sid, Name: it.Work, EstimatedHours: it.Hours, NormID: it.NormID, NormTitle: it.NormTitle,
			EstimateRationale: "Обязательная работа по графу архитектуры (основание: " + it.Basis + ")", OrderIndex: len(tasks)}
		if it.NormID != "" {
			t.NormScale = 1
		} else {
			t.NormRisk = "pending"
		}
		if k, local, ok := strings.Cut(it.Target, ":"); ok {
			switch archgraph.Kind(k) {
			case archgraph.KindContainer, archgraph.KindStore, archgraph.KindExternal:
				t.ArchRefs = []string{local}
			}
		}
		tasks = append(tasks, t)
	}
	return phases, epics, stories, tasks
}
