package api

// Фоновая задача ML Delivery: факты из PRD и треда (step=facts) и документы 01–08 (step=docs).
// Домен — internal/mldelivery; здесь модель, хранение и состояние проекта.
//
// Хранение: факты — ml_delivery_sources (kind='facts', ref='all', JSON); документы —
// ml_delivery_docs (по строке на документ); счётчики и статус — result.mlDelivery.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/jobs"
	"arcspace/backend/internal/mldelivery"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MLDeliveryJobMaxDuration — лимит задачи: 8 документов по минуте-две каждый.
func MLDeliveryJobMaxDuration() time.Duration {
	if n, err := strconv.Atoi(os.Getenv("ML_DELIVERY_JOB_MAX_DURATION")); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return 30 * time.Minute
}

const (
	mlStepFacts = "facts"
	mlStepDocs  = "docs"
	mlStepTasks = "tasks"
	mlStepAudit = "audit"
	mlStepGaps  = "gaps"
	mlSystem    = "Ты помощник DS-инженера на пресейле. Точно следуй инструкциям пользователя и формату ответа."
)

type mlDeliveryJobReq struct {
	ProjectID string   `json:"projectId"`
	Step      string   `json:"step"`
	Docs      []string `json:"docs,omitempty"`
	Provider  string   `json:"provider,omitempty"`
	Model     string   `json:"model,omitempty"`
}

// mlLLM — адаптер роутера моделей ArcSpace к mldelivery.LLM: факты просим в JSON, документы в Markdown.
type mlLLM struct {
	queue  *ai.RequestQueue
	router *ai.Router
	onCall func(purpose string) // для прогресса
}

func (l mlLLM) Complete(ctx context.Context, purpose, prompt string, fresh bool) (string, error) {
	if fresh {
		ctx = WithFreshGeneration(ctx)
	}
	if l.onCall != nil {
		l.onCall(purpose)
	}
	call := func(rf *ai.ResponseFormat) (*ai.CompletionResponse, error) {
		return completeGeneration(ctx, l.queue, l.router, "", ai.CompletionRequest{
			Messages:    []ai.Message{{Role: "system", Content: mlSystem}, {Role: "user", Content: prompt}},
			Temperature: GenerationTemperature, Deterministic: true, MaxTokens: MaxResponseTokens, Purpose: purpose, ResponseFormat: rf,
		})
	}
	var rf *ai.ResponseFormat
	if strings.HasPrefix(purpose, "mldelivery.facts") || strings.HasPrefix(purpose, "mldelivery.tasks") || purpose == "mldelivery.audit" || purpose == "mldelivery.gaps" {
		rf = &ai.ResponseFormat{Type: ai.ResponseFormatJSONObject}
	}
	resp, err := call(rf)
	if err != nil && rf != nil && ctx.Err() == nil {
		resp, err = call(nil) // не все провайдеры принимают response_format
	}
	if err != nil {
		return "", err
	}
	if resp == nil || strings.TrimSpace(resp.Content) == "" {
		return "", errors.New("пустой ответ модели")
	}
	return resp.Content, nil
}

func (s *JobProcessorSet) mlLLM(ctx context.Context, author, provider, model string, onCall func(string)) mldelivery.LLM {
	if s.MLDeliveryLLM != nil {
		return s.MLDeliveryLLM(ctx, author, provider, model)
	}
	return mlLLM{queue: s.Queue, router: s.jobRouterWithModel(ctx, author, provider, model), onCall: onCall}
}

// ─── хранение ────────────────────────────────────────────────────────────────

func loadMLFacts(ctx context.Context, pool *pgxpool.Pool, projectID string) ([]mldelivery.Fact, error) {
	var raw string
	err := pool.QueryRow(ctx, `SELECT content FROM ml_delivery_sources WHERE project_id=$1 AND kind='facts' AND ref='all'`, projectID).Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	var facts []mldelivery.Fact
	return facts, json.Unmarshal([]byte(raw), &facts)
}

func saveMLFacts(ctx context.Context, pool mlDB, projectID, user string, facts []mldelivery.Fact) error {
	b, err := json.Marshal(facts)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `INSERT INTO ml_delivery_sources (project_id, kind, ref, title, content, messages, fetched_by)
		VALUES ($1, 'facts', 'all', 'Факты', $2, $3, $4)
		ON CONFLICT (project_id, kind, ref) DO UPDATE SET content=EXCLUDED.content, messages=EXCLUDED.messages, fetched_by=EXCLUDED.fetched_by, fetched_at=NOW()`,
		projectID, string(b), len(facts), user)
	return err
}

