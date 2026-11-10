package api

// ML Delivery Pipeline проекта (docs/estimation-automation, ADR-061): флаг DS-части,
// ссылка на тред Opportunity в Rocket Chat и его загрузка. Состояние лежит в
// saved_projects.result.mlDelivery, текст треда — в таблице ml_delivery_sources.
//
//   GET  /api/projects/{id}/ml-delivery               — состояние и признак «Rocket Chat настроен»
//   PUT  /api/projects/{id}/ml-delivery               — {hasDS?, threadUrl?}
//   POST /api/projects/{id}/ml-delivery/thread/fetch  — {ref?} загрузить тред (ссылка из состояния, если ref пуст)

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/mldelivery"

	"github.com/jackc/pgx/v5/pgxpool"
)

func loadMLDelivery(ctx context.Context, pool *pgxpool.Pool, projectID string) (mldelivery.State, error) {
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

func saveMLDelivery(ctx context.Context, pool *pgxpool.Pool, projectID string, st mldelivery.State) error {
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
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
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

	default:
		JSONError(w, "not found", http.StatusNotFound)
	}
}

// saveMLState дописывает служебные поля и сохраняет; false — ответ с ошибкой уже отправлен.
func (h *ProjectHandler) saveMLState(ctx context.Context, w http.ResponseWriter, projectID string, st *mldelivery.State, user string) bool {
	st.Version, st.UpdatedBy, st.UpdatedAt = 1, user, time.Now().UTC()
	if err := saveMLDelivery(ctx, h.Pool, projectID, *st); err != nil {
		slog.Error("ml-delivery: save state", "project", projectID, "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return false
	}
	return true
}
