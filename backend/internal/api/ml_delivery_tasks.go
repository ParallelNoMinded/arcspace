package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"arcspace/backend/internal/jobs"
	"arcspace/backend/internal/mldelivery"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DS-задачи WBS из документов ML Delivery: шаг «подготовить
// предложение» (задача очереди, модель) и шаг «применить выбранное» (без модели, по решению DS).

const (
	dsEpicID   = "EP-DS"
	dsEpicName = "ML Delivery (DS)"
)

func loadMLProposal(ctx context.Context, pool *pgxpool.Pool, projectID string) (*mldelivery.Proposal, error) {
	var raw string
	err := pool.QueryRow(ctx, `SELECT content FROM ml_delivery_sources WHERE project_id=$1 AND kind='tasks' AND ref='proposal'`, projectID).Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	var p mldelivery.Proposal
	return &p, json.Unmarshal([]byte(raw), &p)
}

func saveMLProposal(ctx context.Context, pool mlDB, projectID, user string, p mldelivery.Proposal) error {
	b, _ := json.Marshal(p)
	_, err := pool.Exec(ctx, `INSERT INTO ml_delivery_sources (project_id, kind, ref, title, content, messages, fetched_by, fetched_at)
		VALUES ($1,'tasks','proposal','DS-задачи',$2,$3,$4,NOW())
		ON CONFLICT (project_id, kind, ref) DO UPDATE SET content=EXCLUDED.content, messages=EXCLUDED.messages, fetched_by=EXCLUDED.fetched_by, fetched_at=NOW()`,
		projectID, string(b), len(p.Changes), user)
	return err
}

