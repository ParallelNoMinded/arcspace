package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"arcspace/backend/internal/auth"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Обратная связь по ArcSpace (ADR-047) и бэклог обращений (ADR-048):
//
//	POST  /api/feedback                       — отправить обращение (developer+)
//	GET   /api/feedback                       — мои обращения и их статус (developer+)
//	GET   /api/admin/feedback?status=         — список и счётчики по статусам (admin)
//	GET   /api/admin/feedback/{id}/screenshot — скриншот обращения (admin)
//	PATCH /api/admin/feedback/{id}            — {status,note,area,priority,assignee} (admin)

// Типы, статусы, разделы продукта и приоритеты обращений. «new» — входящие
// (ждут сортировки), «backlog» — принято в бэклог.
var (
	FeedbackKinds      = []string{"idea", "bug", "ux"}
	FeedbackStatuses   = []string{"new", "backlog", "in_progress", "done", "rejected"}
	FeedbackAreas      = []string{"start", "schemas", "control", "packages", "chat", "calc", "projects", "monitoring", "admin", "header", "other"}
	FeedbackPriorities = []string{"critical", "high", "medium", "low"}
)

const (
	feedbackMaxText       = 5000
	feedbackMaxScreenshot = 3 << 20 // 3 МБ после декодирования
	feedbackMaxBody       = 5 << 20
)

// Feedback — обращение в списке админа (без байтов скриншота).
type Feedback struct {
	ID            string `json:"id"`
	Author        string `json:"author"`
	Kind          string `json:"kind"`
	Text          string `json:"text"`
	Page          string `json:"page"`
	ProjectID     string `json:"projectId"`
	ProjectTitle  string `json:"projectTitle"`
	HasScreenshot bool   `json:"hasScreenshot"`
	Status        string `json:"status"`
	Area          string `json:"area"`
	Priority      string `json:"priority"`
	Assignee      string `json:"assignee"`
	AdminNote     string `json:"adminNote"`
	UpdatedBy     string `json:"updatedBy"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

func oneOf(v string, list []string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// decodeScreenshot — data URL PNG/JPEG → байты и тип; пустая строка — без скриншота.
func decodeScreenshot(dataURL string) ([]byte, string, error) {
	if dataURL == "" {
		return nil, "", nil
	}
	head, data, ok := strings.Cut(dataURL, ",")
	if !ok || !strings.HasSuffix(head, ";base64") {
		return nil, "", errors.New("скриншот: ожидается data URL в base64")
	}
	mime := strings.TrimSuffix(strings.TrimPrefix(head, "data:"), ";base64")
	if mime != "image/png" && mime != "image/jpeg" {
		return nil, "", errors.New("скриншот: поддерживаются PNG и JPEG")
	}
	if base64.StdEncoding.DecodedLen(len(data)) > feedbackMaxScreenshot+3 {
		return nil, "", errors.New("скриншот больше 3 МБ")
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, "", errors.New("скриншот: некорректный base64")
	}
	// Сигнатура должна совпадать с заявленным типом.
	if (mime == "image/png" && !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n"))) ||
		(mime == "image/jpeg" && !bytes.HasPrefix(raw, []byte{0xFF, 0xD8, 0xFF})) {
		return nil, "", errors.New("скриншот: содержимое не совпадает с типом")
	}
	return raw, mime, nil
}

// FeedbackSubmitHandler — POST /api/feedback (отправить), GET — свои обращения.
func FeedbackSubmitHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost && r.Method != http.MethodGet {
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		email := strings.ToLower(strings.TrimSpace(auth.ContextEmail(r.Context())))
		if email == "" {
			JSONError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			listMyFeedback(w, r, pool, email)
			return
		}
		var body struct {
			Kind         string `json:"kind"`
			Text         string `json:"text"`
			Page         string `json:"page"`
			ProjectID    string `json:"projectId"`
			ProjectTitle string `json:"projectTitle"`
			Screenshot   string `json:"screenshot"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, feedbackMaxBody)).Decode(&body); err != nil {
			JSONError(w, "некорректный запрос или слишком большой скриншот", http.StatusBadRequest)
			return
		}
		text := strings.TrimSpace(body.Text)
		switch {
		case !oneOf(body.Kind, FeedbackKinds):
			JSONError(w, "kind: idea|bug|ux", http.StatusBadRequest)
			return
		case text == "":
			JSONError(w, "опишите идею или проблему", http.StatusBadRequest)
			return
		case len([]rune(text)) > feedbackMaxText:
			JSONError(w, "текст длиннее 5000 символов", http.StatusBadRequest)
			return
		}
		shot, shotType, err := decodeScreenshot(body.Screenshot)
		if err != nil {
			JSONError(w, err.Error(), http.StatusBadRequest)
			return
		}
		var id string
		err = pool.QueryRow(r.Context(), `
			INSERT INTO feedback (author, kind, text, page, project_id, project_title, screenshot, screenshot_type)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`,
			email, body.Kind, text, clip(strings.TrimSpace(body.Page), 500),
			clip(strings.TrimSpace(body.ProjectID), 200), clip(strings.TrimSpace(body.ProjectTitle), 300),
			shot, shotType).Scan(&id)
		if err != nil {
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"id": id})
	}
}

// AdminFeedbackHandler — список, скриншот и смена статуса для админа.
func AdminFeedbackHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/feedback"), "/")
		id, sub, _ := strings.Cut(path, "/")
		switch {
		case path == "" && r.Method == http.MethodGet:
			listFeedback(w, r, pool)
		case id != "" && sub == "screenshot" && r.Method == http.MethodGet:
			feedbackScreenshot(w, r, pool, id)
		case id != "" && sub == "" && r.Method == http.MethodPatch:
			patchFeedback(w, r, pool, id)
		default:
			JSONError(w, "not found", http.StatusNotFound)
		}
	}
}

