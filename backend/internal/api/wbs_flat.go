package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"arcspace/backend/internal/ai"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PushEstimatorReq struct {
	EstimatorProjectName string `json:"estimatorProjectName,omitempty"`
	DefaultRoleName      string `json:"defaultRoleName,omitempty"`
	// EstimateMode — какая оценка уходит в часы задач: "full" (по умолчанию,
	// полная разработка) или "ai" (через вайбкодинг) — как переключатель в WBS.
	EstimateMode string `json:"estimateMode,omitempty"`
}

type estimatorRoleDTO struct {
	ID          string  `json:"id"`
	InternalID  string  `json:"internalId,omitempty"`
	Name        string  `json:"name"`
	LabelRu     *string `json:"labelRu"`
	DefaultRate float64 `json:"defaultRate"`
}

// estimatorRolesByName — индекс ролей Доли для сопоставления с ролями arcspace.
// В Доле name — английское ("Analyst"), русское название — в labelRu, поэтому
// индексируем оба. В roleId задачи годится только внутренний id (internalId):
// у канонических ролей (PM, Team Lead) поле id — slug, а не FK (см. /api/roles в Доле).
func estimatorRolesByName(roles []estimatorRoleDTO) map[string]string {
	byName := make(map[string]string, len(roles)*2)
	for _, r := range roles {
		id := r.ID
		if r.InternalID != "" {
			id = r.InternalID
		}
		byName[r.Name] = id
		if r.LabelRu != nil && *r.LabelRu != "" {
			byName[*r.LabelRu] = id
		}
	}
	return byName
}

type WBSFlatPayload struct {
	Phases  []WBSPhase `json:"phases"`
	Epics   []WBSEpic  `json:"epics"`
	Stories []WBSStory `json:"stories"`
	Tasks   []WBSTask  `json:"tasks"`
	Risks   []WBSRisk  `json:"risks"`
	// Warnings — трек, который не удалось сгенерировать (другой сохранён).
	Warnings []string `json:"warnings,omitempty"`
}

// pruneWBSRisks убирает риски, чей узел удалён (например, после перегенерации задач).
func pruneWBSRisks(resp *AnalysisResponse) {
	if len(resp.WBSRisks) == 0 {
		return
	}
	ids := make(map[string]bool)
	for _, p := range resp.WBSPhases {
		ids[p.ID] = true
	}
	for _, e := range resp.WBSEpics {
		ids[e.ID] = true
	}
	for _, s := range resp.WBSStories {
		ids[s.ID] = true
	}
	for _, t := range resp.WBSTasks {
		ids[t.ID] = true
	}
	kept := resp.WBSRisks[:0]
	for _, r := range resp.WBSRisks {
		owner := r.TaskID
		if owner == "" {
			owner = r.StoryID
		}
		if owner == "" {
			owner = r.EpicID
		}
		if owner == "" {
			owner = r.PhaseID
		}
		if r.ScopeLevel == "project" || ids[owner] {
			kept = append(kept, r)
		}
	}
	resp.WBSRisks = kept
}

