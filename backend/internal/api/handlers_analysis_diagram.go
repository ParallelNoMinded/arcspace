package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/jobs"
	plantumlLib "arcspace/backend/internal/plantuml"

	"github.com/jackc/pgx/v5/pgxpool"
)

func DiagramHandler(router *ai.Router, queue *ai.RequestQueue) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		diagramType := strings.TrimPrefix(r.URL.Path, "/api/diagram/")
		diagramType = strings.TrimSuffix(diagramType, "/")

		validTypes := map[string]PromptType{
			"c1":       PTC1Context,
			"c2":       PTC2Containers,
			"c3":       PTC3Components,
			"deploy":   PTDeploy,
			"sequence": PTSequence,
			"er":       PTER,
			"api":      PTAPIMap,
		}

		pt, ok := validTypes[diagramType]
		if !ok {
			JSONError(w, fmt.Sprintf("invalid diagram type: %s", diagramType), http.StatusBadRequest)
			return
		}

		var req DiagramReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Requirements == "" {
			JSONError(w, "requirements required", http.StatusBadRequest)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), C4Timeout)
		defer cancel()

		promptText := BuildPrompt(pt, req.Requirements, req.Context)
		purpose := "diagram." + diagramType
		if req.Mode == "repair" {
			if diagramType == "api" {
				promptText = buildRepairSpecPrompt(req.CurrentSpec, req.ValidationErrors, "")
			} else {
				promptText = buildRepairPrompt(diagramType, req.Requirements, req.CurrentCode, req.RenderError)
			}
			purpose = "diagram." + diagramType + ".repair"
		}

		var resp *ai.CompletionResponse
		var err error

		if pt == PTAPIMap {
			// OpenAPI-спеки объёмные: увеличенный лимит токенов + json_object mode
			// заставляет модель гарантированно вернуть валидный JSON (обрезанный,
			// но синтаксически корректный — парсер справится).
			resp, err = callAIWithChunkingPurposeWithResponseFormat(
				ctx, queue, router, promptText, purpose,
				MaxAPIMapTokens,
				&ai.ResponseFormat{Type: ai.ResponseFormatJSONObject},
			)
		} else {
			resp, err = callAIWithChunkingPurpose(ctx, queue, router, promptText, purpose)
		}

		if err != nil {
			slog.Warn("diagram generation failed", "type", diagramType, "error", err)
			JSONError(w, "AI generation failed", http.StatusServiceUnavailable)
			return
		}

		d := parseC4Response(ctx, resp.Content)
		if d == nil {
			slog.Error("diagram parse failed",
				"type", diagramType,
				"resp_preview", truncate(resp.Content, 400),
			)
			JSONError(w, "failed to parse AI response", http.StatusInternalServerError)
			return
		}

		// Серверный гейт repair: отдаём только рендерящийся результат
		// (для api — валидный YAML), иначе фронт оставляет старую версию.
		if req.Mode == "repair" {
			if diagramType == "api" {
				if !looksLikeOpenAPIYAML(d.OpenAPISpec) {
					JSONError(w, "repair failed validation: result is not OpenAPI YAML", http.StatusInternalServerError)
					return
				}
			} else {
				if strings.TrimSpace(d.PumlCode) == "" {
					JSONError(w, "repair failed validation: empty result", http.StatusInternalServerError)
					return
				}
				if _, err := plantumlLib.Render(ctx, d.PumlCode); err != nil {
					slog.Warn("repair rejected: still not rendering", "type", diagramType, "error", err)
					JSONError(w, "repair failed validation: result does not render", http.StatusInternalServerError)
					return
				}
				if entityLossRatio(pumlEntityNames(req.CurrentCode), pumlEntityNames(d.PumlCode)) > 0.30 {
					slog.Warn("repair rejected: entities rewritten")
					JSONError(w, "repair failed validation: entities rewritten", http.StatusInternalServerError)
					return
				}
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(d)
	}
}

// EnqueueDiagramAllHandler

// EnqueueDiagramAllHandler создаёт job для batch-генерации всех 7 диаграмм.
func (h *JobHandlers) EnqueueDiagramAllHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req DiagramAllReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			JSONError(w, "invalid request", http.StatusBadRequest)
			return
		}
		req.Requirements = strings.TrimSpace(req.Requirements)
		if req.Requirements == "" {
			JSONError(w, "requirements required", http.StatusBadRequest)
			return
		}

		payload, err := json.Marshal(req)
		if err != nil {
			JSONError(w, "invalid payload", http.StatusInternalServerError)
			return
		}

		author := auth.ContextEmail(r.Context())

		job, err := h.mgr.Enqueue(r.Context(), jobs.JobDiagramAll, author, req.ProjectID, payload)
		if err != nil {
			slog.Warn("enqueue diagram_all failed", "error", err)
			JSONError(w, "failed to enqueue job", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"jobId":  job.ID,
			"status": "queued",
			"types":  req.Types,
		})
	}
}

// --- Проверка консистентности артефактов (метрика дрейфа) ---

// ConsistencyCheckReq — явный payload либо projectId (тогда диаграммы
// и WBS подтягиваются из saved_projects.result на сервере).
type ConsistencyCheckReq struct {
	ProjectID   string            `json:"projectId,omitempty"`
	Diagrams    map[string]string `json:"diagrams,omitempty"`
	OpenAPISpec string            `json:"openapiSpec,omitempty"`
	WBS         struct {
		Phases  json.RawMessage `json:"phases"`
		Epics   json.RawMessage `json:"epics"`
		Stories json.RawMessage `json:"stories"`
		Tasks   json.RawMessage `json:"tasks"`
	} `json:"wbs,omitempty"`
}

