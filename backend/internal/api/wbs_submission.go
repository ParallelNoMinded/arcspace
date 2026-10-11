package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Сдача WBS внешним генератором (Hermes, ADR-030). ArcSpace — единая точка
// приёма: проверяет структуру, роли и нормативы, сам назначает id и считает
// часы по нормативам (те же правила, что у встроенной генерации, ADR-027/029),
// и только потом сохраняет. Ошибки возвращаются с путём до поля, чтобы агент
// исправил их и сдал заново.

// WBSSubmission — WBS проекта целиком: фазы → эпики → истории → задачи обоих
// наборов (полная и AI-разработка).
type WBSSubmission struct {
	Phases []SubmissionPhase `json:"phases" jsonschema:"фазы проекта в порядке выполнения"`
	Notes  string            `json:"notes,omitempty" jsonschema:"необязательно: допущения и вопросы к PRD, которые важны для оценки"`
}

type SubmissionPhase struct {
	Name        string           `json:"name" jsonschema:"название фазы (из PRD, если в нём есть фазы)"`
	Description string           `json:"description,omitempty"`
	Epics       []SubmissionEpic `json:"epics" jsonschema:"эпики фазы"`
}

type SubmissionEpic struct {
	Name          string            `json:"name"`
	Description   string            `json:"description,omitempty"`
	BusinessValue string            `json:"businessValue,omitempty"`
	Assumptions   string            `json:"assumptions,omitempty"`
	Stories       []SubmissionStory `json:"stories" jsonschema:"user stories эпика"`
}

type SubmissionStory struct {
	Name               string           `json:"name"`
	Description        string           `json:"description,omitempty"`
	AcceptanceCriteria string           `json:"acceptanceCriteria,omitempty"`
	Constraints        string           `json:"constraints,omitempty"`
	Tasks              []SubmissionTask `json:"tasks" jsonschema:"задачи обоих наборов: track=full (полная разработка) и track=ai (AI-разработка); у истории должны быть задачи каждого набора"`
}

type SubmissionTask struct {
	Track               string         `json:"track" jsonschema:"набор задачи: full — полная разработка, ai — AI-разработка (вайбкодинг)"`
	Name                string         `json:"name" jsonschema:"что конкретно сделать (не короче 10 символов)"`
	Description         string         `json:"description,omitempty"`
	RoleName            string         `json:"roleName" jsonschema:"роль исполнителя из списка ролей (get_wbs_task.roles)"`
	NormID              string         `json:"normId,omitempty" jsonschema:"id норматива из каталога (search_norms); пусто — норматива нет, задача уйдёт в риски"`
	NormScale           float64        `json:"normScale,omitempty" jsonschema:"коэффициент масштаба норматива (calc_norm_hours покажет допустимые)"`
	EstimatedHours      float64        `json:"estimatedHours" jsonschema:"часы задачи в её наборе; при нормативе ArcSpace пересчитает их как норматив × коэффициент"`
	AcceptanceCriteria  string         `json:"acceptanceCriteria,omitempty"`
	Constraints         string         `json:"constraints,omitempty"`
	EstimateRationale   string         `json:"estimateRationale" jsonschema:"обоснование часов: чем определяется объём, норматив и коэффициент"`
	EstimateBreakdown   []EstimateItem `json:"estimateBreakdown,omitempty" jsonschema:"декомпозиция часов на работы; сумма = estimatedHours"`
	EstimateDrivers     []string       `json:"estimateDrivers,omitempty" jsonschema:"факторы '+ …' / '− …' относительно норматива"`
	EstimateAssumptions string         `json:"estimateAssumptions,omitempty" jsonschema:"что включено и что не включено"`
	AIRationale         string         `json:"aiRationale,omitempty" jsonschema:"что ускоряет AI-разработка и что остаётся ручным"`
	EstimateConfidence  string         `json:"estimateConfidence,omitempty" jsonschema:"high | medium | low"`
}

const (
	maxSubmissionTasks = 3000
	maxTaskHours       = 200
)

// SubmissionSummary — итог приёма: что сохранено.
type SubmissionSummary struct {
	Phases       int      `json:"phases"`
	Epics        int      `json:"epics"`
	Stories      int      `json:"stories"`
	FullTasks    int      `json:"fullTasks"`
	AITasks      int      `json:"aiTasks"`
	FullHours    float64  `json:"fullHours"`
	AIHours      float64  `json:"aiHours"`
	PendingTasks int      `json:"pendingTasks" jsonschema:"задачи без норматива — уйдут в риски и не войдут в итоги до решения"`
	Warnings     []string `json:"warnings,omitempty"`
	// Consistency — проверка консистентности сданной WBS (только в ответе submit_wbs).
	Consistency *WBSConsistency `json:"consistency,omitempty" jsonschema:"скор и замечания к WBS; при замечаниях к WBS можно исправить и сдать снова"`
}