func loadMLThreads(ctx context.Context, pool *pgxpool.Pool, projectID string) ([]mldelivery.Source, error) {
	rows, err := pool.Query(ctx, `SELECT content FROM ml_delivery_sources s WHERE project_id=$1 AND kind='rocketchat' AND (COALESCE((SELECT result->'mlDelivery'->>'threadId' FROM saved_projects WHERE id=$1),'')='' OR ref=(SELECT result->'mlDelivery'->>'threadId' FROM saved_projects WHERE id=$1)) ORDER BY fetched_at`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []mldelivery.Source
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, mldelivery.Source{Kind: mldelivery.SourceThread, Text: c})
	}
	return out, rows.Err()
}

func loadMLDocs(ctx context.Context, pool mlDB, projectID string) ([]mldelivery.Doc, error) {
	rows, err := pool.Query(ctx, `SELECT num, title, na, na_reason, markdown, tbd, warnings, generated_at FROM ml_delivery_docs WHERE project_id=$1 ORDER BY num`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []mldelivery.Doc{}
	for rows.Next() {
		var d mldelivery.Doc
		var tbd, warn []byte
		if err := rows.Scan(&d.Num, &d.Title, &d.NA, &d.NAReason, &d.Markdown, &tbd, &warn, &d.GeneratedAt); err != nil {
			return nil, err
		}
		// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
		_ = json.Unmarshal(tbd, &d.TBD)
		// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
		_ = json.Unmarshal(warn, &d.Warnings)
		out = append(out, d)
	}
	return out, rows.Err()
}

func saveMLDocs(ctx context.Context, pool mlDB, projectID string, version int, docs []mldelivery.Doc) error {
	for _, d := range docs {
		tbd, _ := json.Marshal(d.TBD)
		warn, _ := json.Marshal(d.Warnings)
		if _, err := pool.Exec(ctx, `INSERT INTO ml_delivery_docs (project_id, num, title, version, na, na_reason, markdown, tbd, warnings, generated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9::jsonb, $10)
			ON CONFLICT (project_id, num) DO UPDATE SET title=EXCLUDED.title, version=EXCLUDED.version, na=EXCLUDED.na, na_reason=EXCLUDED.na_reason,
			  markdown=EXCLUDED.markdown, tbd=EXCLUDED.tbd, warnings=EXCLUDED.warnings, generated_at=EXCLUDED.generated_at, edited_by='', edited_at=NULL`,
			projectID, d.Num, d.Title, version, d.NA, d.NAReason, d.Markdown, string(tbd), string(warn), d.GeneratedAt); err != nil {
			return err
		}
		baseline, err := json.Marshal(d)
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, `INSERT INTO ml_delivery_sources (project_id,kind,ref,content) VALUES ($1,'draft',$2,$3)
		ON CONFLICT (project_id,kind,ref) DO UPDATE SET content=EXCLUDED.content,fetched_at=NOW()`, projectID, d.Num, string(baseline)); err != nil {
			return err
		}
	}
	return nil
}

func countOpenTBD(docs []mldelivery.Doc) int {
	n := 0
	for _, d := range docs {
		if !d.NA {
			n += len(d.TBD)
		}
	}
	return n
}

// ─── процессор ───────────────────────────────────────────────────────────────