const feedbackCols = `id::text, author, kind, text, page, project_id, project_title,
	screenshot IS NOT NULL, status, area, priority, assignee, admin_note, updated_by, created_at, updated_at`

// feedbackOrder — бэклог по приоритету, внутри приоритета новые сверху.
const feedbackOrder = `ORDER BY CASE priority WHEN 'critical' THEN 0 WHEN 'high' THEN 1
	WHEN 'medium' THEN 2 WHEN 'low' THEN 3 ELSE 4 END, created_at DESC`

func scanFeedback(row pgx.Row) (Feedback, error) {
	var f Feedback
	var created, updated time.Time
	err := row.Scan(&f.ID, &f.Author, &f.Kind, &f.Text, &f.Page, &f.ProjectID, &f.ProjectTitle,
		&f.HasScreenshot, &f.Status, &f.Area, &f.Priority, &f.Assignee, &f.AdminNote, &f.UpdatedBy, &created, &updated)
	f.CreatedAt, f.UpdatedAt = created.UTC().Format(time.RFC3339), updated.UTC().Format(time.RFC3339)
	return f, err
}

func listFeedback(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	status := r.URL.Query().Get("status")
	if status != "" && !oneOf(status, FeedbackStatuses) {
		JSONError(w, "status: "+strings.Join(FeedbackStatuses, "|"), http.StatusBadRequest)
		return
	}
	rows, err := pool.Query(r.Context(), `SELECT `+feedbackCols+` FROM feedback
		WHERE $1 = '' OR status = $1 `+feedbackOrder+` LIMIT 500`, status)
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	items := []Feedback{}
	for rows.Next() {
		f, err := scanFeedback(rows)
		if err != nil {
			rows.Close()
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		items = append(items, f)
	}
	rows.Close()
	counts := map[string]int{}
	for _, s := range FeedbackStatuses {
		counts[s] = 0
	}
	crow, err := pool.Query(r.Context(), `SELECT status, count(*) FROM feedback GROUP BY status`)
	if err == nil {
		for crow.Next() {
			var s string
			var n int
			if crow.Scan(&s, &n) == nil {
				counts[s] = n
			}
		}
		crow.Close()
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "counts": counts})
}

// listMyFeedback — обращения автора: где они в бэклоге (статус, раздел,
// приоритет). Заметка админа автору не показывается.
func listMyFeedback(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, email string) {
	rows, err := pool.Query(r.Context(), `SELECT `+feedbackCols+` FROM feedback
		WHERE author = $1 ORDER BY created_at DESC LIMIT 200`, email)
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	items := []Feedback{}
	for rows.Next() {
		f, err := scanFeedback(rows)
		if err != nil {
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		f.AdminNote, f.UpdatedBy = "", ""
		items = append(items, f)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func feedbackScreenshot(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, id string) {
	var data []byte
	var typ string
	err := pool.QueryRow(r.Context(), `SELECT screenshot, screenshot_type FROM feedback WHERE id::text = $1`, id).Scan(&data, &typ)
	if err != nil || data == nil {
		JSONError(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	// осознанно игнорируем: запись ответа клиенту — ошибку вернуть некуда.
	_, _ = w.Write(data)
}

func patchFeedback(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, id string) {
	var body struct {
		Status   *string `json:"status"`
		Note     *string `json:"note"`
		Area     *string `json:"area"`
		Priority *string `json:"priority"`
		Assignee *string `json:"assignee"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
		JSONError(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if body.Status == nil && body.Note == nil && body.Area == nil && body.Priority == nil && body.Assignee == nil {
		JSONError(w, "status, note, area, priority or assignee required", http.StatusBadRequest)
		return
	}
	// Пустые area и priority — «не задано».
	switch {
	case body.Status != nil && !oneOf(*body.Status, FeedbackStatuses):
		JSONError(w, "status: "+strings.Join(FeedbackStatuses, "|"), http.StatusBadRequest)
		return
	case body.Area != nil && *body.Area != "" && !oneOf(*body.Area, FeedbackAreas):
		JSONError(w, "area: "+strings.Join(FeedbackAreas, "|"), http.StatusBadRequest)
		return
	case body.Priority != nil && *body.Priority != "" && !oneOf(*body.Priority, FeedbackPriorities):
		JSONError(w, "priority: "+strings.Join(FeedbackPriorities, "|"), http.StatusBadRequest)
		return
	}
	trimmed := func(p *string, n int) *string {
		if p == nil {
			return nil
		}
		v := clip(strings.TrimSpace(*p), n)
		return &v
	}
	note := trimmed(body.Note, 2000)
	assignee := trimmed(body.Assignee, 200)
	if assignee != nil {
		*assignee = strings.ToLower(*assignee)
	}
	email := strings.ToLower(strings.TrimSpace(auth.ContextEmail(r.Context())))
	f, err := scanFeedback(pool.QueryRow(r.Context(), `
		UPDATE feedback SET status = COALESCE($2, status), admin_note = COALESCE($3, admin_note),
			area = COALESCE($5, area), priority = COALESCE($6, priority), assignee = COALESCE($7, assignee),
			updated_by = $4, updated_at = NOW()
		WHERE id::text = $1 RETURNING `+feedbackCols, id, body.Status, note, email, body.Area, body.Priority, assignee))
	if errors.Is(err, pgx.ErrNoRows) {
		JSONError(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, f)
}