// validateSubmission — ошибки структуры и полей с путём до места.
func validateSubmission(sub *WBSSubmission, idx normIndex) []string {
	var errs []string
	add := func(path, format string, args ...any) {
		if len(errs) < 60 {
			errs = append(errs, path+": "+fmt.Sprintf(format, args...))
		}
	}
	if len(sub.Phases) == 0 {
		add("phases", "нужна хотя бы одна фаза")
	}
	total := 0
	for pi, p := range sub.Phases {
		pp := fmt.Sprintf("phases[%d]", pi)
		if strings.TrimSpace(p.Name) == "" {
			add(pp+".name", "пустое название")
		}
		if len(p.Epics) == 0 {
			add(pp+".epics", "у фазы нет эпиков")
		}
		for ei, e := range p.Epics {
			ep := fmt.Sprintf("%s.epics[%d]", pp, ei)
			if strings.TrimSpace(e.Name) == "" {
				add(ep+".name", "пустое название")
			}
			if len(e.Stories) == 0 {
				add(ep+".stories", "у эпика нет историй")
			}
			for si, s := range e.Stories {
				sp := fmt.Sprintf("%s.stories[%d]", ep, si)
				if strings.TrimSpace(s.Name) == "" {
					add(sp+".name", "пустое название")
				}
				byTrack := map[string]int{}
				for ti, t := range s.Tasks {
					total++
					tp := fmt.Sprintf("%s.tasks[%d]", sp, ti)
					track := submissionTrack(t.Track)
					if track == "" {
						add(tp+".track", "%q — допустимо full или ai", t.Track)
					} else {
						byTrack[track]++
					}
					if len([]rune(strings.TrimSpace(t.Name))) < 10 {
						add(tp+".name", "название короче 10 символов — опишите, что сделать")
					}
					if !isCanonicalRole(t.RoleName) {
						add(tp+".roleName", "%q — не из списка ролей: %s", t.RoleName, strings.Join(canonicalRoleNames, ", "))
					}
					normID := strings.TrimSpace(t.NormID)
					if normID != "" && len(idx) > 0 {
						if _, ok := idx[normID]; !ok {
							add(tp+".normId", "%q нет в каталоге — найдите норматив через search_norms или оставьте пустым", normID)
						}
					}
					if normID == "" || len(idx) == 0 {
						if !(t.EstimatedHours > 0) || math.IsNaN(t.EstimatedHours) || t.EstimatedHours > maxTaskHours {
							add(tp+".estimatedHours", "%v — без норматива нужны часы от 0.5 до %d", t.EstimatedHours, maxTaskHours)
						}
					}
					if strings.TrimSpace(t.EstimateRationale) == "" {
						add(tp+".estimateRationale", "нужно обоснование часов")
					}
					switch t.EstimateConfidence {
					case "", "high", "medium", "low":
					default:
						add(tp+".estimateConfidence", "%q — допустимо high, medium, low", t.EstimateConfidence)
					}
				}
				if byTrack[TrackFull] == 0 {
					add(sp+".tasks", "нет задач полной разработки (track=full)")
				}
				if byTrack[TrackAI] == 0 {
					add(sp+".tasks", "нет задач AI-разработки (track=ai)")
				}
			}
		}
	}
	if total > maxSubmissionTasks {
		add("phases", "слишком много задач: %d (максимум %d)", total, maxSubmissionTasks)
	}
	return errs
}

func submissionTrack(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "full", "":
		return TrackFull
	case "ai":
		return TrackAI
	}
	return ""
}

func isCanonicalRole(name string) bool {
	n := normalizeTaskRole(name)
	for _, c := range canonicalRoleNames {
		if n == c {
			return true
		}
	}
	return false
}

