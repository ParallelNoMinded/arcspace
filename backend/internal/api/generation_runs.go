package api

// История генераций проекта (ADR-042): каждый успешный анализ, перегенерация,
// схема, пакет схем и генерация задач WBS пишут прогон — отпечаток вводных,
// снимок артефактов, меру Q и дрейф к прошлому прогону проекта. По отпечатку
// видно, дрейф ли это модели (вводные те же) или вводные изменились.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/jobs"
)

// pipelineVersion — версия конвейера генерации; меняется вместе с логикой,
// которая влияет на артефакты помимо промптов.
const pipelineVersion = "p3-archmodel"

type GenerationFingerprint struct {
	PRDHash       string            `json:"prdHash"`
	PromptVersion string            `json:"promptVersion"`
	Routes        map[string]string `json:"routes"`
	NormsHash     string            `json:"normsHash,omitempty"`
	Pipeline      string            `json:"pipeline"`
	Fresh         bool              `json:"fresh,omitempty"`
}

// diff — поля отпечатка, которыми прогоны различаются (Fresh не в счёт).
func (f GenerationFingerprint) diff(o GenerationFingerprint) []string {
	var out []string
	if f.PRDHash != o.PRDHash {
		out = append(out, "prd")
	}
	if f.PromptVersion != o.PromptVersion {
		out = append(out, "prompts")
	}
	if f.NormsHash != o.NormsHash {
		out = append(out, "norms")
	}
	if f.Pipeline != o.Pipeline {
		out = append(out, "pipeline")
	}
	keys := map[string]bool{}
	for k := range f.Routes {
		keys[k] = true
	}
	for k := range o.Routes {
		keys[k] = true
	}
	for _, k := range sortedKeys(keys) {
		if f.Routes[k] != o.Routes[k] {
			out = append(out, "route:"+k)
		}
	}
	return out
}

func sha16(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

var promptVersionOnce = sync.OnceValue(func() string {
	// Шаблоны всех промптов генерации на фиксированных входах: правка любого
	// промпта меняет версию.
	var b strings.Builder
	b.WriteString(systemMessage + C4PlantUMLGuide + archModelRules + archModelSchema)
	for _, pt := range []PromptType{PTC1Context, PTC2Containers, PTC3Components, PTDeploy, PTSequence, PTER, PTAPIMap, PTOther} {
		b.WriteString(BuildPrompt(pt, "PRD", "CTX"))
	}
	b.WriteString(buildTasksPromptWithNorms("PRD", "STORIES", "NORMS"))
	b.WriteString(buildAITasksPromptWithNorms("PRD", "STORIES", "NORMS"))
	b.WriteString(buildArchModelPrompt("PRD", "REG", []WBSStory{{ID: "ST-1", Name: "История"}}))
	b.WriteString(buildArchModelUpdatePrompt(&ArchModel{}, "FB", "PRD"))
	b.WriteString(dolyaPrdSystemPrompt + dolyaPrdUserPrompt("PRD"))
	return sha16(b.String())
})

func normsHash(idx normIndex) string {
	if len(idx) == 0 {
		return ""
	}
	ids := make([]string, 0, len(idx))
	for id := range idx {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var b strings.Builder
	for _, id := range ids {
		t := idx[id]
		fmt.Fprintf(&b, "%s|%g|%g", id, t.BaseHours, t.VibecodingHours)
		for _, c := range t.ScalingCoefficients {
			fmt.Fprintf(&b, "|%g", c.Multiplier)
		}
		b.WriteString("\n")
	}
	return sha16(b.String())
}

func generationFingerprint(ctx context.Context, router *ai.Router, provider, prd string, norms normIndex, fresh bool) GenerationFingerprint {
	return GenerationFingerprint{
		PRDHash:       sha16(strings.TrimSpace(prd)),
		PromptVersion: promptVersionOnce(),
		Routes: map[string]string{
			"diagrams": router.RouteSignature(ctx, provider, "diagram.c1"),
			"analysis": router.RouteSignature(ctx, provider, "analyze"),
			"wbs":      router.RouteSignature(ctx, provider, "wbs.tasks"),
		},
		NormsHash: normsHash(norms),
		Pipeline:  pipelineVersion,
		Fresh:     fresh,
	}
}

// runArtifactKeys — ключи result проекта, входящие в снимок прогона.
var runArtifactKeys = []string{"c1Context", "c2Containers", "_c3", "_deploy", "_sequence", "_er", "_api",
	"archModel", "wbsPhases", "wbsEpics", "wbsStories", "wbsTasks"}

// RunDriftSummary — дрейф прогона к предыдущему прогону проекта.
type RunDriftSummary struct {
	PrevRunID     string   `json:"prevRunId"`
	Drift         float64  `json:"drift"`
	Verdict       string   `json:"verdict"`
	HoursDeltaPct float64  `json:"hoursDeltaPct"`
	InputsChanged []string `json:"inputsChanged,omitempty"`
}

const generationRunTimeout = 30 * time.Second

// generationRunsKeep — сколько последних прогонов одного вида хранить на проект.
const generationRunsKeep = 20

// withGenerationRun — процессор генерации, который после успеха пишет прогон.
func (s *JobProcessorSet) withGenerationRun(kind jobs.JobType, p jobs.Processor) jobs.Processor {
	return func(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
		result, projectID, err := p(ctx, job, emit)
		if err != nil || s.Pool == nil {
			return result, projectID, err
		}
		var meta struct {
			ProjectID string `json:"projectId"`
			Provider  string `json:"provider"`
			Type      string `json:"type"`
			Fresh     bool   `json:"fresh"`
		}
		// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
		_ = json.Unmarshal(job.Payload, &meta)
		pid := projectID
		if pid == "" {
			pid = meta.ProjectID
		}
		// Вид прогона: для схемы — с вкладкой (diagram:c3): дрейф считается к
		// прошлому прогону того же вида, иначе новая вкладка выглядела бы дрейфом.
		runKind := string(kind)
		if kind == jobs.JobDiagram && meta.Type != "" {
			runKind += ":" + meta.Type
		}
		if isUUID(pid) {
			// В фоне: история не задерживает завершение задания.
			go func() {
				rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), generationRunTimeout)
				defer cancel()
				s.recordGenerationRun(rctx, s.jobRouter(rctx, job.Author), pid, runKind, meta.Provider, meta.Fresh)
			}()
		}
		return result, projectID, err
	}
}