// resultDiagramKeys — маппинг вкладок фронта на ключи result JSON.
var resultDiagramKeys = map[string]string{
	"c1": "c1Context", "c2": "c2Containers",
	"c3": "_c3", "deploy": "_deploy", "sequence": "_sequence",
	"er": "_er", "api": "_api",
}

func consistencyInputFromResult(resultJSON []byte) CheckInput {
	var in CheckInput
	in.Diagrams = map[string]string{}
	var res map[string]json.RawMessage
	if err := json.Unmarshal(resultJSON, &res); err != nil {
		return in
	}
	strField := func(m map[string]json.RawMessage, keys ...string) string {
		for _, k := range keys {
			if raw, ok := m[k]; ok {
				var s string
				if err := json.Unmarshal(raw, &s); err == nil {
					return s
				}
				var obj map[string]json.RawMessage
				if err := json.Unmarshal(raw, &obj); err == nil {
					if v, ok := obj["pumlCode"]; ok {
						var ps string
						if err := json.Unmarshal(v, &ps); err == nil {
							return ps
						}
					}
					if v, ok := obj["openapiSpec"]; ok {
						var ps string
						if err := json.Unmarshal(v, &ps); err == nil {
							in.Spec = ps
						}
					}
				}
			}
		}
		return ""
	}
	var full map[string]json.RawMessage
	_ = json.Unmarshal(resultJSON, &full)
	for tab, key := range resultDiagramKeys {
		if s := strField(full, key); s != "" {
			in.Diagrams[tab] = s
		}
	}
	// OpenAPI-спека живёт внутри _api.openapispec (уже извлечена выше),
	// плюс прямые ключи на всякий случай.
	if spec := strField(full, "openapiSpec", "openapi"); spec != "" && in.Spec == "" {
		in.Spec = spec
	}
	for _, k := range []string{"wbsPhases", "wbsEpics", "wbsStories", "wbsTasks"} {
		if raw, ok := full[k]; ok {
			switch k {
			case "wbsPhases":
				in.WBS.Phases = raw
			case "wbsEpics":
				in.WBS.Epics = raw
			case "wbsStories":
				in.WBS.Stories = raw
			case "wbsTasks":
				// Итоги и сверка — по полной разработке (у AI-трека свои задачи).
				in.WBS.Tasks = withoutAITasksJSON(raw)
				_ = json.Unmarshal(raw, &in.TaskDetails)
			}
		}
	}
	if raw, ok := full["wbsGeneration"]; ok {
		var gen struct {
			Source string `json:"source"`
		}
		if json.Unmarshal(raw, &gen) == nil {
			in.WBSSource = gen.Source
		}
	}
	return in
}

// ConsistencyCheckHandler — POST /api/consistency/check.
// Считает отчёт и, если указан projectId, сохраняет его в историю.
func ConsistencyCheckHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req ConsistencyCheckReq
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			JSONError(w, "invalid request", http.StatusBadRequest)
			return
		}
		in := CheckInput{Diagrams: map[string]string{}, Spec: req.OpenAPISpec}
		for k, v := range req.Diagrams {
			in.Diagrams[k] = v
		}
		in.WBS.Phases, in.WBS.Epics, in.WBS.Stories, in.WBS.Tasks =
			req.WBS.Phases, req.WBS.Epics, req.WBS.Stories, req.WBS.Tasks
		if req.ProjectID != "" && len(in.Diagrams) == 0 && pool != nil {
			if loaded, err := loadQualityInput(r.Context(), pool, req.ProjectID, qualityNorms(r.Context())); err == nil {
				in = loaded
			}
		}
		rep := CheckConsistency(in)
		if req.ProjectID != "" && pool != nil {
			if err := saveConsistencyReport(r.Context(), pool, req.ProjectID, rep); err != nil {
				slog.Warn("consistency history save failed", "error", err)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rep)
	}
}

// saveConsistencyReport пишет отчёт в историю дрейфа проекта.
func saveConsistencyReport(ctx context.Context, pool *pgxpool.Pool, projectID string, rep ConsistencyReport) error {
	fj, _ := json.Marshal(rep.Findings)
	if fj == nil {
		fj = []byte("[]")
	}
	var qj *string
	if rep.Quality != nil {
		if b, err := json.Marshal(rep.Quality); err == nil {
			s := string(b)
			qj = &s
		}
	}
	_, err := pool.Exec(ctx,
		`INSERT INTO consistency_reports (project_id, score, verdict, findings, quality)
		 VALUES ($1,$2,$3,$4::jsonb,$5::jsonb)`, projectID, rep.Score, rep.Verdict, string(fj), qj)
	return err
}

// ConsistencyHistoryHandler — GET /api/consistency/history?projectId=...
// Последние 50 отчётов (новые сверху).
func ConsistencyHistoryHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		rows := []map[string]any{}
		if pool != nil {
			projectID := r.URL.Query().Get("projectId")
			if projectID == "" {
				JSONError(w, "projectId required", http.StatusBadRequest)
				return
			}
			rs, err := pool.Query(r.Context(),
				`SELECT id, score, verdict, findings, COALESCE(quality, 'null'::jsonb), created_at::text FROM consistency_reports
				 WHERE project_id=$1 ORDER BY created_at DESC LIMIT 50`, projectID)
			if err == nil {
				defer rs.Close()
				for rs.Next() {
					var id, verdict string
					var score int
					var findings, quality json.RawMessage
					var ts string
					if err := rs.Scan(&id, &score, &verdict, &findings, &quality, &ts); err != nil {
						continue
					}
					row := map[string]any{
						"id": id, "score": score, "verdict": verdict,
						"findings": findings, "createdAt": ts,
					}
					if len(quality) > 0 && string(quality) != "null" {
						row["quality"] = quality
					}
					rows = append(rows, row)
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"reports": rows})
	}
}