// buildSubmissionWBS — плоская WBS из принятой сдачи: id назначает ArcSpace,
// часы по нормативам — applyTrackEstimates.
func buildSubmissionWBS(sub *WBSSubmission, projectID string, idx normIndex) (WBSFlatPayload, SubmissionSummary) {
	var out WBSFlatPayload
	var sum SubmissionSummary
	if len(idx) == 0 {
		sum.Warnings = append(sum.Warnings, "каталог нормативов недоступен — normId проигнорированы, все задачи ушли в риски")
	}
	trackTasks := map[string][]WBSTask{}
	next := map[string]int{}
	newTaskID := func(track string) string {
		next[track]++
		return fmt.Sprintf("%s-%04d", taskIDPrefix(track), next[track])
	}
	storyN, epicN := 0, 0
	for pi, p := range sub.Phases {
		phaseID := fmt.Sprintf("PHASE-%03d", pi+1)
		out.Phases = append(out.Phases, WBSPhase{ID: phaseID, ProjectID: projectID, Name: strings.TrimSpace(p.Name), Description: p.Description, OrderIndex: pi})
		for ei, e := range p.Epics {
			epicN++
			epicID := fmt.Sprintf("EPIC-%03d", epicN)
			out.Epics = append(out.Epics, WBSEpic{ID: epicID, PhaseID: phaseID, Name: strings.TrimSpace(e.Name), Description: e.Description, BusinessValue: e.BusinessValue, Assumptions: e.Assumptions, OrderIndex: ei})
			for si, s := range e.Stories {
				storyN++
				storyID := fmt.Sprintf("US-%03d", storyN)
				out.Stories = append(out.Stories, WBSStory{ID: storyID, EpicID: epicID, Name: strings.TrimSpace(s.Name), Description: s.Description, AcceptanceCriteria: s.AcceptanceCriteria, Constraints: s.Constraints, OrderIndex: si})
				order := map[string]int{}
				for _, t := range s.Tasks {
					track := submissionTrack(t.Track)
					normID := strings.TrimSpace(t.NormID)
					if len(idx) == 0 {
						normID = ""
					}
					one := 1.0
					wt := WBSTask{
						ID:                 newTaskID(track),
						StoryID:            storyID,
						Name:               strings.TrimSpace(t.Name),
						Description:        t.Description,
						EstimatedHours:     t.EstimatedHours,
						RoleName:           normalizeTaskRole(t.RoleName),
						RiskMultiplier:     &one,
						AcceptanceCriteria: t.AcceptanceCriteria,
						Constraints:        t.Constraints,
						OrderIndex:         order[track],
						NormID:             normID,
						NormScale:          t.NormScale,
						EstimateRationale:  strings.TrimSpace(t.EstimateRationale),
						EstimateDetails:    submissionDetails(t),
					}
					order[track]++
					trackTasks[track] = append(trackTasks[track], wt)
				}
			}
		}
	}
	for _, track := range []string{TrackFull, TrackAI} {
		tasks := applyTrackEstimates(track, trackTasks[track], idx)
		for _, t := range tasks {
			if track == TrackAI {
				sum.AITasks++
			} else {
				sum.FullTasks++
			}
			if t.NormRisk == NormRiskPending {
				sum.PendingTasks++
				continue
			}
			if track == TrackAI {
				sum.AIHours += t.EstimatedHours
			} else {
				sum.FullHours += t.EstimatedHours
			}
		}
		out.Tasks = append(out.Tasks, tasks...)
	}
	out.Risks = []WBSRisk{}
	sum.Phases, sum.Epics, sum.Stories = len(out.Phases), len(out.Epics), len(out.Stories)
	sum.FullHours, sum.AIHours = roundHours(sum.FullHours), roundHours(sum.AIHours)
	return out, sum
}

func submissionDetails(t SubmissionTask) *EstimateDetails {
	d := &EstimateDetails{
		Breakdown:   t.EstimateBreakdown,
		Drivers:     t.EstimateDrivers,
		Assumptions: strings.TrimSpace(t.EstimateAssumptions),
		AIRationale: strings.TrimSpace(t.AIRationale),
		Confidence:  t.EstimateConfidence,
	}
	if len(d.Breakdown) == 0 && len(d.Drivers) == 0 && d.Assumptions == "" && d.AIRationale == "" && d.Confidence == "" {
		return nil
	}
	return d
}

// WBSGeneration — откуда WBS проекта (result.wbsGeneration): снимок для
// объяснимости и сравнения с экспертной оценкой.
type WBSGeneration struct {
	Source      string            `json:"source"`
	JobID       string            `json:"jobId,omitempty"`
	Model       string            `json:"model,omitempty"`
	SubmittedAt time.Time         `json:"submittedAt"`
	Notes       string            `json:"notes,omitempty"`
	Summary     SubmissionSummary `json:"summary"`
	// GuideVersion — версия руководства по оценке, по которой сгенерирована WBS (ADR-032).
	GuideVersion int `json:"guideVersion,omitempty"`
	// Usage — токены задачи Hermes (дописываются после завершения run).
	Usage *HermesUsage `json:"usage,omitempty"`
	// Consistency — проверка консистентности при сдаче (ADR-033).
	Consistency *WBSConsistency `json:"consistency,omitempty"`
}

// saveSubmittedWBS сохраняет WBS и сведения о генерации атомарно (jsonb ||).
func saveSubmittedWBS(ctx context.Context, pool *pgxpool.Pool, projectID string, wbs WBSFlatPayload, gen WBSGeneration) error {
	patch, err := json.Marshal(map[string]any{
		"wbsPhases":     wbs.Phases,
		"wbsEpics":      wbs.Epics,
		"wbsStories":    wbs.Stories,
		"wbsTasks":      wbs.Tasks,
		"wbsRisks":      wbs.Risks,
		"wbsGeneration": gen,
	})
	if err != nil {
		return err
	}
	tag, err := pool.Exec(ctx,
		`UPDATE saved_projects SET result = COALESCE(result, '{}'::jsonb) || $1::jsonb, updated_at = NOW() WHERE id = $2`,
		string(patch), projectID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("project %s not found", projectID)
	}
	return nil
}
