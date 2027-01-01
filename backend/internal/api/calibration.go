package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/jobs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Калибровка Hermes (ADR-031): пользователь выбирает проект и загружает
// утверждённую оценку «Доли» (CSV). ArcSpace сравнивает её с WBS проекта
// (calibration_compare.go), Hermes по навыку arcspace-wbs-calibration разбирает
// расхождения и сдаёт через MCP (submit_calibration_report) отчёт и предложения
// к руководству по оценке — их принимает или отклоняет человек (ADR-032).

// ProposalStats — решения по предложениям прогона.
type ProposalStats struct {
	Pending  int `json:"pending"`
	Accepted int `json:"accepted"`
	Rejected int `json:"rejected"`
}

// CalibrationRun — прогон калибровки.
type CalibrationRun struct {
	ID                string                `json:"id"`
	ProjectID         string                `json:"projectId"`
	ProjectTitle      string                `json:"projectTitle,omitempty"`
	Author            string                `json:"author"`
	FileName          string                `json:"fileName"`
	ExpertProjectName string                `json:"expertProjectName"`
	Track             string                `json:"track"`
	Expert            []ExpertTask          `json:"expert,omitempty"`
	Comparison        *CalibComparison      `json:"comparison,omitempty"`
	Status            string                `json:"status"`
	JobID             string                `json:"jobId,omitempty"`
	Report            string                `json:"report,omitempty"`
	Proposals         []CalibrationProposal `json:"proposals,omitempty"`
	ProposalStats     ProposalStats         `json:"proposalStats"`
	Usage             *HermesUsage          `json:"usage,omitempty"`
	Error             string                `json:"error,omitempty"`
	CreatedAt         time.Time             `json:"createdAt"`
	UpdatedAt         time.Time             `json:"updatedAt"`
}

const (
	calibStatusCompared  = "compared"
	calibStatusAnalyzing = "analyzing"
	calibStatusDone      = "done"
	calibStatusFailed    = "failed"
)

// CalibrationHandler — /api/calibration/runs[/{id}[/analyze]] и
// /api/calibration/proposals/{id}/accept|reject.
type CalibrationHandler struct {
	Pool *pgxpool.Pool
	Jobs *jobs.Manager
}

func (h *CalibrationHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if rest, ok := strings.CutPrefix(r.URL.Path, "/api/calibration/proposals/"); ok {
		parts := strings.Split(strings.Trim(rest, "/"), "/")
		if len(parts) == 2 && isUUID(parts[0]) && (parts[1] == "accept" || parts[1] == "reject") && r.Method == http.MethodPost {
			h.decideProposal(w, r, parts[0], parts[1])
			return
		}
		JSONError(w, "not found", http.StatusNotFound)
		return
	}
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/calibration/runs"), "/")
	parts := strings.Split(path, "/")
	switch {
	case path == "" && r.Method == http.MethodGet:
		h.list(w, r)
	case path == "" && r.Method == http.MethodPost:
		h.create(w, r)
	case len(parts) == 1 && isUUID(parts[0]) && r.Method == http.MethodGet:
		h.get(w, r, parts[0])
	case len(parts) == 2 && isUUID(parts[0]) && parts[1] == "analyze" && r.Method == http.MethodPost:
		h.analyze(w, r, parts[0])
	default:
		JSONError(w, "not found", http.StatusNotFound)
	}
}