func (s *JobProcessorSet) mlDeliveryProcessor(ctx context.Context, job *jobs.Job, emit func(string, interface{})) ([]byte, string, error) {
	ctx = ai.WithSessionID(ctx, job.ID)
	var req mlDeliveryJobReq
	if err := json.Unmarshal(job.Payload, &req); err != nil {
		return nil, "", err
	}
	st, err := loadMLDelivery(ctx, s.Pool, req.ProjectID)
	if err != nil {
		return nil, "", fmt.Errorf("project: %w", err)
	}
	switch req.Step {
	case mlStepFacts:
		var prd string
		if err := s.Pool.QueryRow(ctx, `SELECT COALESCE(requirements, '') FROM saved_projects WHERE id=$1`, req.ProjectID).Scan(&prd); err != nil {
			return nil, "", fmt.Errorf("project: %w", err)
		}
		sources := []mldelivery.Source{}
		if p := strings.TrimSpace(withoutFeedback(prd)); p != "" {
			sources = append(sources, mldelivery.Source{Kind: mldelivery.SourcePRD, Text: p})
		}
		threads, err := loadMLThreads(ctx, s.Pool, req.ProjectID)
		if err != nil {
			return nil, "", err
		}
		sources = append(sources, threads...)
		if len(sources) == 0 {
			return nil, "", errors.New("нет источников: у проекта нет PRD и не загружен тред")
		}
		emit("progress", map[string]any{"status": "facts", "sources": len(sources)})
		facts, err := mldelivery.ExtractFacts(ctx, s.mlLLM(ctx, job.Author, req.Provider, req.Model, nil), sources)
		if err != nil {
			return nil, "", err
		}
		if _, err := storeMLFacts(ctx, s.Pool, req.ProjectID, job.Author, st.InputsVersion, facts); err != nil {
			return nil, "", err
		}
		emit("done", map[string]any{"facts": len(facts)})
		out, err := json.Marshal(map[string]any{"facts": len(facts)})
		return out, req.ProjectID, err

	case mlStepDocs:
		generate, resolved := req.Docs, 0
		// «Пересоздать выбранные»: документ с принятыми решениями по его TBD не пересоздаётся — решения подставляются в текст.
		if len(req.Docs) > 0 {
			if generate, resolved, err = applyMLDecisions(ctx, s.Pool, req.ProjectID, job.Author, req.Docs); err != nil {
				return nil, "", err
			}
			if resolved > 0 {
				if st, err = loadMLDelivery(ctx, s.Pool, req.ProjectID); err != nil {
					return nil, "", err
				}
			}
			if len(generate) == 0 {
				emit("done", map[string]any{"docs": 0, "resolved": resolved, "tbd": st.OpenTBD})
				out, err := json.Marshal(map[string]any{"docs": 0, "resolved": resolved, "tbd": st.OpenTBD, "version": st.DocsVersion})
				return out, req.ProjectID, err
			}
		}
		facts, err := loadMLFacts(ctx, s.Pool, req.ProjectID)
		if err != nil {
			return nil, "", err
		}
		prior, err := loadMLDocs(ctx, s.Pool, req.ProjectID)
		if err != nil {
			return nil, "", err
		}
		done := 0
		llm := s.mlLLM(ctx, job.Author, req.Provider, req.Model, func(purpose string) {
			emit("progress", map[string]any{"status": "docs", "doc": strings.TrimPrefix(purpose, "mldelivery.doc."), "done": done})
			done++
		})
		notes := st.Notes
		if p, _, err := loadPassport(ctx, s.Pool, req.ProjectID); err == nil && p != nil {
			notes += "\n" + p.Constraints()
		}
		_, resultJSON, err := loadProjectInputs(ctx, s.Pool, req.ProjectID)
		if err != nil {
			return nil, "", err
		}
		docs, genErr := mldelivery.GenerateDocs(ctx, llm, facts, notes, mlSchemes(resultJSON), generate, prior)
		if genErr != nil && len(docs) == 0 {
			return nil, "", genErr
		}
		// Документы, созданные до ошибки, сохраняются: повтор создаст только недостающие.
		version := st.DocsVersion + 1
		if err := saveGeneratedMLDocs(ctx, s.Pool, req.ProjectID, job.Author, &st, version, docs); err != nil {
			return nil, "", err
		}
		all, err := loadMLDocs(ctx, s.Pool, req.ProjectID)
		if err != nil {
			return nil, "", err
		}
		if genErr == nil && mldelivery.ValidateDocSet(all) == nil {
			refs, err := mlAuditRefs(ctx, s.Pool, req.ProjectID, false)
			if err != nil {
				return nil, "", err
			}
			a, err := mldelivery.AuditDocs(ctx, s.mlLLM(ctx, job.Author, req.Provider, req.Model, nil), facts, all, refs...)
			a.Version = version
			if err != nil {
				a.Error = err.Error()
			}
			if err := saveMLAudit(ctx, s.Pool, req.ProjectID, a); err != nil {
				return nil, "", err
			}
		}
		if genErr != nil {
			return nil, "", fmt.Errorf("%w (сохранено документов: %d, повторите создание)", genErr, len(docs))
		}
		emit("done", map[string]any{"docs": len(docs), "resolved": resolved, "tbd": st.OpenTBD})
		out, err := json.Marshal(map[string]any{"docs": len(docs), "resolved": resolved, "tbd": st.OpenTBD, "version": version})
		return out, req.ProjectID, err

	case mlStepTasks:
		return s.mlTasksStep(ctx, job, req, st, emit)
	case mlStepGaps:
		p, _, err := loadPassport(ctx, s.Pool, req.ProjectID)
		if err != nil {
			return nil, "", err
		}
		if p == nil || p.Runs == 0 {
			return nil, "", errors.New("сначала постройте паспорт PRD")
		}
		docs, err := loadMLDocs(ctx, s.Pool, req.ProjectID)
		if err != nil {
			return nil, "", err
		}
		gaps, err := mldelivery.SuggestGaps(ctx, s.mlLLM(ctx, job.Author, req.Provider, req.Model, nil), docs)
		if err != nil {
			return nil, "", err
		}
		if err := mergeMLGaps(ctx, s.Pool, req.ProjectID, st.DocsVersion, gaps); err != nil {
			return nil, "", err
		}
		snapshotProjectGraph(ctx, s.Pool, req.ProjectID, job.Author, "ml delivery gaps")
		out, err := json.Marshal(map[string]any{"gaps": len(gaps)})
		return out, req.ProjectID, err
	case mlStepAudit:
		facts, err := loadMLFacts(ctx, s.Pool, req.ProjectID)
		if err != nil {
			return nil, "", err
		}
		docs, err := loadMLDocs(ctx, s.Pool, req.ProjectID)
		if err != nil {
			return nil, "", err
		}
		refs, err := mlAuditRefs(ctx, s.Pool, req.ProjectID, true)
		if err != nil {
			return nil, "", err
		}
		a, err := mldelivery.AuditDocs(ctx, s.mlLLM(ctx, job.Author, req.Provider, req.Model, nil), facts, docs, refs...)
		a.Version = st.DocsVersion
		if err != nil {
			a.Error = err.Error()
		}
		if saveErr := saveMLAudit(ctx, s.Pool, req.ProjectID, a); saveErr != nil {
			return nil, "", saveErr
		}
		if err != nil {
			return nil, "", err
		}
		out, err := json.Marshal(a)
		return out, req.ProjectID, err
	}
	return nil, "", fmt.Errorf("unknown step %q", req.Step)
}

