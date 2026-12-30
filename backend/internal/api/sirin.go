package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"arcspace/backend/internal/auth"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PRD из Сирин — PRD в SalesWiki (Outline), единственном источнике правды по
// скоупу на пресейле (ADR-035). Кнопка «Обновить» в списке «Из Сирин»
// синхронизирует документы-PRD, изменённые не раньше даты отсечки
// (SIRIN_SYNC_SINCE, по умолчанию 2026-09-06; более старые не трогаем): новые
// добавляются, изменённые обновляются до новой ревизии. Анализа нет —
// пользователь выбирает PRD из списка на стартовом экране, текст попадает в
// поле PRD, а выбранная ревизия фиксируется в проекте (prdSource) при анализе.
//
// Личная дата: пользователь может задать свою дату отсечки (таблица
// sirin_user_since) — тогда «Обновить» забирает PRD с его даты, а список
// показывает ему документы с его даты. Остальные видят список с общей даты.

const sirinDefaultSince = "2026-09-06"

// SirinConfig — настройки из окружения.
type SirinConfig struct {
	URL         string         // SALESWIKI_URL
	Token       string         // SALESWIKI_API_TOKEN
	Since       time.Time      // SIRIN_SYNC_SINCE (YYYY-MM-DD, UTC)
	TitleFilter *regexp.Regexp // SIRIN_TITLE_FILTER — какие документы считать PRD
}

func SirinConfigFromEnv() SirinConfig {
	cfg := SirinConfig{
		URL:   strings.TrimRight(strings.TrimSpace(os.Getenv("SALESWIKI_URL")), "/"),
		Token: strings.TrimSpace(os.Getenv("SALESWIKI_API_TOKEN")),
	}
	if cfg.URL == "" {
		cfg.URL = "https://saleswiki.raftds.com"
	}
	since := strings.TrimSpace(os.Getenv("SIRIN_SYNC_SINCE"))
	if since == "" {
		since = sirinDefaultSince
	}
	if t, err := time.Parse("2006-01-02", since); err == nil {
		cfg.Since = t.UTC()
	} else {
		cfg.Since, _ = time.Parse("2006-01-02", sirinDefaultSince)
	}
	filter := strings.TrimSpace(os.Getenv("SIRIN_TITLE_FILTER"))
	if filter == "" {
		filter = `(?i)\bPRD\b`
	}
	if re, err := regexp.Compile(filter); err == nil {
		cfg.TitleFilter = re
	} else {
		cfg.TitleFilter = regexp.MustCompile(`(?i)\bPRD\b`)
	}
	return cfg
}

func (c SirinConfig) Enabled() bool { return c.URL != "" && c.Token != "" }

// ─── Клиент Outline ──────────────────────────────────────────────────────────