// create — multipart: projectId, track (full|ai), file (CSV «Доли»).
func (h *CalibrationHandler) create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		JSONError(w, "ожидается multipart с CSV-файлом", http.StatusBadRequest)
		return
	}
	projectID := strings.TrimSpace(r.FormValue("projectId"))
	if !isUUID(projectID) {
		JSONError(w, "projectId required", http.StatusBadRequest)
		return
	}
	track := TrackFull
	if strings.TrimSpace(r.FormValue("track")) == TrackAI {
		track = TrackAI
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		JSONError(w, "file required", http.StatusBadRequest)
		return
	}
	defer file.Close()
	expert, expertProject, err := parseDolyaCSV(file)
	if err != nil {
		JSONError(w, err.Error(), http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	resp, err := loadProjectResult(ctx, h.Pool, projectID)
	if err != nil {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	if len(tasksOfTrack(resp.WBSTasks, track)) == 0 {
		JSONError(w, "у проекта нет задач этого набора — сначала сгенерируйте WBS", http.StatusBadRequest)
		return
	}
	cmp := compareWithExpert(resp, track, expert)
	st, err := loadMLDelivery(ctx, h.Pool, projectID)
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	cmp.MLDelivery = mlCalibrationSnapshot(st)
	expertJSON, _ := json.Marshal(expert)
	cmpJSON, _ := json.Marshal(cmp)
	var id string
	if err := h.Pool.QueryRow(ctx,
		`INSERT INTO calibration_runs (project_id, author, file_name, expert_project_name, track, expert, comparison)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		projectID, auth.ContextEmail(r.Context()), truncate(header.Filename, 255), truncate(expertProject, 255), track,
		string(expertJSON), string(cmpJSON)).Scan(&id); err != nil {
		slog.Error("calibration insert", "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	// Hermes анализирует сразу, если у автора подключён рантайм; иначе — только сравнение.
	if rt, _ := loadRuntime(r.Context(), h.Pool, auth.ContextEmail(r.Context())); rt != nil && HermesRuntimesEnabled() && h.Jobs != nil {
		if err := h.enqueueAnalysis(r, id, projectID); err != nil {
			slog.Warn("calibration enqueue", "run", id, "error", err)
		}
	}
	h.get(w, r, id)
}

func (h *CalibrationHandler) enqueueAnalysis(r *http.Request, runID, projectID string) error {
	payload, _ := json.Marshal(map[string]string{"runId": runID, "projectId": projectID})
	job, err := h.Jobs.Enqueue(r.Context(), jobs.JobHermesCalibrate, auth.ContextEmail(r.Context()), "", payload)
	if err != nil {
		return err
	}
	_, err = h.Pool.Exec(r.Context(),
		`UPDATE calibration_runs SET status=$1, job_id=$2, error='', updated_at=NOW() WHERE id=$3`,
		calibStatusAnalyzing, job.ID, runID)
	return err
}

func (h *CalibrationHandler) analyze(w http.ResponseWriter, r *http.Request, id string) {
	if !HermesConfigFromEnv().Enabled() || h.Jobs == nil {
		JSONError(w, "Hermes не настроен на сервере", http.StatusServiceUnavailable)
		return
	}
	if _, _, err := runtimeTarget(r.Context(), h.Pool, auth.ContextEmail(r.Context())); err != nil {
		writeRuntimeRequired(w, err)
		return
	}
	run, err := loadCalibrationRun(r.Context(), h.Pool, id, false)
	if err != nil {
		JSONError(w, "run not found", http.StatusNotFound)
		return
	}
	if run.Status == calibStatusAnalyzing {
		JSONError(w, "анализ уже идёт", http.StatusConflict)
		return
	}
	if err := h.enqueueAnalysis(r, id, run.ProjectID); err != nil {
		JSONError(w, "failed to create job", http.StatusServiceUnavailable)
		return
	}
	h.get(w, r, id)
}

func (h *CalibrationHandler) get(w http.ResponseWriter, r *http.Request, id string) {
	run, err := loadCalibrationRun(r.Context(), h.Pool, id, true)
	if err != nil {
		JSONError(w, "run not found", http.StatusNotFound)
		return
	}
	if run.Proposals, err = runProposals(r.Context(), h.Pool, id); err != nil {
		slog.Error("calibration proposals", "run", id, "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(run)
}

// list — прогоны проекта (projectId) или все последние, без тяжёлых полей.
func (h *CalibrationHandler) list(w http.ResponseWriter, r *http.Request) {
	projectID := strings.TrimSpace(r.URL.Query().Get("projectId"))
	rows, err := h.Pool.Query(r.Context(),
		`SELECT c.id, c.project_id, COALESCE(p.title, ''), c.author, c.file_name, c.expert_project_name, c.track,
		        c.comparison->'metrics', c.comparison->'mlDelivery', c.status, c.job_id, c.error, c.created_at, c.updated_at,
		        (SELECT count(*) FILTER (WHERE status='pending') FROM calibration_proposals WHERE run_id=c.id),
		        (SELECT count(*) FILTER (WHERE status='accepted') FROM calibration_proposals WHERE run_id=c.id),
		        (SELECT count(*) FILTER (WHERE status='rejected') FROM calibration_proposals WHERE run_id=c.id)
		 FROM calibration_runs c LEFT JOIN saved_projects p ON p.id::text = c.project_id
		 WHERE ($1 = '' OR c.project_id = $1)
		 ORDER BY c.created_at DESC LIMIT 100`, projectID)
	if err != nil {
		slog.Error("calibration list", "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	out := []CalibrationRun{}
	for rows.Next() {
		var run CalibrationRun
		var metrics []byte
		var ml []byte
		ps := &run.ProposalStats
		if err := rows.Scan(&run.ID, &run.ProjectID, &run.ProjectTitle, &run.Author, &run.FileName, &run.ExpertProjectName,
			&run.Track, &metrics, &ml, &run.Status, &run.JobID, &run.Error, &run.CreatedAt, &run.UpdatedAt,
			&ps.Pending, &ps.Accepted, &ps.Rejected); err != nil {
			continue
		}
		var m CalibMetrics
		if json.Unmarshal(metrics, &m) == nil {
			run.Comparison = &CalibComparison{Track: run.Track, Metrics: m}
			// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
			_ = json.Unmarshal(ml, &run.Comparison.MLDelivery)
		}
		out = append(out, run)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

func loadCalibrationRun(ctx context.Context, pool *pgxpool.Pool, id string, full bool) (*CalibrationRun, error) {
	var run CalibrationRun
	var expert, comparison, usage []byte
	ps := &run.ProposalStats
	err := pool.QueryRow(ctx,
		`SELECT c.id, c.project_id, COALESCE(p.title, ''), c.author, c.file_name, c.expert_project_name, c.track,
		        c.expert, c.comparison, c.status, c.job_id, c.report, c.error, c.created_at, c.updated_at, c.usage,
		        (SELECT count(*) FILTER (WHERE status='pending') FROM calibration_proposals WHERE run_id=c.id),
		        (SELECT count(*) FILTER (WHERE status='accepted') FROM calibration_proposals WHERE run_id=c.id),
		        (SELECT count(*) FILTER (WHERE status='rejected') FROM calibration_proposals WHERE run_id=c.id)
		 FROM calibration_runs c LEFT JOIN saved_projects p ON p.id::text = c.project_id WHERE c.id = $1`, id).
		Scan(&run.ID, &run.ProjectID, &run.ProjectTitle, &run.Author, &run.FileName, &run.ExpertProjectName, &run.Track,
			&expert, &comparison, &run.Status, &run.JobID, &run.Report, &run.Error, &run.CreatedAt, &run.UpdatedAt, &usage,
			&ps.Pending, &ps.Accepted, &ps.Rejected)
	if err != nil {
		return nil, err
	}
	if full {
		// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
		_ = json.Unmarshal(expert, &run.Expert)
	}
	var cmp CalibComparison
	if json.Unmarshal(comparison, &cmp) == nil {
		run.Comparison = &cmp
	}
	var u HermesUsage
	if json.Unmarshal(usage, &u) == nil && !u.Empty() {
		run.Usage = &u
	}
	return &run, nil
}

func loadProjectResult(ctx context.Context, pool *pgxpool.Pool, projectID string) (*AnalysisResponse, error) {
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT result FROM saved_projects WHERE id=$1`, projectID).Scan(&raw); err != nil {
		return nil, err
	}
	var resp AnalysisResponse
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &resp); err != nil {
			return nil, err
		}
	}
	return &resp, nil
}