func loadWBSResult(ctx context.Context, pool mlDB, projectID string) (AnalysisResponse, error) {
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT result FROM saved_projects WHERE id=$1`, projectID).Scan(&raw); err != nil {
		return AnalysisResponse{}, err
	}
	var r AnalysisResponse
	if len(raw) > 0 {
		// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
		_ = json.Unmarshal(raw, &r)
	}
	return r, nil
}

// existingDSTasks — DS-задачи полного трека (AI-двойники не в счёте: они следуют за полной задачей).
func existingDSTasks(tasks []WBSTask) []mldelivery.ExistingTask {
	var out []mldelivery.ExistingTask
	for _, t := range tasks {
		if t.MLRef == "" || isAITask(t) {
			continue
		}
		out = append(out, mldelivery.ExistingTask{ID: t.ID, StoryID: t.StoryID, Name: t.Name, Description: t.Description,
			AcceptanceCriteria: t.AcceptanceCriteria,
			Hours:              t.EstimatedHours, Role: t.RoleName, MLRef: t.MLRef, MLHash: t.MLHash})
	}
	return out
}

func storyRefs(epics []WBSEpic, stories []WBSStory) []mldelivery.StoryRef {
	name := map[string]string{}
	for _, e := range epics {
		name[e.ID] = e.Name
	}
	out := make([]mldelivery.StoryRef, 0, len(stories))
	for _, s := range stories {
		out = append(out, mldelivery.StoryRef{ID: s.ID, Epic: name[s.EpicID], Name: s.Name})
	}
	return out
}

// dsBasis — на каких документах основаны задачи: утверждённых (и не устаревших) или черновиках.
func dsBasis(st mldelivery.State) string {
	if st.DocsStatus == mldelivery.StatusApproved && !st.Stale {
		return mldelivery.BasisApproved
	}
	return mldelivery.BasisDraft
}

func (s *JobProcessorSet) mlTasksStep(ctx context.Context, job *jobs.Job, req mlDeliveryJobReq, st mldelivery.State, emit func(string, interface{})) ([]byte, string, error) {
	docs, err := loadMLDocs(ctx, s.Pool, req.ProjectID)
	if err != nil {
		return nil, "", err
	}
	if len(docs) == 0 {
		return nil, "", errors.New("сначала создайте документы")
	}
	res, err := loadWBSResult(ctx, s.Pool, req.ProjectID)
	if err != nil {
		return nil, "", fmt.Errorf("project: %w", err)
	}
	if len(res.WBSStories) == 0 {
		return nil, "", errors.New("в WBS нет историй: сначала сгенерируйте WBS")
	}
	emit("progress", map[string]any{"status": "tasks"})
	p, err := mldelivery.ProposeTasks(ctx, s.mlLLM(ctx, job.Author, req.Provider, req.Model, nil), docs,
		storyRefs(res.WBSEpics, res.WBSStories), existingDSTasks(res.WBSTasks), otherTasks(res.WBSTasks), st.Notes)
	if err != nil {
		return nil, "", err
	}
	p.DocsVersion, p.Basis = st.DocsVersion, dsBasis(st)
	if err := saveMLProposal(ctx, s.Pool, req.ProjectID, job.Author, p); err != nil {
		return nil, "", err
	}
	now := time.Now().UTC()
	if st.DSTasks == nil {
		st.DSTasks = &mldelivery.DSTasksState{}
	}
	st.DSTasks.ProposalAt, st.DSTasks.ProposalVersion = &now, st.DocsVersion

	// Новые задачи и обновления не правленных вручную задач попадают в WBS сразу; удаление и перезапись
	// ручных правок остаются предложением до решения DS. Применённое помечено mlRef и базой (черновик/утверждено).
	auto := map[string]bool{}
	added, changed, removedDups := 0, 0, 0
	for _, c := range p.Changes {
		switch {
		case c.Kind == "add":
			auto[c.Key] = true
			added++
		case c.Kind == "change" && !c.Manual:
			auto[c.Key] = true
			changed++
		case c.Kind == "remove" && c.Duplicate && !c.Manual: // дубль: система убирает сама, список остаётся в Removed
			auto[c.Key] = true
			removedDups++
		}
	}
	pending := len(p.Changes) - len(auto)
	var applyErr error
	if len(auto) > 0 {
		_, applyErr = applyDSProposal(ctx, s.Pool, req.ProjectID, job.Author, &st, &p, auto)
	}
	if len(auto) == 0 {
		if err := s.saveMLState(ctx, req.ProjectID, &st, job.Author); err != nil {
			return nil, "", err
		}
	}
	if applyErr != nil {
		return nil, "", fmt.Errorf("DS-задачи не применены: %w", applyErr)
	}
	emit("done", map[string]any{"added": added, "changed": changed, "removedDuplicates": removedDups})
	out, err := json.Marshal(map[string]any{"added": added, "changed": changed, "removedDuplicates": removedDups, "skipped": len(p.Skipped), "pending": pending, "warnings": len(p.Warnings)})
	return out, req.ProjectID, err
}

// otherTasks — задачи полного трека, которые не пришли из ML Delivery: новая DS-задача не должна их дублировать.
func otherTasks(tasks []WBSTask) []mldelivery.ExistingTask {
	var out []mldelivery.ExistingTask
	for _, t := range tasks {
		if t.MLRef == "" && !isAITask(t) {
			out = append(out, mldelivery.ExistingTask{ID: t.ID, StoryID: t.StoryID, Name: t.Name})
		}
	}
	return out
}

// estimateHours — часы WBS для «до/после»: полная разработка и AI-разработка (если AI-набора нет,
// берётся AIHours полных задач, как в итогах редактора).
func estimateHours(tasks []WBSTask) (full, ai float64) {
	hasAI := hasAITrack(tasks)
	for _, t := range tasks {
		if !countableTask(t) {
			continue
		}
		switch {
		case isAITask(t):
			ai += t.EstimatedHours
		default:
			full += t.EstimatedHours
			if !hasAI {
				ai += t.AIHours
			}
		}
	}
	return
}

func nextTaskNumber(tasks []WBSTask, prefix string) int {
	max := 0
	for _, t := range tasks {
		if i := strings.LastIndex(t.ID, "-"); i > 0 && t.ID[:i] == prefix {
			if n, err := strconv.Atoi(t.ID[i+1:]); err == nil && n > max {
				max = n
			}
		}
	}
	return max + 1
}

// dsWBS — часть результата проекта, которую меняет применение DS-задач.
type dsWBS struct {
	Phases  []WBSPhase
	Epics   []WBSEpic
	Stories []WBSStory
	Tasks   []WBSTask
	Risks   []WBSRisk
}

// applyDSChanges применяет выбранные пользователем изменения (keys). Задачи получают базу
// (basis) и хеш полей; при наличии AI-набора у каждой DS-задачи создаётся AI-двойник, иначе её
// не было бы видно в режиме «AI». Возвращает число применённых изменений.
func applyDSChanges(w *dsWBS, p mldelivery.Proposal, keys map[string]bool, basis string) (int, error) {
	hasAI := hasAITrack(w.Tasks)
	applied := 0
	newStoryID := map[string]string{} // название новой истории → id (одна история на название)
	storyOf := func(t *mldelivery.DSTask) (string, error) {
		if t.StoryID != "" {
			return t.StoryID, nil
		}
		name := strings.TrimSpace(t.NewStory)
		if id, ok := newStoryID[name]; ok {
			return id, nil
		}
		for _, s := range w.Stories { // повторное применение не плодит одноимённые истории
			if s.EpicID == dsEpicID && strings.EqualFold(s.Name, name) {
				newStoryID[name] = s.ID
				return s.ID, nil
			}
		}
		if len(w.Phases) == 0 {
			return "", errors.New("в WBS нет фаз: добавьте фазу или сгенерируйте структуру")
		}
		if !hasEpic(w.Epics, dsEpicID) {
			w.Epics = append(w.Epics, WBSEpic{ID: dsEpicID, PhaseID: w.Phases[0].ID, Name: dsEpicName, OrderIndex: len(w.Epics)})
		}
		id := fmt.Sprintf("ST-DS-%d", len(newStoryID)+countStoriesOfEpic(w.Stories, dsEpicID)+1)
		w.Stories = append(w.Stories, WBSStory{ID: id, EpicID: dsEpicID, Name: name, OrderIndex: countStoriesOfEpic(w.Stories, dsEpicID)})
		newStoryID[name] = id
		return id, nil
	}
	build := func(t *mldelivery.DSTask, storyID string) WBSTask {
		h := t.Hours
		return WBSTask{StoryID: storyID, Name: t.Name, Description: t.Description, AcceptanceCriteria: t.AcceptanceCriteria,
			EstimatedHours: h, AIHours: h, RoleName: t.Role, EstimateRationale: t.Rationale, NormRisk: NormRiskPending,
			MLRef: t.MLRef, MLHash: mldelivery.TaskHash(storyID, t.Name, t.Description, h, t.Role, t.AcceptanceCriteria), MLBasis: basis}
	}
	for _, c := range p.Changes {
		if !keys[c.Key] {
			continue
		}
		switch c.Kind {
		case "add":
			storyID, err := storyOf(c.Task)
			if err != nil {
				return applied, err
			}
			t := build(c.Task, storyID)
			t.ID = fmt.Sprintf("TSK-%04d", nextTaskNumber(w.Tasks, "TSK"))
			t.OrderIndex = 1000 + applied
			w.Tasks = append(w.Tasks, t)
			if hasAI {
				tw := t
				tw.ID, tw.Track, tw.MLTwin = fmt.Sprintf("AIT-%04d", nextTaskNumber(w.Tasks, "AIT")), TrackAI, t.ID
				w.Tasks = append(w.Tasks, tw)
			}
		case "change":
			id := c.Before.ID
			storyID, err := storyOf(c.Task)
			if err != nil {
				return applied, err
			}
			found := false
			for i := range w.Tasks {
				if w.Tasks[i].ID != id && w.Tasks[i].MLTwin != id {
					continue
				}
				found = true
				nt := build(c.Task, storyID)
				old := w.Tasks[i]
				nt.ID, nt.Track, nt.MLTwin, nt.OrderIndex = old.ID, old.Track, old.MLTwin, old.OrderIndex
				w.Tasks[i] = nt
			}
			if !found {
				return applied, fmt.Errorf("задача %s уже удалена из WBS", id)
			}
		case "remove":
			id := c.Before.ID
			removed := map[string]bool{}
			kept := w.Tasks[:0:0]
			for _, t := range w.Tasks {
				if t.ID == id || t.MLTwin == id {
					removed[t.ID] = true
					continue
				}
				kept = append(kept, t)
			}
			w.Tasks, w.Risks = kept, dropRisksOfTasks(w.Risks, removed)
		default:
			continue
		}
		applied++
	}
	return applied, nil
}

func hasEpic(epics []WBSEpic, id string) bool {
	for _, e := range epics {
		if e.ID == id {
			return true
		}
	}
	return false
}

func countStoriesOfEpic(stories []WBSStory, epicID string) int {
	n := 0
	for _, s := range stories {
		if s.EpicID == epicID {
			n++
		}
	}
	return n
}

type mlEstimate struct {
	Before *mldelivery.EstimateSnapshot `json:"before,omitempty"`
	After  mldelivery.EstimateSnapshot  `json:"after"`
}

func snapshotOf(tasks []WBSTask) mldelivery.EstimateSnapshot {
	f, a := estimateHours(tasks)
	return mldelivery.EstimateSnapshot{At: time.Now().UTC(), FullHours: f, AIHours: a, Tasks: len(tasks)}
}

// mlTasksGet — предложение DS-задач и оценка «до/после».
func (h *ProjectHandler) mlTasksGet(ctx context.Context, w http.ResponseWriter, projectID string, st mldelivery.State) {
	p, err := loadMLProposal(ctx, h.Pool, projectID)
	res, err2 := loadWBSResult(ctx, h.Pool, projectID)
	if err != nil || err2 != nil {
		slog.Error("ml-delivery: load tasks proposal", "project", projectID, "error", errors.Join(err, err2))
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"proposal":      p,
		"proposalStale": p != nil && p.DocsVersion != st.DocsVersion,
		"estimate":      mlEstimate{Before: st.EstimateBefore, After: snapshotOf(res.WBSTasks)},
	})
}

// dsConflictError — предложение не применимо к текущему WBS (задачу уже удалили или переименовали).
type dsConflictError struct{ error }

func (e dsConflictError) Unwrap() error { return e.error }

// applyDSProposal применяет изменения из набора keys к WBS проекта, запоминает снимок «до» (только при
// первом применении), обновляет состояние st и убирает применённое из предложения. Состояние в базу
// пишет вызывающий. Возвращает число применённых изменений.
func applyDSProposal(ctx context.Context, pool *pgxpool.Pool, projectID, user string, st *mldelivery.State, p *mldelivery.Proposal, set map[string]bool) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var current int
	if err := tx.QueryRow(ctx, `SELECT COALESCE((result->'mlDelivery'->>'docsVersion')::int,0) FROM saved_projects WHERE id=$1 FOR UPDATE`, projectID).Scan(&current); err != nil {
		return 0, err
	}
	if current != p.DocsVersion {
		return 0, dsConflictError{errMLRevision}
	}
	res, err := loadWBSResult(ctx, tx, projectID)
	if err != nil {
		return 0, err
	}
	before := snapshotOf(res.WBSTasks)
	wb := dsWBS{Phases: res.WBSPhases, Epics: res.WBSEpics, Stories: res.WBSStories, Tasks: res.WBSTasks, Risks: res.WBSRisks}
	basis := dsBasis(*st)
	n, err := applyDSChanges(&wb, *p, set, basis)
	if err != nil {
		return n, dsConflictError{err}
	}
	if err := saveProjectResultKeys(ctx, tx, projectID, map[string]any{
		"wbsEpics": wb.Epics, "wbsStories": wb.Stories, "wbsTasks": wb.Tasks, "wbsRisks": wb.Risks}); err != nil {
		return n, err
	}
	now := time.Now().UTC()
	if st.EstimateBefore == nil {
		st.EstimateBefore = &before
	}
	if st.DSTasks == nil {
		st.DSTasks = &mldelivery.DSTasksState{}
	}
	st.DSTasks.Basis, st.DSTasks.AppliedAt, st.DSTasks.AppliedBy = basis, &now, user
	st.EstimateReview = nil // оценка изменилась: прежняя отметка DS недействительна
	rest := p.Changes[:0:0]
	for _, c := range p.Changes {
		if !set[c.Key] {
			rest = append(rest, c)
		}
	}
	p.Changes = rest
	if err := saveMLProposal(ctx, tx, projectID, user, *p); err != nil {
		return n, err
	}
	if err := writeMLState(ctx, tx, projectID, *st, user); err != nil {
		return n, err
	}
	if err := tx.Commit(ctx); err != nil {
		return n, err
	}
	snapshotProjectGraph(ctx, pool, projectID, user, "ml delivery ds tasks")
	return n, nil
}

// mlTasksApply применяет выбранные пользователем изменения (то, что осталось после автоматического применения).
func (h *ProjectHandler) mlTasksApply(ctx context.Context, w http.ResponseWriter, projectID, user string, st mldelivery.State, keys []string) {
	p, err := loadMLProposal(ctx, h.Pool, projectID)
	if err != nil || p == nil {
		JSONError(w, "предложение не подготовлено", http.StatusBadRequest)
		return
	}
	if p.DocsVersion != st.DocsVersion {
		JSONError(w, "Документы изменились: подготовьте DS-задачи заново", http.StatusConflict)
		return
	}
	set := map[string]bool{}
	for _, k := range keys {
		set[k] = true
	}
	known := map[string]bool{}
	for _, c := range p.Changes {
		known[c.Key] = true
	}
	for k := range set {
		if !known[k] {
			JSONError(w, "в предложении нет изменения "+k, http.StatusBadRequest)
			return
		}
	}
	if len(set) == 0 {
		JSONError(w, "не выбрано ни одного изменения", http.StatusBadRequest)
		return
	}
	n, err := applyDSProposal(ctx, h.Pool, projectID, user, &st, p, set)
	var conflict dsConflictError
	switch {
	case errors.As(err, &conflict):
		JSONError(w, err.Error(), http.StatusConflict) // WBS изменился после подготовки предложения
		return
	case err != nil:
		slog.Error("ml-delivery: apply DS tasks", "project", projectID, "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	res, _ := loadWBSResult(ctx, h.Pool, projectID)
	writeJSON(w, http.StatusOK, map[string]any{"applied": n, "state": st, "estimate": mlEstimate{Before: st.EstimateBefore, After: snapshotOf(res.WBSTasks)}})
}