func GetWBSFlat(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, projectID string) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	var resultJSON []byte
	err := pool.QueryRow(ctx,
		`SELECT result FROM saved_projects WHERE id=$1`, projectID).Scan(&resultJSON)
	if err == pgx.ErrNoRows {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	if err != nil {
		slog.Error("get project result", "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}

	var resp AnalysisResponse
	if len(resultJSON) > 0 {
		// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
		_ = json.Unmarshal(resultJSON, &resp)
	}

	payload := WBSFlatPayload{
		Phases:  resp.WBSPhases,
		Epics:   resp.WBSEpics,
		Stories: resp.WBSStories,
		Tasks:   resp.WBSTasks,
		Risks:   resp.WBSRisks,
	}
	// Сохранённая WBS могла прийти от модели с битыми ссылками (эпик без фазы,
	// история без эпика) — такие узлы не видны в редакторе. Чиним при чтении;
	// в БД исправленная иерархия попадёт при следующем сохранении редактора.
	payload.Phases, payload.Stories, payload.Tasks = repairWBSHierarchy(payload.Phases, payload.Epics, payload.Stories, payload.Tasks)
	if payload.Risks == nil {
		payload.Risks = []WBSRisk{}
	}
	if payload.Phases == nil {
		payload.Phases = []WBSPhase{}
	}
	if payload.Epics == nil {
		payload.Epics = []WBSEpic{}
	}
	if payload.Stories == nil {
		payload.Stories = []WBSStory{}
	}
	if payload.Tasks == nil {
		payload.Tasks = []WBSTask{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(payload)
}

func PutWBSFlat(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, projectID string) {
	var payload WBSFlatPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		JSONError(w, "invalid request body", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	tx, err := pool.Begin(ctx)
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(ctx)
	var resultJSON []byte
	if err := tx.QueryRow(ctx, `SELECT result FROM saved_projects WHERE id=$1 FOR UPDATE`, projectID).Scan(&resultJSON); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			JSONError(w, "project not found", http.StatusNotFound)
		} else {
			JSONError(w, "database error", http.StatusInternalServerError)
		}
		return
	}
	var resp AnalysisResponse
	if err := json.Unmarshal(resultJSON, &resp); err != nil {
		JSONError(w, "invalid stored project", http.StatusInternalServerError)
		return
	}
	carryServerTaskFields(resp.WBSTasks, payload.Tasks)
	before, _ := json.Marshal(resp.WBSTasks)
	after, _ := json.Marshal(payload.Tasks)
	resp.WBSPhases, resp.WBSEpics, resp.WBSStories, resp.WBSTasks, resp.WBSRisks = payload.Phases, payload.Epics, payload.Stories, payload.Tasks, payload.Risks
	pruneWBSRisks(&resp)
	patch := map[string]any{"wbsPhases": resp.WBSPhases, "wbsEpics": resp.WBSEpics, "wbsStories": resp.WBSStories, "wbsTasks": resp.WBSTasks, "wbsRisks": resp.WBSRisks}
	if string(before) != string(after) {
		st, err := loadMLDelivery(ctx, tx, projectID)
		if err != nil {
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		if st.HasDS {
			st.EstimateReview = nil
			patch["mlDelivery"] = st
		}
	}
	if err := saveProjectResultKeys(ctx, tx, projectID, patch); err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func SyncWBSFromAnalysis(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, projectID string) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	var resultJSON []byte
	err := pool.QueryRow(ctx,
		`SELECT result FROM saved_projects WHERE id=$1`, projectID).Scan(&resultJSON)
	if err == pgx.ErrNoRows {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	if err != nil {
		slog.Error("get project result", "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}

	var resp AnalysisResponse
	if len(resultJSON) > 0 {
		// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
		_ = json.Unmarshal(resultJSON, &resp)
	}

	if resp.WBSPhases == nil {
		resp.WBSPhases = []WBSPhase{}
	}
	if resp.WBSEpics == nil {
		resp.WBSEpics = []WBSEpic{}
	}
	if resp.WBSStories == nil {
		resp.WBSStories = []WBSStory{}
	}
	if resp.WBSTasks == nil {
		resp.WBSTasks = []WBSTask{}
	}

	updatedJSON, err := json.Marshal(resp)
	if err != nil {
		slog.Error("marshal synced result", "error", err)
		JSONError(w, "serialization error", http.StatusInternalServerError)
		return
	}

	_, err = pool.Exec(ctx,
		`UPDATE saved_projects SET result=$1, updated_at=NOW() WHERE id=$2`,
		string(updatedJSON), projectID)
	if err != nil {
		slog.Error("sync wbs update", "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}

	payload := WBSFlatPayload{Phases: resp.WBSPhases, Epics: resp.WBSEpics, Stories: resp.WBSStories, Tasks: resp.WBSTasks, Risks: resp.WBSRisks}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(payload)
}

func PushWBSToEstimator(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, projectID string, estimatorBaseURL string, estimatorAPIKey string) {
	if estimatorAPIKey == "" {
		JSONError(w, "ESTIMATOR_API_KEY not configured", http.StatusBadGateway)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	var resultJSON []byte
	err := pool.QueryRow(ctx,
		`SELECT result FROM saved_projects WHERE id=$1`, projectID).Scan(&resultJSON)
	if err == pgx.ErrNoRows {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	if err != nil {
		slog.Error("get project result", "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}

	var resp AnalysisResponse
	if len(resultJSON) > 0 {
		// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
		_ = json.Unmarshal(resultJSON, &resp)
	}

	if resp.EstimatorProjectID != "" {
		JSONError(w, "already pushed to estimator (project ID: "+resp.EstimatorProjectID+")", http.StatusConflict)
		return
	}

	var reqBody PushEstimatorReq
	// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
	_ = json.NewDecoder(r.Body).Decode(&reqBody)

	client := &http.Client{Timeout: 30 * time.Second}
	mapping := &EstimatorMapping{
		Phases:  make(map[string]string),
		Epics:   make(map[string]string),
		Stories: make(map[string]string),
		Tasks:   make(map[string]string),
		Risks:   make(map[string]string),
	}

	roles, err := estimatorGetRoles(ctx, client, estimatorBaseURL, estimatorAPIKey)
	if err != nil {
		JSONError(w, "estimator unreachable (roles): "+err.Error(), http.StatusBadGateway)
		return
	}
	if len(roles) == 0 {
		JSONError(w, "estimator has no active roles", http.StatusBadGateway)
		return
	}
	// ТЗ п.1: у каждой задачи — своя роль; defaultRoleID только фолбэк
	// для задач, чья роль не найдена в estimator'е.
	rolesByName := estimatorRolesByName(roles)
	defaultRoleID := roles[0].ID
	if roles[0].InternalID != "" {
		defaultRoleID = roles[0].InternalID
	}
	if reqBody.DefaultRoleName != "" {
		if id, ok := rolesByName[reqBody.DefaultRoleName]; ok {
			slog.Info("using default role", "roleID", id, "name", reqBody.DefaultRoleName)
		} else {
			JSONError(w, fmt.Sprintf("role %q not found in estimator", reqBody.DefaultRoleName), http.StatusBadGateway)
			return
		}
	}

	projectName := reqBody.EstimatorProjectName
	if projectName == "" {
		projectName = "ArcSpace WBS Push"
	}
	estimatorProjectID, err := estimatorCreateProject(ctx, client, estimatorBaseURL, estimatorAPIKey, projectName)
	if err != nil {
		slog.Error("create estimator project", "error", err)
		JSONError(w, "estimator error (create project): "+err.Error(), http.StatusBadGateway)
		return
	}
	mapping.ProjectID = estimatorProjectID
	slog.Info("estimator project created", "estimatorProjectID", estimatorProjectID)

	if err := pushWBSPhases(ctx, client, estimatorBaseURL, estimatorAPIKey, estimatorProjectID, resp.WBSPhases, mapping); err != nil {
		failPushEstimator(w, estimatorProjectID, mapping, err)
		return
	}
	if err := pushWBSEpics(ctx, client, estimatorBaseURL, estimatorAPIKey, mapping, resp.WBSEpics); err != nil {
		failPushEstimator(w, estimatorProjectID, mapping, err)
		return
	}
	if err := pushWBSStories(ctx, client, estimatorBaseURL, estimatorAPIKey, mapping, resp.WBSStories); err != nil {
		failPushEstimator(w, estimatorProjectID, mapping, err)
		return
	}
	if err := pushWBSTasks(ctx, client, estimatorBaseURL, estimatorAPIKey, defaultRoleID, rolesByName, mapping, tasksForEstimator(resp.WBSTasks, reqBody.EstimateMode)); err != nil {
		failPushEstimator(w, estimatorProjectID, mapping, err)
		return
	}
	if err := pushWBSRisks(ctx, client, estimatorBaseURL, estimatorAPIKey, estimatorProjectID, mapping, resp.WBSRisks); err != nil {
		failPushEstimator(w, estimatorProjectID, mapping, err)
		return
	}

	resp.EstimatorProjectID = estimatorProjectID
	resp.EstimatorMapping = mapping
	updatedJSON, err := json.Marshal(resp)
	if err == nil {
		if _, uerr := pool.Exec(ctx,
			`UPDATE saved_projects SET result=$1, updated_at=NOW() WHERE id=$2`,
			string(updatedJSON), projectID); uerr != nil {
			slog.Warn("wbs push: save estimator link", "project", projectID, "error", uerr)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status":             "pushed",
		"estimatorProjectId": estimatorProjectID,
		"mapping":            mapping,
	})
}

func pushWBSPhases(ctx context.Context, client *http.Client, baseURL, apiKey, projectID string, phases []WBSPhase, m *EstimatorMapping) error {
	for _, phase := range phases {
		id, err := estimatorCreate(ctx, client, baseURL, apiKey, "/api/phases", phaseBody(projectID, phase))
		if err != nil {
			return fmt.Errorf("create phase %q: %w", phase.Name, err)
		}
		m.Phases[phase.ID] = id
		slog.Info("phase created", "arcID", phase.ID, "estimatorID", id)
	}
	return nil
}

func pushWBSEpics(ctx context.Context, client *http.Client, baseURL, apiKey string, m *EstimatorMapping, epics []WBSEpic) error {
	for _, epic := range epics {
		estPhaseID, ok := m.Phases[epic.PhaseID]
		if !ok {
			slog.Warn("epic refers to unknown phase, skipping", "epicName", epic.Name, "phaseID", epic.PhaseID)
			continue
		}
		id, err := estimatorCreate(ctx, client, baseURL, apiKey, "/api/epics", epicBody(estPhaseID, epic))
		if err != nil {
			return fmt.Errorf("create epic %q: %w", epic.Name, err)
		}
		m.Epics[epic.ID] = id
		slog.Info("epic created", "arcID", epic.ID, "estimatorID", id)
	}
	return nil
}

func pushWBSStories(ctx context.Context, client *http.Client, baseURL, apiKey string, m *EstimatorMapping, stories []WBSStory) error {
	for _, story := range stories {
		estEpicID, ok := m.Epics[story.EpicID]
		if !ok {
			slog.Warn("story refers to unknown epic, skipping", "storyName", story.Name, "epicID", story.EpicID)
			continue
		}
		id, err := estimatorCreate(ctx, client, baseURL, apiKey, "/api/stories", storyBody(estEpicID, story))
		if err != nil {
			return fmt.Errorf("create story %q: %w", story.Name, err)
		}
		m.Stories[story.ID] = id
		slog.Info("story created", "arcID", story.ID, "estimatorID", id)
	}
	return nil
}

// tasksForEstimator — задачи для push в Долю: без работ, по которым риск «нет
// норматива» ещё не подтверждён, с часами выбранной оценки (full | ai).
// tasksForEstimator — задачи для «В Долю» в выбранной оценке. AI: задачи
// AI-трека, если он сгенерирован; иначе задачи полной разработки с AI-часами.
func tasksForEstimator(tasks []WBSTask, mode string) []WBSTask {
	aiTrack := mode == "ai" && hasAITrack(tasks)
	out := make([]WBSTask, 0, len(tasks))
	for _, t := range tasks {
		if !countableTask(t) || isAITask(t) != aiTrack {
			continue
		}
		if mode == "ai" && !aiTrack && t.AIHours > 0 {
			t.EstimatedHours = t.AIHours
		}
		out = append(out, t)
	}
	return out
}

func pushWBSTasks(ctx context.Context, client *http.Client, baseURL, apiKey, defaultRoleID string, rolesByName map[string]string, m *EstimatorMapping, tasks []WBSTask) error {
	for _, task := range tasks {
		estStoryID, ok := m.Stories[task.StoryID]
		if !ok {
			slog.Warn("task refers to unknown story, skipping", "taskName", task.Name, "storyID", task.StoryID)
			continue
		}
		// ТЗ п.1: roleId — роль конкретной задачи, а не общий дефолт.
		roleID := taskEstimatorRoleID(task, rolesByName, defaultRoleID)
		id, err := estimatorCreate(ctx, client, baseURL, apiKey, "/api/tasks", taskBody(estStoryID, roleID, task))
		if err != nil {
			return fmt.Errorf("create task %q: %w", task.Name, err)
		}
		m.Tasks[task.ID] = id
		slog.Info("task created", "arcID", task.ID, "estimatorID", id)
	}
	return nil
}

func failPushEstimator(w http.ResponseWriter, projectID string, mapping *EstimatorMapping, cause error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadGateway)
	json.NewEncoder(w).Encode(map[string]any{
		"status":             "partial",
		"estimatorProjectId": projectID,
		"mapping":            mapping,
		"error":              cause.Error(),
	})
}

// ─── estimator HTTP helpers ────────────────────────────────────────────────

func estimatorDo(ctx context.Context, client *http.Client, method, url, apiKey string, body any) ([]byte, error) {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request: %w", err)
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reqBody)
	if err != nil {
		return nil, fmt.Errorf("new request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http do: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	if resp.StatusCode >= 400 {
		return respBytes, fmt.Errorf("estimator status %d: %s", resp.StatusCode, string(respBytes))
	}
	return respBytes, nil
}

func estimatorGetRoles(ctx context.Context, client *http.Client, baseURL, apiKey string) ([]estimatorRoleDTO, error) {
	respBytes, err := estimatorDo(ctx, client, http.MethodGet, baseURL+"/api/roles", apiKey, nil)
	if err != nil {
		return nil, err
	}
	var roles []estimatorRoleDTO
	if err := json.Unmarshal(respBytes, &roles); err != nil {
		return nil, fmt.Errorf("parse roles: %w", err)
	}
	return roles, nil
}

// pushWBSRisks создаёт в Доле риски узлов (POST /api/risks) — после задач,
// когда известны id всех узлов в Доле. Риск узла, не попавшего в Долю, пропускается.
func pushWBSRisks(ctx context.Context, client *http.Client, baseURL, apiKey, estimatorProjectID string, m *EstimatorMapping, risks []WBSRisk) error {
	for _, risk := range risks {
		body, ok := riskBody(estimatorProjectID, m, risk)
		if !ok {
			slog.Warn("risk refers to unknown node, skipping", "riskTitle", risk.Title, "scope", risk.ScopeLevel)
			continue
		}
		id, err := estimatorCreate(ctx, client, baseURL, apiKey, "/api/risks", body)
		if err != nil {
			return fmt.Errorf("create risk %q: %w", risk.Title, err)
		}
		m.Risks[risk.ID] = id
		slog.Info("risk created", "arcID", risk.ID, "estimatorID", id)
	}
	return nil
}

// riskBody — тело POST /api/risks Доли (CreateRiskSchema): привязка к узлу через id
// в Доле, значения приводятся к ограничениям схемы (multiplier 1..5, probability 0..1,
// title ≤ 200, enum-поля с дефолтами Доли). false — узел риска в Долю не попал.
func riskBody(estimatorProjectID string, m *EstimatorMapping, r WBSRisk) (map[string]any, bool) {
	b := map[string]any{}
	switch r.ScopeLevel {
	case "project":
		b["projectId"] = estimatorProjectID
	case "phase":
		id, ok := m.Phases[r.PhaseID]
		if !ok {
			return nil, false
		}
		b["phaseId"] = id
	case "epic":
		id, ok := m.Epics[r.EpicID]
		if !ok {
			return nil, false
		}
		b["epicId"] = id
	case "story":
		id, ok := m.Stories[r.StoryID]
		if !ok {
			return nil, false
		}
		b["storyId"] = id
	case "task":
		id, ok := m.Tasks[r.TaskID]
		if !ok {
			return nil, false
		}
		b["taskId"] = id
	default:
		return nil, false
	}
	b["scopeLevel"] = r.ScopeLevel

	riskType := r.Type
	switch riskType {
	case "technical", "business", "resource", "external":
	default:
		riskType = "technical"
	}
	impact := r.Impact
	switch impact {
	case "low", "medium", "high", "critical":
	default:
		impact = "medium"
	}
	title := strings.TrimSpace(r.Title)
	if title == "" {
		title = "Риск"
	}
	b["type"] = riskType
	b["impact"] = impact
	b["title"] = truncateName(title)
	b["probability"] = math.Min(math.Max(r.Probability, 0), 1)
	b["multiplier"] = math.Min(math.Max(r.Multiplier, 1), 5)
	if r.Description != "" {
		b["description"] = r.Description
	}
	if r.MitigationPlan != "" {
		b["mitigationPlan"] = r.MitigationPlan
	}
	return b, true
}

func estimatorCreateProject(ctx context.Context, client *http.Client, baseURL, apiKey, name string) (string, error) {
	respBytes, err := estimatorDo(ctx, client, http.MethodPost, baseURL+"/api/projects", apiKey, map[string]string{"name": truncateName(name)})
	if err != nil {
		return "", err
	}
	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return "", fmt.Errorf("parse project response: %w", err)
	}
	if result.ID == "" {
		return "", fmt.Errorf("estimator returned empty project id; body: %s", string(respBytes))
	}
	return result.ID, nil
}

func estimatorCreate(ctx context.Context, client *http.Client, baseURL, apiKey, path string, body map[string]any) (string, error) {
	respBytes, err := estimatorDo(ctx, client, http.MethodPost, baseURL+path, apiKey, body)
	if err != nil {
		return "", err
	}
	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(respBytes, &result); err != nil {
		return "", fmt.Errorf("parse %s response: %w", path, err)
	}
	return result.ID, nil
}

// ─── estimator body builders ──────────────────────────────────────────────

// estimatorNameMaxLen — максимальная длина name в API Доли (Pydantic: max_length=200).
const estimatorNameMaxLen = 200

// truncateName обрезает имя до estimatorNameMaxLen символов по рунам (UTF-8-safe),
// добавляя многоточие при усечении.
func truncateName(name string) string {
	r := []rune(strings.TrimSpace(name))
	if len(r) <= estimatorNameMaxLen {
		return string(r)
	}
	return string(r[:estimatorNameMaxLen-1]) + "…"
}

func phaseBody(projectID string, p WBSPhase) map[string]any {
	b := map[string]any{
		"projectId":  projectID,
		"name":       truncateName(p.Name),
		"orderIndex": p.OrderIndex,
	}
	if p.Description != "" {
		b["description"] = p.Description
	}
	if p.StartDate != "" {
		b["startDate"] = p.StartDate
	}
	if p.EndDate != "" {
		b["endDate"] = p.EndDate
	}
	return b
}

func epicBody(phaseID string, e WBSEpic) map[string]any {
	b := map[string]any{
		"phaseId":    phaseID,
		"name":       truncateName(e.Name),
		"orderIndex": e.OrderIndex,
	}
	if e.Description != "" {
		b["description"] = e.Description
	}
	if e.BusinessValue != "" {
		b["businessValue"] = e.BusinessValue
	}
	if e.Assumptions != "" {
		b["assumptions"] = e.Assumptions
	}
	return b
}

func storyBody(epicID string, s WBSStory) map[string]any {
	name := truncateName(s.Name)
	b := map[string]any{
		"epicId":     epicID,
		"name":       name,
		"orderIndex": s.OrderIndex,
	}
	description := s.Description
	if name != s.Name && strings.TrimSpace(description) == "" {
		// Усечённое имя не теряет суть: полный текст уходит в описание.
		description = s.Name
	}
	if description != "" {
		b["description"] = description
	}
	if s.AcceptanceCriteria != "" {
		b["acceptanceCriteria"] = s.AcceptanceCriteria
	}
	if s.Constraints != "" {
		b["constraints"] = s.Constraints
	}
	switch s.ComplexityLabel {
	case "XS", "S", "M", "L", "XL":
		b["complexityLabel"] = s.ComplexityLabel
	}
	return b
}

func taskBody(storyID, roleID string, t WBSTask) map[string]any {
	estHours := t.EstimatedHours
	if estHours <= 0 {
		estHours = 1.0
	}
	b := map[string]any{
		"storyId":        storyID,
		"name":           truncateName(t.Name),
		"roleId":         roleID,
		"estimatedHours": estHours,
		"orderIndex":     t.OrderIndex,
	}
	if t.Description != "" {
		b["description"] = t.Description
	}
	if t.AcceptanceCriteria != "" {
		b["acceptanceCriteria"] = t.AcceptanceCriteria
	}
	if t.Constraints != "" {
		b["constraints"] = t.Constraints
	}
	// Ограничения схемы Доли: customRate > 0, riskMultiplier в [1, 5].
	if t.CustomRate != nil && *t.CustomRate > 0 {
		b["customRate"] = *t.CustomRate
	}
	if t.RiskMultiplier != nil && *t.RiskMultiplier >= 1 && *t.RiskMultiplier <= 5 {
		b["riskMultiplier"] = *t.RiskMultiplier
	}
	if t.StartDate != "" {
		b["startDate"] = t.StartDate
	}
	if t.EndDate != "" {
		b["endDate"] = t.EndDate
	}
	return b
}

type taskStory struct {
	ID                 string `json:"id"`
	EpicID             string `json:"epicId"`
	Name               string `json:"name"`
	Description        string `json:"description"`
	AcceptanceCriteria string `json:"acceptanceCriteria,omitempty"`
	Constraints        string `json:"constraints,omitempty"`
}

func toTaskStories(stories []WBSStory) []taskStory {
	out := make([]taskStory, 0, len(stories))
	for _, s := range stories {
		desc := s.Description
		if len([]rune(desc)) > 500 {
			desc = string([]rune(desc)[:500]) + "..."
		}
		// Критерии приёмки и ограничения — основа обоснования часов, поэтому
		// передаём их полнее, чем описание.
		ac := s.AcceptanceCriteria
		if len([]rune(ac)) > 800 {
			ac = string([]rune(ac)[:800]) + "..."
		}
		cn := s.Constraints
		if len([]rune(cn)) > 500 {
			cn = string([]rune(cn)[:500]) + "..."
		}
		out = append(out, taskStory{
			ID:                 s.ID,
			EpicID:             s.EpicID,
			Name:               s.Name,
			Description:        desc,
			AcceptanceCriteria: ac,
			Constraints:        cn,
		})
	}
	return out
}

// synthesizeMissingWBS дозаполняет WBS через ИИ, когда в результате анализа нет сторей:
//   - если эпиков тоже нет — синтезируется полная структура (фазы+эпики+стори) из требований;
//   - если эпики есть — генерируются только стори по существующим эпикам.
//
// Полученная структура записывается в saved_projects.result, чтобы вкладка WBS
// показала её без повторного запуска анализа.
func synthesizeMissingWBS(ctx context.Context, pool *pgxpool.Pool, projectID string, resp *AnalysisResponse, requirements string, queue *ai.RequestQueue, router *ai.Router) error {
	if len(resp.WBSEpics) == 0 {
		phases, epics, stories, _, err := analyzePrdLikeDolya(ctx, queue, router, requirements)
		if err != nil {
			slog.Warn("WBS synthesis fallback failed", "error", err)
			return fmt.Errorf("no stories found and AI failed to generate WBS structure: %w", err)
		}
		if len(stories) == 0 {
			return fmt.Errorf("no stories found and AI returned no usable WBS structure")
		}
		resp.WBSPhases = phases
		resp.WBSEpics = epics
		resp.WBSStories = stories
	} else {
		epicsJSON, _ := json.Marshal(resp.WBSEpics)
		prompt := BuildPrompt(PTWbsStories, "", string(epicsJSON))
		genResp, err := callAIWithChunkingPurpose(ctx, queue, router, prompt, "wbs.stories")
		if err != nil || genResp == nil {
			slog.Warn("story generation fallback failed", "error", err)
			return fmt.Errorf("no stories found and AI failed to generate stories: %w", err)
		}
		generated := parseArrayResponse[WBSStory](coerceWBSJSON(genResp.Content), "stories")
		epicIDs := make(map[string]bool, len(resp.WBSEpics))
		for _, e := range resp.WBSEpics {
			epicIDs[e.ID] = true
		}
		clean := make([]WBSStory, 0, len(generated))
		for _, s := range generated {
			if !epicIDs[s.EpicID] && len(resp.WBSEpics) > 0 {
				slog.Warn("generated story references unknown epic, reassigning", "storyID", s.ID, "epicID", s.EpicID, "targetEpic", resp.WBSEpics[0].ID)
				s.EpicID = resp.WBSEpics[0].ID
			}
			clean = append(clean, s)
		}
		ensureWBSIDs(resp.WBSPhases, resp.WBSEpics, clean)
		if len(clean) == 0 {
			return fmt.Errorf("no stories found and AI returned no stories")
		}
		resp.WBSStories = clean
	}
	// Сохраняем дозаполненную структуру в БД (ошибку записи логируем, но не прерываем
	// генерацию задач — структура уже есть в памяти).
	// Только WBS-ключи, слиянием (jsonb ||): целиком записанный AnalysisResponse стирает ключи вне
	// структуры — паспорт PRD и состояние ML Delivery.
	patch := map[string]any{"wbsPhases": resp.WBSPhases, "wbsEpics": resp.WBSEpics, "wbsStories": resp.WBSStories}
	if patchJSON, err := json.Marshal(patch); err == nil {
		if _, execErr := pool.Exec(ctx,
			`UPDATE saved_projects SET result=COALESCE(result,'{}'::jsonb) || $1::jsonb, updated_at=NOW() WHERE id=$2`,
			string(patchJSON), projectID); execErr != nil {
			slog.Warn("persist synthesized WBS failed", "projectID", projectID, "error", execErr)
		}
	}
	return nil
}

// GenerateTasks — синхронный HTTP-handler генерации WBS-задач.
func GenerateTasks(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, projectID string, queue *ai.RequestQueue, router *ai.Router) {
	ctx, cancel := context.WithTimeout(r.Context(), GenerateTasksTimeout)
	defer cancel()

	var body struct {
		Track string    `json:"track"`
		Scope TaskScope `json:"scope"`
	}
	// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body)
	out, err := generateTasksCore(ctx, pool, projectID, queue, router, body.Track, body.Scope)
	if err != nil {
		code := http.StatusInternalServerError
		if strings.Contains(err.Error(), "not found") {
			code = http.StatusNotFound
		} else if strings.Contains(err.Error(), "no stories") || strings.Contains(err.Error(), "unknown ") {
			code = http.StatusBadRequest
		}
		JSONError(w, err.Error(), code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(json.RawMessage(out))
}

// generateTasksCore генерирует задачи WBS по stories проекта для трека
// full | ai | both (wbs_tracks.go): задачи другого трека сохраняются. Непустой scope
// пересоздаёт задачи только выбранных историй (wbs_scope.go). Пишет в saved_projects
// только WBS-ключи (атомарно) и возвращает WBSFlatPayload.
func generateTasksCore(ctx context.Context, pool *pgxpool.Pool, projectID string, queue *ai.RequestQueue, router *ai.Router, track string, scope TaskScope) ([]byte, error) {
	track = normalizeTrack(track)
	var resultJSON []byte
	var requirements string
	err := pool.QueryRow(ctx,
		`SELECT result, COALESCE(requirements, '') FROM saved_projects WHERE id=$1`, projectID).Scan(&resultJSON, &requirements)
	if err == pgx.ErrNoRows {
		return nil, fmt.Errorf("project not found")
	}
	if err != nil {
		slog.Error("get project result", "error", err)
		return nil, fmt.Errorf("database error")
	}

	var resp AnalysisResponse
	if len(resultJSON) > 0 {
		// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
		_ = json.Unmarshal(resultJSON, &resp)
	}

	stories := resp.WBSStories
	epics := resp.WBSEpics
	var scopedStories map[string]bool
	if !scope.Empty() {
		var err error
		if scopedStories, err = scope.StoryIDs(epics, stories, resp.WBSTasks); err != nil {
			return nil, err
		}
		if len(scopedStories) == 0 {
			return nil, fmt.Errorf("no stories in the selected scope")
		}
		var selected []WBSStory
		epicHas := map[string]bool{}
		for _, st := range stories {
			if scopedStories[st.ID] {
				selected = append(selected, st)
				epicHas[st.EpicID] = true
			}
		}
		var selEpics []WBSEpic
		for _, e := range epics {
			if epicHas[e.ID] {
				selEpics = append(selEpics, e)
			}
		}
		stories, epics = selected, selEpics
	}
	if len(stories) == 0 {
		// В PRD нет готовых сторей — генерируем недостающие уровни WBS через ИИ
		// (эпики+стори целиком либо только стори, если эпики уже есть),
		// после чего продолжаем обычную генерацию задач.
		slog.Warn("no stories in result, generating missing WBS parts via AI", "phases", len(resp.WBSPhases), "epics", len(epics))
		if genErr := synthesizeMissingWBS(ctx, pool, projectID, &resp, requirements, queue, router); genErr != nil {
			return nil, genErr
		}
		stories = resp.WBSStories
		epics = resp.WBSEpics
	}

	if stories = withoutPlanStories(stories); len(stories) == 0 {
		return nil, fmt.Errorf("no stories to generate: tasks of the work plan are not regenerated")
	}

	storiesByEpic := make(map[string][]WBSStory)
	for _, s := range stories {
		storiesByEpic[s.EpicID] = append(storiesByEpic[s.EpicID], s)
	}

	var taskGroups []taskGroup

	for i := 0; i < len(epics); i += 4 {
		end := i + 4
		if end > len(epics) {
			end = len(epics)
		}
		batch := epics[i:end]
		var remaining []WBSStory
		names := ""
		for j, epic := range batch {
			if names != "" {
				names += ", "
			}
			names += epic.Name
			remaining = append(remaining, storiesByEpic[epic.ID]...)
			// осознанно игнорируем: индекс j не нужен — порядок задаёт сам срез batch.
			_ = j
		}
		if len(remaining) > 0 {
			b, _ := json.Marshal(toTaskStories(remaining))
			taskGroups = append(taskGroups, taskGroup{
				storiesJSON: string(b),
				epicNames:   names,
			})
		}
	}

	if len(taskGroups) == 0 {
		slog.Warn("no matching epic-story groups, creating fallback group with all stories", "storyCount", len(stories))
		b, _ := json.Marshal(toTaskStories(stories))
		taskGroups = append(taskGroups, taskGroup{
			storiesJSON: string(b),
			epicNames:   "all",
		})
	}

	// Оценки задач опираются на полный каталог нормативов (fallback — нормативы,
	// сопоставленные при анализе), см. wbs_estimates.go.
	normIdx := newNormIndex(loadNormCatalogForGeneration(ctx, resp.MatchedTasks))
	projectContext := taskProjectContext(resp.AnalysisSummary, requirements)
	if arch := tasksArchContext(consistencyInputFromResult(resultJSON)); arch != "" {
		projectContext += "\n\n" + arch
	}
	// Решения и зафиксированные факты паспорта PRD — те же, что у схем.
	if c := wbsConstraints(ctx, pool, projectID); c != "" {
		projectContext = c + "\n\n" + projectContext
	}

	tracks := []string{track}
	if track == TrackBoth {
		tracks = []string{TrackFull, TrackAI}
	}
	generated := make(map[string][]WBSTask, len(tracks))
	var warnings []string
	var tmu sync.Mutex
	var twg sync.WaitGroup
	for _, tr := range tracks {
		twg.Add(1)
		go func(tr string) {
			defer twg.Done()
			tasks, err := generateTrackTasks(ctx, queue, router, tr, taskGroups, stories, normIdx, projectContext)
			tmu.Lock()
			defer tmu.Unlock()
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("%s: %v", trackLabel(tr), err))
				return
			}
			for i := range tasks {
				tasks[i].GenHash = taskContentHash(tasks[i])
			}
			generated[tr] = tasks
		}(tr)
	}
	twg.Wait()
	sort.Strings(warnings)

	if len(generated) == 0 {
		msg := strings.Join(warnings, "; ")
		slog.Error("GenerateTasks produced no tasks", "track", track, "error", msg)
		return nil, fmt.Errorf("AI failed to generate tasks: %s", msg)
	}

	var merged []WBSTask
	var removed map[string]bool
	if scopedStories != nil {
		merged, removed = replaceScopedTasks(resp.WBSTasks, generated, scopedStories)
	} else {
		merged, removed = replaceTrackTasks(resp.WBSTasks, generated)
	}
	resp.WBSTasks = merged
	resp.WBSRisks = dropRisksOfTasks(resp.WBSRisks, removed)
	pruneWBSRisks(&resp)
	slog.Info("GenerateTasks complete", "track", track,
		"full_tasks", len(generated[TrackFull]), "ai_tasks", len(generated[TrackAI]),
		"total_tasks", len(resp.WBSTasks), "stories_count", len(resp.WBSStories), "warnings", len(warnings))

	// Только WBS-ключи и атомарно (jsonb ||): генерация идёт минутами, и схемы
	// или анализ, сохранённые за это время, не должны откатываться к снимку.
	patch, err := json.Marshal(map[string]any{
		"wbsPhases":  resp.WBSPhases,
		"wbsEpics":   resp.WBSEpics,
		"wbsStories": resp.WBSStories,
		"wbsTasks":   resp.WBSTasks,
		"wbsRisks":   resp.WBSRisks,
	})
	if err != nil {
		slog.Error("marshal generated result", "error", err)
		return nil, fmt.Errorf("serialization error")
	}
	if _, err = pool.Exec(ctx,
		`UPDATE saved_projects SET result = COALESCE(result, '{}'::jsonb) || $1::jsonb, updated_at = NOW() WHERE id = $2`,
		string(patch), projectID); err != nil {
		slog.Error("save generated tasks", "error", err)
		return nil, fmt.Errorf("database error")
	}
	slog.Info("GenerateTasks saved to DB", "projectID", projectID, "task_count", len(resp.WBSTasks))
	snapshotProjectGraph(ctx, pool, projectID, "", "wbs tasks")

	payload := WBSFlatPayload{
		Phases:   resp.WBSPhases,
		Epics:    resp.WBSEpics,
		Stories:  resp.WBSStories,
		Tasks:    resp.WBSTasks,
		Risks:    resp.WBSRisks,
		Warnings: warnings,
	}
	return json.Marshal(payload)
}

func trackLabel(track string) string {
	if track == TrackAI {
		return "AI-разработка"
	}
	return "Полная разработка"
}

type taskGroup struct {
	storiesJSON string
	epicNames   string
}

// generateTrackTasks — задачи одного трека по группам эпиков (параллельно,
// с повторами), добивка историй без задач и оценки по нормированию.
func generateTrackTasks(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, track string, taskGroups []taskGroup, stories []WBSStory, normIdx normIndex, projectContext string) ([]WBSTask, error) {
	normsContext := buildNormsCatalogContext(normIdx)
	purpose := "wbs.tasks"
	if track == TrackAI {
		normsContext = buildNormsCatalogContextAI(normIdx)
		purpose = "wbs.tasks.ai"
	}
	normTitles := normIdx.Titles()

	// Результаты групп — по слотам в порядке групп, а не в порядке завершения
	// горутин: иначе id задач (T-0001…) менялись бы от прогона к прогону.
	groupTasks := make([][]AIGeneratedTask, len(taskGroups))
	var grp sync.WaitGroup
	errs := make(chan error, len(taskGroups))

	for gi, group := range taskGroups {
		grp.Add(1)
		g, gi := group, gi
		go func() {
			defer grp.Done()
			prompt := buildTasksPromptForTrack(track, projectContext, g.storiesJSON, normsContext)
			slog.Info("task group calling AI", "track", track, "epic", g.epicNames, "prompt_chars", len(prompt))
			var resp *ai.CompletionResponse
			var err error
			for retry := 0; retry < 5; retry++ {
				resp, err = callAIWithChunkingPurpose(ctx, queue, router, prompt, purpose)
				if err == nil {
					break
				}
				slog.Warn("task group retry", "track", track, "epic", g.epicNames, "attempt", retry+1, "error", err)
				select {
				case <-ctx.Done():
					errs <- ctx.Err()
					return
				case <-time.After(5 * time.Second):
				}
			}
			if err != nil || resp == nil {
				slog.Warn("task group failed", "track", track, "epic", g.epicNames, "error", err)
				errs <- fmt.Errorf("group %q: %w", g.epicNames, err)
				return
			}
			parsed := parseAITasks(resp.Content)
			if len(parsed) == 0 {
				slog.Warn("task group returned empty, retrying with truncated context", "track", track, "epic", g.epicNames, "resp_preview", truncate(resp.Content, 500))
				var truncated []taskStory
				// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
				_ = json.Unmarshal([]byte(g.storiesJSON), &truncated)
				for i := range truncated {
					runes := []rune(truncated[i].Description)
					if len(runes) > 100 {
						truncated[i].Description = string(runes[:100]) + "..."
					}
				}
				b, _ := json.Marshal(truncated)
				truncPrompt := buildTasksPromptForTrack(track, projectContext, string(b), normsContext)
				resp2, err2 := callAIWithChunkingPurpose(ctx, queue, router, truncPrompt, purpose)
				if err2 == nil && resp2 != nil {
					parsed = parseAITasks(resp2.Content)
					if len(parsed) > 0 {
						slog.Info("task group recovered after truncation", "epic", g.epicNames, "count", len(parsed))
					} else {
						slog.Warn("task group still empty after truncation", "epic", g.epicNames, "resp_preview", truncate(resp2.Content, 500))
					}
				} else {
					slog.Warn("task group truncated retry also failed", "epic", g.epicNames, "error", err2)
				}
				if len(parsed) == 0 {
					slog.Warn("task group still empty", "track", track, "epic", g.epicNames, "error", err2)
					return
				}
			}
			groupTasks[gi] = parsed
			slog.Info("task group complete", "track", track, "epic", g.epicNames, "count", len(parsed))
		}()
	}
	grp.Wait()
	close(errs)
	var allTasks []AIGeneratedTask
	for _, gt := range groupTasks {
		allTasks = append(allTasks, gt...)
	}

	var groupErrs []string
	for e := range errs {
		groupErrs = append(groupErrs, e.Error())
	}
	if len(allTasks) == 0 {
		if len(groupErrs) > 0 {
			return nil, fmt.Errorf("%s", strings.Join(groupErrs, "; "))
		}
		return nil, fmt.Errorf("модель не вернула задач")
	}

	storiesByEpicMap := make(map[string][]WBSStory)
	for _, s := range stories {
		storiesByEpicMap[s.EpicID] = append(storiesByEpicMap[s.EpicID], s)
	}
	prefix := taskIDPrefix(track)

	var wbsTasks []WBSTask
	nextTaskID := 1
	for _, t := range allTasks {
		storyID := t.StoryID
		if storyID == "" || !storyIDExists(stories, storyID) {
			if epicsStories, ok := storiesByEpicMap[t.EpicID]; ok && len(epicsStories) > 0 {
				storyID = closestStory(t, epicsStories)
			} else {
				slog.Warn("generated task has no matching story, skipping", "track", track, "name", t.Name)
				continue
			}
		}
		// id назначает сервер: id от модели могут совпадать между группами
		// и между треками.
		taskID := fmt.Sprintf("%s-%04d", prefix, nextTaskID)
		nextTaskID++

		dailyHours := t.DailyHours
		riskMultiplier := t.RiskMultiplier
		if riskMultiplier <= 0 {
			riskMultiplier = 1
		}
		normID, normTitle := resolveNorm(t.NormID, normTitles)
		wbsTasks = append(wbsTasks, WBSTask{
			ID:                 taskID,
			StoryID:            storyID,
			Name:               t.Name,
			Description:        t.Description,
			EstimatedHours:     t.EstimatedHours,
			RoleName:           t.RoleName,
			DailyHours:         &dailyHours,
			CustomRate:         t.CustomRate,
			RiskMultiplier:     &riskMultiplier,
			AcceptanceCriteria: t.AcceptanceCriteria,
			Constraints:        t.Constraints,
			OrderIndex:         t.OrderIndex,
			NormID:             normID,
			NormTitle:          normTitle,
			NormScale:          float64(t.NormScale),
			EstimateRationale:  string(t.EstimateRationale),
			EstimateDetails:    t.estimateDetails(),
			ArchRefs:           []string(t.ArchRefs),
		})
	}

	minTasks := 2
	if track == TrackAI {
		minTasks = 1
	}
	wbsTasks = ensureTasksPerStoryTrack(ctx, queue, router, stories, wbsTasks, minTasks, normIdx, track)
	return applyTrackEstimates(track, wbsTasks, normIdx), nil
}

func storyIDExists(stories []WBSStory, id string) bool {
	for _, s := range stories {
		if s.ID == id {
			return true
		}
	}
	return false
}

// resolveNorm возвращает валидные normId/normTitle: если ИИ указал id,
// которого нет среди известных нормативов, тег не проставляется.
func resolveNorm(id string, normTitles map[string]string) (string, string) {
	if id == "" {
		return "", ""
	}
	title, ok := normTitles[id]
	if !ok {
		return "", ""
	}
	return id, title
}

// ensureTasksPerStory guarantees every story has at least minTasks tasks.
// Stories that fall short are topped up via a targeted AI call; if the AI
// still fails, placeholder tasks are appended so the WBS stays complete.
func ensureTasksPerStory(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, stories []WBSStory, tasks []WBSTask, minTasks int, normIdx normIndex) []WBSTask {
	return ensureTasksPerStoryTrack(ctx, queue, router, stories, tasks, minTasks, normIdx, TrackFull)
}

// ensureTasksPerStoryTrack добивает истории, где у трека меньше minTasks задач:
// повторный запрос к модели, затем задачи-заглушки (уходят в риски).
func ensureTasksPerStoryTrack(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, stories []WBSStory, tasks []WBSTask, minTasks int, normIdx normIndex, track string) []WBSTask {
	normTitles := normIdx.Titles()
	prefix := taskIDPrefix(track)
	trackField := ""
	if track == TrackAI {
		trackField = TrackAI
	}
	counts := make(map[string]int, len(stories))
	for _, t := range tasks {
		counts[t.StoryID]++
	}

	var missing []taskStory
	for _, s := range stories {
		if counts[s.ID] < minTasks {
			missing = append(missing, toTaskStories([]WBSStory{s})[0])
		}
	}
	if len(missing) == 0 {
		return ensureTaskRoles(tasks)
	}

	missingIDs := make(map[string]bool, len(missing))
	for _, m := range missing {
		missingIDs[m.ID] = true
	}

	usedIDs := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		usedIDs[t.ID] = true
	}
	nextTaskID := len(tasks) + 1
	newID := func() string {
		for {
			id := fmt.Sprintf("%s-%04d", prefix, nextTaskID)
			nextTaskID++
			if !usedIDs[id] {
				usedIDs[id] = true
				return id
			}
		}
	}

	var extra []WBSTask
	normsContext := buildNormsCatalogContext(normIdx)
	if track == TrackAI {
		normsContext = buildNormsCatalogContextAI(normIdx)
	}
	for attempt := 0; attempt < 2 && len(extra) == 0; attempt++ {
		b, _ := json.Marshal(missing)
		prompt := buildTasksPromptForTrack(track, "", string(b), normsContext)
		resp, err := callAIWithChunkingPurpose(ctx, queue, router, prompt, "wbs.tasks")
		if err != nil || resp == nil {
			slog.Warn("ensureTasksPerStory AI call failed", "attempt", attempt+1, "missing", len(missing), "error", err)
			continue
		}
		parsed := parseAITasks(resp.Content)
		if len(parsed) == 0 {
			slog.Warn("ensureTasksPerStory empty response", "attempt", attempt+1)
			continue
		}
		for _, t := range parsed {
			if !missingIDs[t.StoryID] {
				continue
			}
			dailyHours := t.DailyHours
			riskMultiplier := t.RiskMultiplier
			if riskMultiplier <= 0 {
				riskMultiplier = 1
			}
			normID, normTitle := resolveNorm(t.NormID, normTitles)
			extra = append(extra, WBSTask{
				ID:                 newID(),
				Track:              trackField,
				StoryID:            t.StoryID,
				Name:               t.Name,
				Description:        t.Description,
				EstimatedHours:     t.EstimatedHours,
				RoleName:           t.RoleName,
				DailyHours:         &dailyHours,
				CustomRate:         t.CustomRate,
				RiskMultiplier:     &riskMultiplier,
				AcceptanceCriteria: t.AcceptanceCriteria,
				Constraints:        t.Constraints,
				OrderIndex:         len(tasks) + len(extra),
				NormID:             normID,
				NormTitle:          normTitle,
				NormScale:          float64(t.NormScale),
				EstimateRationale:  string(t.EstimateRationale),
				EstimateDetails:    t.estimateDetails(),
				ArchRefs:           []string(t.ArchRefs),
			})
		}
	}
	tasks = append(tasks, extra...)
	for _, t := range extra {
		counts[t.StoryID]++
	}

	// Structural fallback: placeholders so no story is left without tasks
	placeholders := []string{"Разработка базовой функциональности", "Тестирование и подготовка демо"}
	placeholderHours := 4.0
	if track == TrackAI {
		placeholders = []string{"Генерация и ревью функциональности", "Проверка и доводка"}
		placeholderHours = 1
	}
	for _, m := range missing {
		for counts[m.ID] < minTasks {
			tasks = append(tasks, WBSTask{
				ID:             newID(),
				Track:          trackField,
				StoryID:        m.ID,
				Name:           placeholders[counts[m.ID]%len(placeholders)] + ": " + m.Name,
				EstimatedHours: placeholderHours,
				OrderIndex:     len(tasks),
				// Заглушка без норматива: уйдёт в риски на подтверждение.
				EstimateRationale: fmt.Sprintf("Задача-заглушка: модель не вернула задачи для этой истории, оценка условная (%s ч). Требует подтверждения во вкладке «Риски».", formatScale(placeholderHours)),
			})
			counts[m.ID]++
		}
	}
	// ТЗ п.1: placeholder-задачи тоже получают роль (эвристика по названию).
	return ensureTaskRoles(tasks)
}

// closestStory — история эпика, ближайшая к задаче без валидного storyId
// (основы слов названия и описания; при равенстве — первая по порядку).
// Раньше такие задачи раскладывались по историям по кругу.
func closestStory(t AIGeneratedTask, stories []WBSStory) string {
	ts := calibStems(t.Name + " " + t.Description)
	best, bestSim := stories[0].ID, -1.0
	for _, s := range stories {
		if sim := similarity(ts, calibStems(s.Name+" "+s.Description)); sim > bestSim {
			best, bestSim = s.ID, sim
		}
	}
	return best
}