// ─── Задача очереди hermes_calibrate ─────────────────────────────────────────

const hermesCalibrationSkill = "arcspace-wbs-calibration"

func hermesCalibrationPrompt(jobID, projectTitle string) (input, instructions string) {
	instructions = "Ты — агент оценки проектов ArcSpace и учишься на экспертных оценках. Используй навык " + hermesCalibrationSkill +
		" (загрузи через skill_view). Работай только через инструменты MCP-сервера arcspace и навыки. " +
		"Навыки не меняй — изменения руководства по оценке только предлагай через submit_calibration_report. " +
		"Прогон считается выполненным только после успешного вызова submit_calibration_report."
	input = fmt.Sprintf("Разбери, чем WBS ArcSpace проекта «%s» отличается от утверждённой экспертами оценки из «Доли», "+
		"и предложи изменения руководства по оценке, чтобы следующие оценки были ближе к экспертным.\n"+
		"job_id: %s\n"+
		"Начни с mcp_arcspace_get_calibration_task(job_id), сообщай о ходе через mcp_arcspace_report_progress, "+
		"сдай отчёт через mcp_arcspace_submit_calibration_report.", strings.TrimSpace(projectTitle), jobID)
	return input, instructions
}

func (s *JobProcessorSet) hermesCalibrateProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	var payload struct {
		RunID     string `json:"runId"`
		ProjectID string `json:"projectId"`
	}
	if err := json.Unmarshal(job.Payload, &payload); err != nil || payload.RunID == "" {
		return nil, "", fmt.Errorf("runId required")
	}
	fail := func(err error) ([]byte, string, error) {
		bg, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, uerr := s.Pool.Exec(bg, `UPDATE calibration_runs SET status=$1, error=$2, updated_at=NOW() WHERE id=$3 AND job_id=$4`,
			calibStatusFailed, truncate(err.Error(), 1000), payload.RunID, job.ID); uerr != nil {
			slog.Error("calibration: mark run failed", "run", payload.RunID, "error", uerr)
		}
		return nil, "", err
	}
	cfg, _, err := runtimeTarget(ctx, s.Pool, job.Author)
	if err != nil {
		return fail(err)
	}
	run, err := loadCalibrationRun(ctx, s.Pool, payload.RunID, false)
	if err != nil {
		return fail(fmt.Errorf("прогон калибровки не найден"))
	}
	input, instructions := hermesCalibrationPrompt(job.ID, run.ProjectTitle)
	output, usage, err := runHermes(ctx, cfg, job.ID, "arcspace-calib-", input, instructions, emit)
	if !usage.Empty() {
		raw, _ := json.Marshal(usage)
		if _, uerr := s.Pool.Exec(ctx, `UPDATE calibration_runs SET usage=$1 WHERE id=$2 AND job_id=$3`, string(raw), payload.RunID, job.ID); uerr != nil {
			slog.Warn("calibration usage save", "run", payload.RunID, "error", uerr)
		}
	}
	if err != nil {
		return fail(err)
	}
	done, err := loadCalibrationRun(ctx, s.Pool, payload.RunID, false)
	if err != nil || done.Status != calibStatusDone || done.JobID != job.ID {
		return fail(fmt.Errorf("Hermes завершил работу, но не сдал отчёт (submit_calibration_report): %s", truncate(strings.TrimSpace(output), 400)))
	}
	out, _ := json.Marshal(map[string]any{"runId": done.ID, "proposals": done.ProposalStats.Pending})
	return out, run.ProjectID, nil
}

