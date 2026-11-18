package api

// ML Delivery Pipeline проекта (docs/estimation-automation, ADR-061): флаг DS-части,
// ссылка на тред Opportunity в Rocket Chat и его загрузка. Состояние лежит в
// saved_projects.result.mlDelivery, текст треда — в таблице ml_delivery_sources.
//
//   GET  /api/projects/{id}/ml-delivery               — состояние и признак «Rocket Chat настроен»
//   PUT  /api/projects/{id}/ml-delivery               — {hasDS?, threadUrl?}
//   POST /api/projects/{id}/ml-delivery/thread/fetch  — {ref?} загрузить тред (ссылка из состояния, если ref пуст)
//   POST /api/projects/{id}/ml-delivery/facts         — {provider?, model?} собрать факты из PRD и треда → 202 jobId
//   POST /api/projects/{id}/ml-delivery/publish       — {parentUrl?} опубликовать утверждённые документы в SalesWiki (то же делает approve)
//   POST /api/projects/{id}/ml-delivery/docs          — {docs?, provider?, model?} создать документы (все 01–08 или выбранные) → 202 jobId
//   GET  /api/projects/{id}/ml-delivery/artifacts     — {facts, docs}
//   PUT  /api/projects/{id}/ml-delivery/docs/{num}    — {markdown} правка документа (снимает подтверждение)
//   POST /api/projects/{id}/ml-delivery/tasks         — {provider?, model?} подготовить предложение DS-задач по документам → 202 jobId
//   GET  /api/projects/{id}/ml-delivery/tasks         — {proposal, proposalStale, estimate{before, after}}
//   POST /api/projects/{id}/ml-delivery/tasks/apply   — {keys} применить выбранные изменения к WBS (первое применение снимает оценку «до»)
//   POST /api/projects/{id}/ml-delivery/tasks/review  — отметка DS «оценка DS-части проверена» (tasks/unreview снимает)
//   POST /api/projects/{id}/ml-delivery/approve       — подтвердить документы (любой пользователь, фиксируются email и время)
//   POST /api/projects/{id}/ml-delivery/reopen        — снять подтверждение

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/jobs"
	"arcspace/backend/internal/mldelivery"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func loadMLDelivery(ctx context.Context, pool mlDB, projectID string) (mldelivery.State, error) {
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT COALESCE(result->'mlDelivery', 'null'::jsonb) FROM saved_projects WHERE id=$1`, projectID).Scan(&raw); err != nil {
		return mldelivery.State{}, err
	}
	var st mldelivery.State
	if string(raw) != "null" {
		if err := json.Unmarshal(raw, &st); err != nil {
			return mldelivery.State{}, err
		}
	}
	return st, nil
}

func saveMLDelivery(ctx context.Context, pool *pgxpool.Pool, projectID string, st mldelivery.State, expectedVersion ...int) error {
	if len(expectedVersion) > 0 {
		b, err := json.Marshal(st)
		if err != nil {
			return err
		}
		tag, err := pool.Exec(ctx, `UPDATE saved_projects SET result=COALESCE(result,'{}'::jsonb)||jsonb_build_object('mlDelivery',$2::jsonb),updated_at=NOW()
		WHERE id=$1 AND COALESCE((result->'mlDelivery'->>'docsVersion')::int,0)=$3`, projectID, string(b), expectedVersion[0])
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errMLRevision
		}
		return nil
	}
	return saveProjectResultKeys(ctx, pool, projectID, map[string]any{"mlDelivery": st})
}

func (h *ProjectHandler) handleMLDelivery(w http.ResponseWriter, r *http.Request, projectID string, parts []string) {
	ctx := r.Context()
	rest := ""
	if len(parts) >= 3 {
		rest = strings.Trim(parts[2], "/")
	}
	user := auth.ContextEmail(ctx)
	st, err := loadMLDelivery(ctx, h.Pool, projectID)
	if err != nil {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	cfg := RocketChatConfigFromEnv()

	switch {
	case rest == "" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"state": st, "rocketChatEnabled": cfg.Enabled()})

	case rest == "" && r.Method == http.MethodPut:
		var body struct {
			HasDS     *bool   `json:"hasDS"`
			ThreadURL *string `json:"threadUrl"`
			Notes     *string `json:"notes"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body); err != nil {
			JSONError(w, "invalid json", http.StatusBadRequest)
			return
		}
		if body.ThreadURL != nil {
			u := strings.TrimSpace(*body.ThreadURL)
			if u == "" {
				st.ThreadURL, st.ThreadID = "", ""
			} else {
				id, err := parseRCThreadRef(u)
				if err != nil {
					JSONError(w, err.Error(), http.StatusBadRequest)
					return
				}
				if id != st.ThreadID { // другой тред: данные прежнего больше не относятся к проекту
					st.ThreadTitle, st.ThreadMessages, st.ThreadFetchedAt = "", 0, nil
				}
				st.ThreadURL, st.ThreadID = u, id
			}
		}
		if body.HasDS != nil {
			st.HasDS = *body.HasDS
		}
		if body.Notes != nil {
			if len([]rune(*body.Notes)) > mlMaxNotes {
				JSONError(w, "заметки слишком длинные", http.StatusBadRequest)
				return
			}
			st.Notes = strings.TrimSpace(*body.Notes)
		}
		if !h.saveMLState(ctx, w, projectID, &st, user) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"state": st, "rocketChatEnabled": cfg.Enabled()})

	case rest == "thread/fetch" && r.Method == http.MethodPost:
		var body struct {
			Ref string `json:"ref"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
		ref := strings.TrimSpace(body.Ref)
		if ref == "" {
			ref = st.ThreadURL
		}
		if ref == "" {
			JSONError(w, "укажите ссылку на тред Rocket Chat", http.StatusBadRequest)
			return
		}
		if _, err := parseRCThreadRef(ref); err != nil {
			JSONError(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !cfg.Enabled() {
			JSONError(w, "Rocket Chat не настроен, обратитесь к администратору ArcSpace", http.StatusServiceUnavailable)
			return
		}
		th, err := newRocketChatClient(cfg).thread(ctx, ref)
		if err != nil {
			slog.Error("ml-delivery: rocket chat thread", "project", projectID, "error", err)
			JSONError(w, "Не удалось загрузить тред из Rocket Chat. Проверьте ссылку и доступ к треду", http.StatusBadGateway)
			return
		}
		content := th.Text()
		n := len(th.Messages) + 1 // голова и ответы
		if _, err := h.Pool.Exec(ctx,
			`INSERT INTO ml_delivery_sources (project_id, kind, ref, title, content, messages, fetched_by)
			 VALUES ($1, 'rocketchat', $2, $3, $4, $5, $6)
			 ON CONFLICT (project_id, kind, ref) DO UPDATE
			 SET title=EXCLUDED.title, content=EXCLUDED.content, messages=EXCLUDED.messages, fetched_by=EXCLUDED.fetched_by, fetched_at=NOW()`,
			projectID, th.ID, th.Title, content, n, user); err != nil {
			slog.Error("ml-delivery: save source", "project", projectID, "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		now := time.Now().UTC()
		if st.ThreadURL == "" {
			st.ThreadURL = ref
		}
		st.ThreadID, st.ThreadTitle, st.ThreadMessages, st.ThreadFetchedAt = th.ID, th.Title, n, &now
		if !h.saveMLState(ctx, w, projectID, &st, user) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"state": st, "rocketChatEnabled": true,
			"thread": map[string]any{"title": th.Title, "messages": n, "chars": len([]rune(content))}})

	case rest == "facts" && r.Method == http.MethodPost:
		var n int
		_ = h.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM ml_delivery_sources WHERE project_id=$1 AND kind='rocketchat')
			+ (SELECT CASE WHEN length(trim(COALESCE(requirements,''))) > 0 THEN 1 ELSE 0 END FROM saved_projects WHERE id=$1)`, projectID).Scan(&n)
		if n == 0 {
			JSONError(w, "нет источников: у проекта нет PRD и не загружен тред", http.StatusBadRequest)
			return
		}
		h.enqueueMLDelivery(w, r, mlDeliveryJobReq{ProjectID: projectID, Step: mlStepFacts}, user)

	case rest == "docs" && r.Method == http.MethodPost:
		var body struct {
			Docs     []string `json:"docs"`
			Provider string   `json:"provider"`
			Model    string   `json:"model"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
		for _, n := range body.Docs {
			if _, ok := mldelivery.DocTypeByNum(n); !ok {
				JSONError(w, "неизвестный документ "+n, http.StatusBadRequest)
				return
			}
		}
		if st.FactsCount == 0 && st.Notes == "" {
			JSONError(w, "сначала соберите факты или добавьте заметки DS", http.StatusBadRequest)
			return
		}
		h.enqueueMLDelivery(w, r, mlDeliveryJobReq{ProjectID: projectID, Step: mlStepDocs, Docs: body.Docs, Provider: body.Provider, Model: body.Model}, user)

	case rest == "artifacts" && r.Method == http.MethodGet:
		facts, err := loadMLFacts(ctx, h.Pool, projectID)
		if err == nil {
			var docs []mldelivery.Doc
			if docs, err = loadMLDocs(ctx, h.Pool, projectID); err == nil {
				if facts == nil {
					facts = []mldelivery.Fact{}
				}
				quality, qerr := mlQuality(ctx, h.Pool, projectID, st, facts, docs)
				if qerr != nil {
					JSONError(w, "database error", http.StatusInternalServerError)
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"facts": facts, "docs": docs, "quality": quality})
				return
			}
		}
		slog.Error("ml-delivery: load artifacts", "project", projectID, "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)

	case strings.HasPrefix(rest, "docs/") && r.Method == http.MethodPut:
		num := strings.TrimPrefix(rest, "docs/")
		dt, ok := mldelivery.DocTypeByNum(num)
		var body struct {
			Markdown string `json:"markdown"`
		}
		if !ok || json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body) != nil || strings.TrimSpace(body.Markdown) == "" {
			JSONError(w, "нужен существующий документ и непустой текст", http.StatusBadRequest)
			return
		}
		st, err = editMLDoc(ctx, h.Pool, projectID, dt.Num, body.Markdown, user)
		if errors.Is(err, pgx.ErrNoRows) {
			JSONError(w, "документ ещё не создан", http.StatusNotFound)
			return
		}
		if err != nil {
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		docs, err := loadMLDocs(ctx, h.Pool, projectID)
		if err != nil {
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"state": st, "docs": docs})

	case rest == "tasks" && r.Method == http.MethodPost:
		var body struct {
			Provider string `json:"provider"`
			Model    string `json:"model"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
		if st.DocsVersion == 0 {
			JSONError(w, "сначала создайте документы", http.StatusBadRequest)
			return
		}
		h.enqueueMLDelivery(w, r, mlDeliveryJobReq{ProjectID: projectID, Step: mlStepTasks, Provider: body.Provider, Model: body.Model}, user)

	case rest == "tasks" && r.Method == http.MethodGet:
		h.mlTasksGet(ctx, w, projectID, st)

	case rest == "tasks/apply" && r.Method == http.MethodPost:
		var body struct {
			Keys []string `json:"keys"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&body) != nil {
			JSONError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		h.mlTasksApply(ctx, w, projectID, user, st, body.Keys)

	case (rest == "tasks/review" || rest == "tasks/unreview") && r.Method == http.MethodPost:
		if st.DSTasks == nil || st.DSTasks.AppliedAt == nil {
			JSONError(w, "DS-задачи ещё не применены к WBS", http.StatusBadRequest)
			return
		}
		st.EstimateReview = nil
		if rest == "tasks/review" {
			st.EstimateReview = &mldelivery.Approval{By: user, At: time.Now().UTC(), Version: st.DocsVersion}
		}
		if !h.saveMLState(ctx, w, projectID, &st, user) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"state": st, "rocketChatEnabled": cfg.Enabled()})

	case rest == "audit" && r.Method == http.MethodPost:
		h.enqueueMLDelivery(w, r, mlDeliveryJobReq{ProjectID: projectID, Step: mlStepAudit}, user)
	case rest == "gaps" && r.Method == http.MethodPost:
		p, _, err := loadPassport(ctx, h.Pool, projectID)
		if err != nil {
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		if p == nil || p.Runs == 0 {
			JSONError(w, "Сначала постройте паспорт PRD в Контроле архитектуры", http.StatusConflict)
			return
		}
		h.enqueueMLDelivery(w, r, mlDeliveryJobReq{ProjectID: projectID, Step: mlStepGaps}, user)

	case rest == "review" && r.Method == http.MethodPost:
		docs, err := loadMLDocs(ctx, h.Pool, projectID)
		if err != nil {
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		if err := mldelivery.ValidateDocSet(docs); err != nil {
			JSONError(w, err.Error(), http.StatusConflict)
			return
		}
		now := time.Now().UTC()
		st.DocsStatus, st.Approval = mldelivery.StatusInReview, nil
		if st.ReviewStartedAt == nil {
			st.ReviewStartedAt = &now
		}
		if !h.saveMLState(ctx, w, projectID, &st, user) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"state": st, "rocketChatEnabled": cfg.Enabled()})

	case rest == "approve" && r.Method == http.MethodPost:
		if st.DocsVersion == 0 {
			JSONError(w, "документы ещё не созданы", http.StatusBadRequest)
			return
		}
		docs, err := loadMLDocs(ctx, h.Pool, projectID)
		if err != nil {
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		if err := mldelivery.ValidateDocSet(docs); err != nil {
			JSONError(w, err.Error(), http.StatusConflict)
			return
		}
		st.DocsStatus, st.Stale, st.Approval = mldelivery.StatusApproved, false, &mldelivery.Approval{By: user, At: time.Now().UTC(), Version: st.DocsVersion}
		resp := map[string]any{"rocketChatEnabled": cfg.Enabled()}
		// Утверждение не зависит от вики: сбой публикации возвращаем отдельным полем wikiError.
		if wiki := SirinConfigFromEnv(); wiki.Enabled() {
			docs, _ := loadMLDocs(ctx, h.Pool, projectID)
			n, perr := publishToWiki(ctx, newOutlineClient(wiki), &st, docs, user, "")
			resp["wikiPublished"] = n
			if perr != nil {
				resp["wikiError"] = perr.Error()
			}
		}
		if n, note := syncMLFactsToPassport(ctx, h.Pool, projectID); note != "" {
			resp["passportNote"] = note
		} else {
			resp["passportFacts"] = n
		}
		if !h.saveMLState(ctx, w, projectID, &st, user) {
			return
		}
		resp["state"] = st
		writeJSON(w, http.StatusOK, resp)

	case rest == "publish" && r.Method == http.MethodPost:
		var body struct {
			ParentURL string `json:"parentUrl"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
		wiki := SirinConfigFromEnv()
		if !wiki.Enabled() {
			JSONError(w, "SalesWiki не настроен: задайте SALESWIKI_API_TOKEN", http.StatusServiceUnavailable)
			return
		}
		if st.DocsStatus != mldelivery.StatusApproved {
			JSONError(w, "публикуются только утверждённые документы", http.StatusBadRequest)
			return
		}
		docs, _ := loadMLDocs(ctx, h.Pool, projectID)
		n, perr := publishToWiki(ctx, newOutlineClient(wiki), &st, docs, user, body.ParentURL)
		if st.Wiki != nil { // при частичном сбое id созданных документов тоже сохраняем
			if !h.saveMLState(ctx, w, projectID, &st, user) {
				return
			}
		}
		if perr != nil {
			JSONError(w, fmt.Sprintf("%s (опубликовано: %d)", perr, n), http.StatusBadGateway)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"state": st, "rocketChatEnabled": cfg.Enabled(), "wikiPublished": n})

	case rest == "reopen" && r.Method == http.MethodPost:
		if st.DocsVersion > 0 {
			st.DocsStatus, st.Approval = mldelivery.StatusDraft, nil
		}
		if !h.saveMLState(ctx, w, projectID, &st, user) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"state": st, "rocketChatEnabled": cfg.Enabled()})

	default:
		JSONError(w, "not found", http.StatusNotFound)
	}
}