func (s *JobProcessorSet) saveMLState(ctx context.Context, projectID string, st *mldelivery.State, user string) error {
	st.Version, st.UpdatedBy, st.UpdatedAt = 1, user, time.Now().UTC()
	return saveMLDelivery(ctx, s.Pool, projectID, *st, st.DocsVersion)
}

// carryMLDelivery переносит ML Delivery в новую версию проекта (новая версия PRD создаёт новый проект):
// тред, заметки, факты, документы и привязку к вики. Документы становятся черновиком с пометкой
// «нужна повторная проверка»: PRD изменился, утверждение прошлой версии на них не распространяется.
func carryMLDelivery(ctx context.Context, pool *pgxpool.Pool, baseID, newID string) error {
	base, err := loadMLDelivery(ctx, pool, baseID)
	if err != nil {
		return err
	}
	if !base.HasDS && base.ThreadURL == "" && base.DocsVersion == 0 {
		return nil
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ml_delivery_sources (project_id, kind, ref, title, content, messages, fetched_by, fetched_at)
		SELECT $2, kind, ref, title, content, messages, fetched_by, fetched_at FROM ml_delivery_sources WHERE project_id=$1
		ON CONFLICT DO NOTHING`, baseID, newID); err != nil {
		return err
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ml_delivery_docs (project_id, num, title, version, na, na_reason, markdown, tbd, warnings, generated_at, edited_by, edited_at)
		SELECT $2, num, title, version, na, na_reason, markdown, tbd, warnings, generated_at, edited_by, edited_at FROM ml_delivery_docs WHERE project_id=$1
		ON CONFLICT DO NOTHING`, baseID, newID); err != nil {
		return err
	}
	st := base
	st.CarriedFrom = baseID
	st.Audit, st.ReviewStartedAt, st.EstimateReview = nil, nil, nil
	if st.DocsVersion > 0 || st.FactsCount > 0 {
		st.Stale = true
		st.Approval = nil
		if st.DocsVersion > 0 {
			st.DocsStatus = mldelivery.StatusDraft
		}
	}
	return saveMLDelivery(ctx, pool, newID, st)
}