// ─── MCP-инструменты калибровки ──────────────────────────────────────────────

func (m *ArcspaceMCP) addCalibrationTools(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "get_calibration_task", Description: "Задание калибровки: проект, WBS ArcSpace и утверждённая экспертная оценка «Доли» по историям, сопоставление задач, метрики, текущее руководство по оценке и прошлые предложения. Вызывай первым."}, m.getCalibrationTask)
	mcp.AddTool(s, &mcp.Tool{Name: "submit_calibration_report", Description: "Сдать отчёт калибровки и предложения к руководству по оценке (add / update / remove правил). Руководство меняется, только когда человек примет предложение."}, m.submitCalibrationReport)
}

// calibrationJob — running-задача hermes_calibrate и её прогон.
func (m *ArcspaceMCP) calibrationJob(ctx context.Context, jobID string) (*jobs.Job, *CalibrationRun, error) {
	job, _, err := m.activeJob(ctx, jobID, jobs.JobHermesCalibrate)
	if err != nil {
		return nil, nil, err
	}
	var payload struct {
		RunID string `json:"runId"`
	}
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(job.Payload, &payload)
	run, err := loadCalibrationRun(ctx, m.Pool, payload.RunID, true)
	if err != nil {
		return nil, nil, fmt.Errorf("прогон калибровки не найден")
	}
	return job, run, nil
}

type calibStoryView struct {
	Epic        string   `json:"epic"`
	Story       string   `json:"story"`
	ArcTasks    []string `json:"arcTasks" jsonschema:"задачи ArcSpace: название — часы ч, роль[, норматив]"`
	ExpertTasks []string `json:"expertTasks" jsonschema:"задачи экспертов: название — часы ч, роль"`
}