type outlineDoc struct {
	ID               string     `json:"id"`
	URL              string     `json:"url"`
	Title            string     `json:"title"`
	Text             string     `json:"text"`
	Revision         int        `json:"revision"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	PublishedAt      *time.Time `json:"publishedAt"`
	ArchivedAt       *time.Time `json:"archivedAt"`
	DeletedAt        *time.Time `json:"deletedAt"`
	Template         bool       `json:"template"`
	CollectionID     string     `json:"collectionId"`
	ParentDocumentID string     `json:"parentDocumentId"`
}

type outlineClient struct {
	cfg  SirinConfig
	http *http.Client
}

func newOutlineClient(cfg SirinConfig) *outlineClient {
	return &outlineClient{cfg: cfg, http: &http.Client{Timeout: 60 * time.Second}}
}

func (c *outlineClient) call(ctx context.Context, method string, body any, out any) error {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.URL+"/api/"+method, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("SalesWiki %s: %w", method, err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("SalesWiki %s: HTTP %d: %s", method, resp.StatusCode, truncate(strings.TrimSpace(string(data)), 300))
	}
	return json.Unmarshal(data, out)
}

// changedSince — опубликованные документы, изменённые не раньше since
// (documents.list по убыванию updatedAt, постранично до отсечки).
func (c *outlineClient) changedSince(ctx context.Context, since time.Time) ([]outlineDoc, error) {
	const page = 100
	var out []outlineDoc
	for offset := 0; offset < 10000; offset += page {
		var resp struct {
			Data []outlineDoc `json:"data"`
		}
		if err := c.call(ctx, "documents.list", map[string]any{"sort": "updatedAt", "direction": "DESC", "limit": page, "offset": offset}, &resp); err != nil {
			return nil, err
		}
		for _, d := range resp.Data {
			if d.UpdatedAt.Before(since) {
				return out, nil
			}
			out = append(out, d)
		}
		if len(resp.Data) < page {
			break
		}
	}
	return out, nil
}

// latestRevisionID — id последней ревизии документа (фиксируется в проекте).
func (c *outlineClient) latestRevisionID(ctx context.Context, docID string) string {
	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.call(ctx, "revisions.list", map[string]any{"documentId": docID, "limit": 1}, &resp); err != nil || len(resp.Data) == 0 {
		return ""
	}
	return resp.Data[0].ID
}

// ─── Синхронизированные документы ────────────────────────────────────────────

// SirinDocument — PRD из Сирин, сохранённый в ArcSpace.
type SirinDocument struct {
	DocumentID string    `json:"documentId"`
	Title      string    `json:"title"`
	URL        string    `json:"url"`
	Revision   int       `json:"revision"`
	UpdatedAt  time.Time `json:"updatedAt"`
	SyncedAt   time.Time `json:"syncedAt"`
	Chars      int       `json:"chars"`
	Text       string    `json:"text,omitempty"`
}

// SirinSyncResult — итог синхронизации.
type SirinSyncResult struct {
	Since     string `json:"since"`
	Created   int    `json:"created"`
	Updated   int    `json:"updated"`
	Unchanged int    `json:"unchanged"`
}

// sirinSelect — какие документы синхронизировать: PRD по названию,
// опубликованные, не архивные и не шаблоны, с непустым текстом.
func sirinSelect(cfg SirinConfig, d outlineDoc) bool {
	return cfg.TitleFilter.MatchString(d.Title) && !d.Template && d.ArchivedAt == nil &&
		d.PublishedAt != nil && len(strings.TrimSpace(d.Text)) >= 50 &&
		!strings.HasPrefix(strings.TrimSpace(d.Text), mlWikiMarker) // документы ML Delivery Pipeline из ArcSpace — не PRD, даже если в названии есть «PRD»
}

// syncSirin — PRD, изменённые с даты отсечки, в таблицу sirin_documents:
// новые добавляются, изменённые обновляются (новая ревизия), остальное не трогается.
func syncSirin(ctx context.Context, pool *pgxpool.Pool, client *outlineClient, since time.Time) (*SirinSyncResult, error) {
	docs, err := client.changedSince(ctx, since)
	if err != nil {
		return nil, err
	}
	res := &SirinSyncResult{Since: since.Format("2006-01-02")}
	for _, d := range docs {
		if !sirinSelect(client.cfg, d) {
			continue
		}
		var stored time.Time
		err := pool.QueryRow(ctx, `SELECT doc_updated_at FROM sirin_documents WHERE document_id=$1`, d.ID).Scan(&stored)
		switch {
		case err == nil && !d.UpdatedAt.After(stored):
			res.Unchanged++
			continue
		case err == nil:
			res.Updated++
		case err == pgx.ErrNoRows:
			res.Created++
		default:
			return nil, err
		}
		if _, err := pool.Exec(ctx,
			`INSERT INTO sirin_documents (document_id, title, url, text, revision, revision_id, doc_updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)
			 ON CONFLICT (document_id) DO UPDATE SET title=$2, url=$3, text=$4, revision=$5, revision_id=$6, doc_updated_at=$7, synced_at=NOW()`,
			d.ID, d.Title, client.cfg.URL+d.URL, d.Text, d.Revision, client.latestRevisionID(ctx, d.ID), d.UpdatedAt); err != nil {
			return nil, err
		}
	}
	slog.Info("sirin sync", "since", res.Since, "created", res.Created, "updated", res.Updated, "unchanged", res.Unchanged)
	return res, nil
}

// listSirinDocuments — документы, изменённые не раньше since (дата пользователя
// или общая): ранние PRD, загруженные кем-то по своей дате, другим не видны.
func listSirinDocuments(ctx context.Context, pool *pgxpool.Pool, since time.Time) ([]SirinDocument, error) {
	rows, err := pool.Query(ctx,
		`SELECT document_id, title, url, revision, doc_updated_at, synced_at, char_length(text)
		 FROM sirin_documents WHERE doc_updated_at >= $1 ORDER BY doc_updated_at DESC LIMIT 500`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SirinDocument{}
	for rows.Next() {
		var d SirinDocument
		if err := rows.Scan(&d.DocumentID, &d.Title, &d.URL, &d.Revision, &d.UpdatedAt, &d.SyncedAt, &d.Chars); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// SirinSource — источник PRD для проекта: документ и зафиксированная ревизия.
func (d SirinDocument) source(revisionID string) *PrdSource {
	return &PrdSource{UploadedAt: time.Now().UTC(), System: "sirin", DocumentID: d.DocumentID, Title: d.Title,
		URL: d.URL, Revision: d.Revision, RevisionID: revisionID, DocUpdated: d.UpdatedAt.UTC()}
}

// sirinUserSince — личная дата отсечки пользователя (nil — общая).
func sirinUserSince(ctx context.Context, pool *pgxpool.Pool, email string) (*time.Time, error) {
	var t time.Time
	err := pool.QueryRow(ctx, `SELECT since FROM sirin_user_since WHERE email=$1`, email).Scan(&t)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return &t, nil
}

// sirinMinSince — раньше этой даты синхронизировать не даём: SalesWiki
// читается постранично от новых к старым, слишком ранняя дата — тысячи документов.
var sirinMinSince = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

// parseSirinSince — YYYY-MM-DD не раньше sirinMinSince и не позже сегодняшнего дня.
func parseSirinSince(s string, now time.Time) (time.Time, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return time.Time{}, errors.New("дата в формате ГГГГ-ММ-ДД")
	}
	if t.Before(sirinMinSince) {
		return time.Time{}, fmt.Errorf("дата не раньше %s", sirinMinSince.Format("02.01.2006"))
	}
	if t.After(now.UTC()) {
		return time.Time{}, errors.New("дата не может быть в будущем")
	}
	return t, nil
}

// sirinLockKey — advisory-блокировка: одна синхронизация за раз.
const sirinLockKey = 35035

// sirinTitle — название проекта из заголовка документа: без префикса «PRD:».
func sirinTitle(title string) string {
	if t := strings.TrimSpace(sirinTitlePrefix.ReplaceAllString(title, "")); t != "" {
		return t
	}
	return strings.TrimSpace(title)
}

var sirinTitlePrefix = regexp.MustCompile(`(?i)^\s*PRD\s*[:\-—–]\s*`)

// SirinHandler — /api/sirin (статус), PUT /api/sirin/since {since} (личная
// дата, пусто — общая), POST /api/sirin/sync (обновить из SalesWiki с даты
// пользователя), GET /api/sirin/documents (список с даты пользователя),
// GET /api/sirin/documents/{id} (текст и источник для стартового экрана).
func SirinHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg := SirinConfigFromEnv()
		path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/sirin"), "/")
		parts := strings.Split(path, "/")
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
		defer cancel()
		email := strings.ToLower(strings.TrimSpace(auth.ContextEmail(r.Context())))
		var userSince *time.Time
		if email != "" && r.Method != http.MethodPut {
			var err error
			if userSince, err = sirinUserSince(ctx, pool, email); err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
		}
		since := cfg.Since
		if userSince != nil {
			since = *userSince
		}
		switch {
		case path == "" && r.Method == http.MethodGet:
			var last *time.Time
			_ = pool.QueryRow(ctx, `SELECT max(synced_at) FROM sirin_documents`).Scan(&last)
			writeSirinStatus(w, cfg, userSince, last)
		case path == "since" && r.Method == http.MethodPut:
			if email == "" {
				JSONError(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			var body struct {
				Since string `json:"since"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
				JSONError(w, "invalid JSON", http.StatusBadRequest)
				return
			}
			if strings.TrimSpace(body.Since) == "" {
				if _, err := pool.Exec(ctx, `DELETE FROM sirin_user_since WHERE email=$1`, email); err != nil {
					JSONError(w, "database error", http.StatusInternalServerError)
					return
				}
				writeSirinStatus(w, cfg, nil, nil)
				return
			}
			t, err := parseSirinSince(body.Since, time.Now())
			if err != nil {
				JSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
			if _, err := pool.Exec(ctx,
				`INSERT INTO sirin_user_since (email, since) VALUES ($1, $2)
				 ON CONFLICT (email) DO UPDATE SET since=$2, updated_at=NOW()`, email, t); err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			slog.Info("sirin user since", "email", email, "since", t.Format("2006-01-02"))
			writeSirinStatus(w, cfg, &t, nil)
		case path == "sync" && r.Method == http.MethodPost:
			if !cfg.Enabled() {
				JSONError(w, "Сирин не подключён: задайте SALESWIKI_API_TOKEN", http.StatusServiceUnavailable)
				return
			}
			conn, err := pool.Acquire(ctx)
			if err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			defer conn.Release()
			var locked bool
			if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, sirinLockKey).Scan(&locked); err != nil || !locked {
				JSONError(w, "синхронизация уже идёт", http.StatusConflict)
				return
			}
			defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, sirinLockKey) }()
			res, err := syncSirin(ctx, pool, newOutlineClient(cfg), since)
			if err != nil {
				slog.Warn("sirin sync", "error", err)
				JSONError(w, "синхронизация с Сирин не удалась: "+truncate(err.Error(), 300), http.StatusBadGateway)
				return
			}
			writeJSON(w, http.StatusOK, res)
		case path == "documents" && r.Method == http.MethodGet:
			docs, err := listSirinDocuments(ctx, pool, since)
			if err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"since": since.Format("2006-01-02"), "documents": docs})
		case len(parts) == 2 && parts[0] == "documents" && r.Method == http.MethodGet:
			var d SirinDocument
			var revisionID string
			err := pool.QueryRow(ctx,
				`SELECT document_id, title, url, revision, doc_updated_at, synced_at, char_length(text), text, revision_id
				 FROM sirin_documents WHERE document_id=$1`, parts[1]).
				Scan(&d.DocumentID, &d.Title, &d.URL, &d.Revision, &d.UpdatedAt, &d.SyncedAt, &d.Chars, &d.Text, &revisionID)
			if err != nil {
				JSONError(w, "document not found", http.StatusNotFound)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"document": d, "projectTitle": sirinTitle(d.Title), "source": d.source(revisionID)})
		default:
			JSONError(w, "not found", http.StatusNotFound)
		}
	}
}

// writeSirinStatus — since: действующая дата пользователя; defaultSince —
// общая (SIRIN_SYNC_SINCE); userSince — личная или пусто.
func writeSirinStatus(w http.ResponseWriter, cfg SirinConfig, userSince, last *time.Time) {
	st := map[string]any{"enabled": cfg.Enabled(), "url": cfg.URL, "since": cfg.Since.Format("2006-01-02"),
		"defaultSince": cfg.Since.Format("2006-01-02"), "userSince": nil, "lastSync": last}
	if userSince != nil {
		st["since"], st["userSince"] = userSince.Format("2006-01-02"), userSince.Format("2006-01-02")
	}
	writeJSON(w, http.StatusOK, st)
}