// recordGenerationRun — снимок проекта после генерации в историю. Ошибки
// только логируются: история не должна ронять генерацию.
func (s *JobProcessorSet) recordGenerationRun(ctx context.Context, router *ai.Router, projectID, kind, provider string, fresh bool) {
	var resultJSON []byte
	var prd string
	if err := s.Pool.QueryRow(ctx,
		`SELECT COALESCE(result, '{}'::jsonb), COALESCE(requirements, '') FROM saved_projects WHERE id=$1`,
		projectID).Scan(&resultJSON, &prd); err != nil {
		slog.Warn("generation run: load project", "project", projectID, "error", err)
		return
	}
	var full map[string]json.RawMessage
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(resultJSON, &full)
	snap := map[string]json.RawMessage{}
	for _, k := range runArtifactKeys {
		if v, ok := full[k]; ok && string(v) != "null" {
			snap[k] = v
		}
	}
	if len(snap) == 0 {
		return // генерация ничего не сохранила — не прогон
	}
	artifacts, _ := json.Marshal(snap)

	norms := qualityNorms(ctx)
	in := consistencyInputFromResult(artifacts)
	in.PRD, in.Norms = prd, norms
	quality, _ := json.Marshal(CheckConsistency(in).Quality)
	fp := generationFingerprint(ctx, router, provider, prd, norms, fresh)
	fpJSON, _ := json.Marshal(fp)

	var driftJSON []byte
	var prevID string
	var prevArtifacts, prevFP []byte
	if err := s.Pool.QueryRow(ctx,
		`SELECT id, artifacts, fingerprint FROM generation_runs WHERE project_id=$1 AND kind=$2 ORDER BY created_at DESC, id DESC LIMIT 1`,
		projectID, kind).Scan(&prevID, &prevArtifacts, &prevFP); err == nil {
		d := ComputeDrift(consistencyInputFromResult(prevArtifacts), in)
		var pf GenerationFingerprint
		// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
		_ = json.Unmarshal(prevFP, &pf)
		// осознанно игнорируем: маршалинг простой структуры не может упасть.
		driftJSON, _ = json.Marshal(RunDriftSummary{PrevRunID: prevID, Drift: d.Drift, Verdict: d.Verdict,
			HoursDeltaPct: d.HoursDeltaPct, InputsChanged: pf.diff(fp)})
	}
	var driftArg *string
	if driftJSON != nil {
		v := string(driftJSON)
		driftArg = &v
	}
	if _, err := s.Pool.Exec(ctx,
		`INSERT INTO generation_runs (project_id, kind, fresh, fingerprint, artifacts, quality, drift_prev)
		 VALUES ($1, $2, $3, $4::jsonb, $5::jsonb, $6::jsonb, $7::jsonb)`,
		projectID, kind, fresh, string(fpJSON), string(artifacts), string(quality), driftArg); err != nil {
		slog.Warn("generation run: save", "project", projectID, "error", err)
		return
	}
	// Хранятся последние прогоны каждого вида: снимки артефактов объёмные.
	if _, err := s.Pool.Exec(ctx,
		`DELETE FROM generation_runs WHERE project_id=$1 AND kind=$2 AND id NOT IN (
		   SELECT id FROM generation_runs WHERE project_id=$1 AND kind=$2 ORDER BY created_at DESC, id DESC LIMIT $3)`,
		projectID, kind, generationRunsKeep); err != nil {
		slog.Warn("generation run: retention", "project", projectID, "error", err)
	}
}