type calibTaskInfo struct {
	JobID           string           `json:"job_id"`
	ProjectID       string           `json:"project_id"`
	ProjectName     string           `json:"project_name"`
	Track           string           `json:"track" jsonschema:"набор ArcSpace, с которым сравнивали: full — полная разработка, ai — AI-разработка"`
	PRDChars        int              `json:"prd_chars" jsonschema:"длина PRD; текст — get_prd(job_id, offset)"`
	Metrics         CalibMetrics     `json:"metrics"`
	ByEpic          []CalibGroupStat `json:"by_epic"`
	ByRole          []CalibGroupStat `json:"by_role"`
	Pairs           []CalibPair      `json:"pairs" jsonschema:"сопоставленные задачи (до 150)"`
	Added           []CalibTaskRef   `json:"added_by_experts" jsonschema:"работы, которые эксперты добавили (до 150)"`
	Removed         []CalibTaskRef   `json:"removed_by_experts" jsonschema:"работы ArcSpace, которых нет у экспертов (до 150)"`
	Stories         []calibStoryView `json:"stories_side_by_side" jsonschema:"истории экспертов рядом с задачами ArcSpace (до 60)"`
	GuideVersion    int              `json:"guide_version" jsonschema:"текущая версия руководства по оценке"`
	GuideRules      []GuideRule      `json:"guide_rules" jsonschema:"правила текущего руководства: на них ссылаются update/remove по id"`
	WBSGuideVersion int              `json:"wbs_guide_version,omitempty" jsonschema:"версия руководства, по которой сгенерирована эта WBS (0 — неизвестно)"`
	PastProposals   []string         `json:"past_proposals" jsonschema:"решения по прошлым предложениям (других прогонов): не повторяй отклонённое без новых доводов, не дублируй ожидающее"`
	GenerationNotes string           `json:"generation_notes,omitempty" jsonschema:"заметки агента при генерации этой WBS"`
}

func capList[T any](xs []T, n int) []T {
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}

func (m *ArcspaceMCP) getCalibrationTask(ctx context.Context, _ *mcp.CallToolRequest, in jobArg) (*mcp.CallToolResult, calibTaskInfo, error) {
	job, run, err := m.calibrationJob(ctx, in.JobID)
	if err != nil {
		return nil, calibTaskInfo{}, err
	}
	var prdChars int
	// осознанно игнорируем: размер PRD — информационное поле отчёта;
	// при ошибке останется 0.
	// осознанно игнорируем: ошибка не влияет на результат операции.
	_ = m.Pool.QueryRow(ctx, `SELECT char_length(COALESCE(requirements, '')) FROM saved_projects WHERE id=$1`, run.ProjectID).Scan(&prdChars)
	resp, err := loadProjectResult(ctx, m.Pool, run.ProjectID)
	if err != nil {
		return nil, calibTaskInfo{}, fmt.Errorf("проект не найден")
	}
	info := calibTaskInfo{JobID: job.ID, ProjectID: run.ProjectID, ProjectName: run.ProjectTitle, Track: run.Track, PRDChars: prdChars}
	if c := run.Comparison; c != nil {
		info.Metrics, info.ByEpic, info.ByRole = c.Metrics, c.ByEpic, c.ByRole
		info.Pairs, info.Added, info.Removed = capList(c.Pairs, 150), capList(c.Added, 150), capList(c.Removed, 150)
	}
	if resp.WBSGeneration != nil {
		info.GenerationNotes = resp.WBSGeneration.Notes
		info.WBSGuideVersion = resp.WBSGeneration.GuideVersion
	}
	info.Stories = sideBySide(resp, run.Track, run.Expert, 60)

	guide, err := currentGuide(ctx, m.Pool)
	if err != nil {
		return nil, calibTaskInfo{}, fmt.Errorf("руководство по оценке недоступно")
	}
	info.GuideVersion, info.GuideRules = guide.Version, guide.Rules
	info.PastProposals = pastProposals(ctx, m.Pool, run.ID)
	return nil, info, nil
}