// saveMLState дописывает служебные поля и сохраняет; false — ответ с ошибкой уже отправлен.
func (h *ProjectHandler) saveMLState(ctx context.Context, w http.ResponseWriter, projectID string, st *mldelivery.State, user string) bool {
	st.Version, st.UpdatedBy, st.UpdatedAt = 1, user, time.Now().UTC()
	if err := saveMLDelivery(ctx, h.Pool, projectID, *st, st.DocsVersion); err != nil {
		if errors.Is(err, errMLRevision) {
			JSONError(w, err.Error(), http.StatusConflict)
			return false
		}
		slog.Error("ml-delivery: save state", "project", projectID, "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return false
	}
	return true
}

// mlMaxNotes — предел заметок DS в символах.
const mlMaxNotes = 20000

func (h *ProjectHandler) enqueueMLDelivery(w http.ResponseWriter, r *http.Request, req mlDeliveryJobReq, user string) {
	if h.JobManager == nil {
		JSONError(w, "очередь задач недоступна", http.StatusServiceUnavailable)
		return
	}
	payload, _ := json.Marshal(req)
	job, err := h.JobManager.Enqueue(r.Context(), jobs.JobMLDelivery, user, "", payload)
	if err != nil {
		slog.Error("enqueue ml_delivery", "project", req.ProjectID, "step", req.Step, "error", err)
		JSONError(w, "failed to create job", http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"jobId": job.ID, "position": job.Position, "status": job.Status})
}