// sideBySide — истории экспертов рядом с задачами ArcSpace той же истории
// (по названию), чтобы агент видел разницу декомпозиции целиком.
func sideBySide(resp *AnalysisResponse, track string, expert []ExpertTask, limit int) []calibStoryView {
	epicName := map[string]string{}
	for _, e := range resp.WBSEpics {
		epicName[e.ID] = e.Name
	}
	arcByStory := map[string][]string{}
	arcStoryNames := map[string]string{}
	for _, s := range resp.WBSStories {
		arcStoryNames[s.ID] = s.Name
	}
	for _, t := range resp.WBSTasks {
		if taskTrack(t) != track {
			continue
		}
		line := fmt.Sprintf("%s — %s ч, %s", t.Name, formatScale(t.EstimatedHours), t.RoleName)
		if t.NormID != "" {
			line += ", " + t.NormID
		}
		arcByStory[arcStoryNames[t.StoryID]] = append(arcByStory[arcStoryNames[t.StoryID]], line)
	}
	var out []calibStoryView
	idx := map[string]int{}
	for _, t := range expert {
		key := t.Epic + "\x00" + t.Story
		i, ok := idx[key]
		if !ok {
			if len(out) >= limit {
				continue
			}
			view := calibStoryView{Epic: t.Epic, Story: t.Story}
			best, bestSim := "", 0.0
			for name := range arcByStory {
				if sim := similarity(calibStems(name), calibStems(t.Story)); sim > bestSim {
					best, bestSim = name, sim
				}
			}
			if bestSim >= storyMatchThreshold {
				view.ArcTasks = arcByStory[best]
			}
			out = append(out, view)
			i = len(out) - 1
			idx[key] = i
		}
		out[i].ExpertTasks = append(out[i].ExpertTasks, fmt.Sprintf("%s — %s ч, %s", t.Task, formatScale(t.Hours), t.Role))
	}
	return out
}

// pastProposals — решения по предложениям других прогонов (последние 40).
func pastProposals(ctx context.Context, pool *pgxpool.Pool, runID string) []string {
	out := []string{}
	rows, err := pool.Query(ctx,
		`SELECT action, rule_id, text, status, decision_note FROM calibration_proposals
		 WHERE run_id <> $1 ORDER BY created_at DESC LIMIT 40`, runID)
	if err != nil {
		return out
	}
	defer rows.Close()
	label := map[string]string{ProposalPending: "ожидает решения", ProposalAccepted: "принято", ProposalRejected: "отклонено"}
	for rows.Next() {
		var action, ruleID, text, status, note string
		if rows.Scan(&action, &ruleID, &text, &status, &note) != nil {
			continue
		}
		line := fmt.Sprintf("[%s] %s %s: %s", label[status], action, ruleID, truncate(text, 300))
		if note != "" {
			line += " — причина: " + truncate(note, 200)
		}
		out = append(out, line)
	}
	return out
}

type calibReportArg struct {
	JobID     string             `json:"job_id"`
	Report    string             `json:"report" jsonschema:"отчёт для команды в markdown: итоги, главные расхождения, причины, что предложено в руководство, что руководством не исправить"`
	Proposals []GuideProposalArg `json:"proposals" jsonschema:"предложения к руководству по оценке (до 20); пусто — менять нечего"`
}

func (m *ArcspaceMCP) submitCalibrationReport(ctx context.Context, _ *mcp.CallToolRequest, in calibReportArg) (*mcp.CallToolResult, okResult, error) {
	job, run, err := m.calibrationJob(ctx, in.JobID)
	if err != nil {
		return nil, okResult{}, err
	}
	report := strings.TrimSpace(in.Report)
	if len([]rune(report)) < 200 {
		return nil, okResult{}, fmt.Errorf("отчёт слишком короткий — нужны итоги, расхождения, причины и предложения")
	}
	var invalid []string
	err = withGuideLock(ctx, m.Pool, func(tx pgx.Tx, guide *GuideVersion) error {
		if invalid = validateProposals(guide.Guide, in.Proposals); len(invalid) > 0 {
			return errSameVersion
		}
		tag, err := tx.Exec(ctx,
			`UPDATE calibration_runs SET status=$1, report=$2, error='', updated_at=NOW() WHERE id=$3 AND job_id=$4`,
			calibStatusDone, truncate(report, 60000), run.ID, job.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("прогон не найден")
		}
		return replaceRunProposals(ctx, tx, run.ID, guide, in.Proposals)
	})
	if len(invalid) > 0 {
		return nil, okResult{}, fmt.Errorf("отчёт не принят, исправь и сдай снова (%d):\n- %s", len(invalid), strings.Join(invalid, "\n- "))
	}
	if err != nil {
		slog.Error("calibration report save", "run", run.ID, "error", err)
		return nil, okResult{}, fmt.Errorf("не удалось сохранить отчёт")
	}
	if err := m.Jobs.Publish(ctx, job.ID, "progress", map[string]any{"message": fmt.Sprintf("Отчёт принят: предложений %d — ждут решения в ArcSpace", len(in.Proposals)), "source": "arcspace"}); err != nil {
		slog.Warn("calibration: publish progress", "job", job.ID, "error", err)
	}
	return nil, okResult{OK: true}, nil
}
