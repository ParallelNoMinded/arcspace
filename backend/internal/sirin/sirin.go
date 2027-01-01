// Package sirin — интеграция с Сирин (SalesWiki/Outline): PRD-документы
// как источник требований (ADR-035).
//
// Пакет не знает об HTTP-адаптерах и доменных типах ArcSpace: конфиг из
// окружения, клиент Outline, синхронизация в таблицу sirin_documents.
package sirin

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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultSince = "2026-09-06"

// MLWikiMarker открывает текст каждого опубликованного документа ML Delivery
// Pipeline. По нему Сирин пропускает эти документы: они не PRD, даже если в
// названии есть «PRD».
const MLWikiMarker = "> ML Delivery Pipeline, версия"

// Config — настройки из окружения.
type Config struct {
	URL         string         // SALESWIKI_URL
	Token       string         // SALESWIKI_API_TOKEN
	Since       time.Time      // SIRIN_SYNC_SINCE (YYYY-MM-DD, UTC)
	TitleFilter *regexp.Regexp // SIRIN_TITLE_FILTER — какие документы считать PRD
}

// ConfigFromEnv читает настройки из переменных окружения.
func ConfigFromEnv() Config {
	cfg := Config{
		URL:   strings.TrimRight(strings.TrimSpace(os.Getenv("SALESWIKI_URL")), "/"),
		Token: strings.TrimSpace(os.Getenv("SALESWIKI_API_TOKEN")),
	}
	if cfg.URL == "" {
		cfg.URL = "https://saleswiki.raftds.com"
	}
	since := strings.TrimSpace(os.Getenv("SIRIN_SYNC_SINCE"))
	if since == "" {
		since = defaultSince
	}
	if t, err := time.Parse("2006-01-02", since); err == nil {
		cfg.Since = t.UTC()
	} else {
		// осознанно игнорируем: разбор строки — при ошибке остаётся значение по умолчанию.
		cfg.Since, _ = time.Parse("2006-01-02", defaultSince)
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

// Enabled — заданы URL и токен.
func (c Config) Enabled() bool { return c.URL != "" && c.Token != "" }

// ─── Клиент Outline ──────────────────────────────────────────────────────────

// Doc — документ Outline (ответ documents.list / documents.info).
type Doc struct {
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

// Node — узел дерева документов коллекции (collections.documents).
type Node struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Children []Node `json:"children"`
}

// Client — клиент Outline API (SalesWiki).
type Client struct {
	Cfg  Config
	HTTP *http.Client
}

// NewClient создаёт клиент Outline.
func NewClient(cfg Config) *Client {
	return &Client{Cfg: cfg, HTTP: &http.Client{Timeout: 60 * time.Second}}
}

// Call — запрос к /api/{method} с Bearer-токеном.
func (c *Client) Call(ctx context.Context, method string, body any, out any) error {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Cfg.URL+"/api/"+method, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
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

// DocumentInfo — documents.info по id или urlId.
func (c *Client) DocumentInfo(ctx context.Context, id string) (Doc, error) {
	var r struct {
		Data Doc `json:"data"`
	}
	err := c.Call(ctx, "documents.info", map[string]any{"id": id}, &r)
	return r.Data, err
}

// CreateChildDocument создаёт Markdown-документ внутри родителя; коллекцию берёт у родителя.
func (c *Client) CreateChildDocument(ctx context.Context, parentID, title, text string, publish bool) (Doc, error) {
	parent, err := c.DocumentInfo(ctx, parentID)
	if err != nil {
		return Doc{}, fmt.Errorf("parent document: %w", err)
	}
	var r struct {
		Data Doc `json:"data"`
	}
	err = c.Call(ctx, "documents.create", map[string]any{
		"title": title, "text": text, "collectionId": parent.CollectionID, "parentDocumentId": parent.ID, "publish": publish,
	}, &r)
	return r.Data, err
}

// UpdateDocument заменяет заголовок и текст документа.
func (c *Client) UpdateDocument(ctx context.Context, id, title, text string, publish bool) (Doc, error) {
	var r struct {
		Data Doc `json:"data"`
	}
	err := c.Call(ctx, "documents.update", map[string]any{"id": id, "title": title, "text": text, "publish": publish}, &r)
	return r.Data, err
}

// MoveDocument переносит документ внутрь другого документа той же коллекции.
func (c *Client) MoveDocument(ctx context.Context, id, parentID string) error {
	parent, err := c.DocumentInfo(ctx, parentID)
	if err != nil {
		return fmt.Errorf("parent document: %w", err)
	}
	var r map[string]any
	return c.Call(ctx, "documents.move", map[string]any{"id": id, "collectionId": parent.CollectionID, "parentDocumentId": parent.ID}, &r)
}

// DeleteDocument — по умолчанию в корзину SalesWiki (permanent=false).
func (c *Client) DeleteDocument(ctx context.Context, id string, permanent bool) error {
	var r map[string]any
	return c.Call(ctx, "documents.delete", map[string]any{"id": id, "permanent": permanent}, &r)
}

// CollectionIDByName — id коллекции по названию.
// shortcut: читается первая страница (100 коллекций), при большем числе нужна пагинация.
func (c *Client) CollectionIDByName(ctx context.Context, name string) (string, error) {
	var r struct {
		Data []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := c.Call(ctx, "collections.list", map[string]any{"limit": 100}, &r); err != nil {
		return "", err
	}
	for _, col := range r.Data {
		if strings.EqualFold(strings.TrimSpace(col.Name), strings.TrimSpace(name)) {
			return col.ID, nil
		}
	}
	return "", fmt.Errorf("collection %q not found", name)
}

// RootDocByTitle ищет документ верхнего уровня коллекции по точному заголовку
// (без учёта регистра и пробелов по краям). Пусто, если не найден.
// shortcut: вложенные документы не ищутся: папки Opportunity лежат в корне «Presale materials».
func (c *Client) RootDocByTitle(ctx context.Context, collectionID, title string) (Node, bool, error) {
	var r struct {
		Data []Node `json:"data"`
	}
	if err := c.Call(ctx, "collections.documents", map[string]any{"id": collectionID}, &r); err != nil {
		return Node{}, false, err
	}
	for _, n := range r.Data {
		if strings.EqualFold(strings.TrimSpace(n.Title), strings.TrimSpace(title)) {
			return n, true, nil
		}
	}
	return Node{}, false, nil
}

// ChangedSince — опубликованные документы, изменённые не раньше since
// (documents.list по убыванию updatedAt, постранично до отсечки).
func (c *Client) ChangedSince(ctx context.Context, since time.Time) ([]Doc, error) {
	const page = 100
	var out []Doc
	for offset := 0; offset < 10000; offset += page {
		var resp struct {
			Data []Doc `json:"data"`
		}
		if err := c.Call(ctx, "documents.list", map[string]any{"sort": "updatedAt", "direction": "DESC", "limit": page, "offset": offset}, &resp); err != nil {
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

// LatestRevisionID — id последней ревизии документа (фиксируется в проекте).
func (c *Client) LatestRevisionID(ctx context.Context, docID string) string {
	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.Call(ctx, "revisions.list", map[string]any{"documentId": docID, "limit": 1}, &resp); err != nil || len(resp.Data) == 0 {
		return ""
	}
	return resp.Data[0].ID
}

// ─── Синхронизированные документы ────────────────────────────────────────────

// Document — PRD из Сирин, сохранённый в ArcSpace.
type Document struct {
	DocumentID string    `json:"documentId"`
	Title      string    `json:"title"`
	URL        string    `json:"url"`
	Revision   int       `json:"revision"`
	UpdatedAt  time.Time `json:"updatedAt"`
	SyncedAt   time.Time `json:"syncedAt"`
	Chars      int       `json:"chars"`
	Text       string    `json:"text,omitempty"`
}

// SyncResult — итог синхронизации.
type SyncResult struct {
	Since     string `json:"since"`
	Created   int    `json:"created"`
	Updated   int    `json:"updated"`
	Unchanged int    `json:"unchanged"`
}

// Select — какие документы синхронизировать: PRD по названию, опубликованные,
// не архивные и не шаблоны, с непустым текстом.
func Select(cfg Config, d Doc) bool {
	return cfg.TitleFilter.MatchString(d.Title) && !d.Template && d.ArchivedAt == nil &&
		d.PublishedAt != nil && len(strings.TrimSpace(d.Text)) >= 50 &&
		!strings.HasPrefix(strings.TrimSpace(d.Text), MLWikiMarker)
}

// Sync — PRD, изменённые с даты отсечки, в таблицу sirin_documents:
// новые добавляются, изменённые обновляются (новая ревизия), остальное не трогается.
func Sync(ctx context.Context, pool *pgxpool.Pool, cfg Config, since time.Time) (*SyncResult, error) {
	client := NewClient(cfg)
	docs, err := client.ChangedSince(ctx, since)
	if err != nil {
		return nil, err
	}
	res := &SyncResult{Since: since.Format("2006-01-02")}
	for _, d := range docs {
		if !Select(cfg, d) {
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
			d.ID, d.Title, cfg.URL+d.URL, d.Text, d.Revision, client.LatestRevisionID(ctx, d.ID), d.UpdatedAt); err != nil {
			return nil, err
		}
	}
	slog.Info("sirin sync", "since", res.Since, "created", res.Created, "updated", res.Updated, "unchanged", res.Unchanged)
	return res, nil
}

// ListDocuments — документы, изменённые не раньше since (дата пользователя
// или общая): ранние PRD, загруженные кем-то по своей дате, другим не видны.
func ListDocuments(ctx context.Context, pool *pgxpool.Pool, since time.Time) ([]Document, error) {
	rows, err := pool.Query(ctx,
		`SELECT document_id, title, url, revision, doc_updated_at, synced_at, char_length(text)
		 FROM sirin_documents WHERE doc_updated_at >= $1 ORDER BY doc_updated_at DESC LIMIT 500`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Document{}
	for rows.Next() {
		var d Document
		if err := rows.Scan(&d.DocumentID, &d.Title, &d.URL, &d.Revision, &d.UpdatedAt, &d.SyncedAt, &d.Chars); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// UserSince — личная дата отсечки пользователя (nil — общая).
func UserSince(ctx context.Context, pool *pgxpool.Pool, email string) (*time.Time, error) {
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

// minSince — раньше этой даты синхронизировать не даём: SalesWiki
// читается постранично от новых к старым, слишком ранняя дата — тысячи документов.
var minSince = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

// ParseSince — YYYY-MM-DD не раньше minSince и не позже сегодняшнего дня.
func ParseSince(s string, now time.Time) (time.Time, error) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	if err != nil {
		return time.Time{}, errors.New("дата в формате ГГГГ-ММ-ДД")
	}
	if t.Before(minSince) {
		return time.Time{}, fmt.Errorf("дата не раньше %s", minSince.Format("02.01.2006"))
	}
	if t.After(now.UTC()) {
		return time.Time{}, errors.New("дата не может быть в будущем")
	}
	return t, nil
}

// LockKey — advisory-блокировка: одна синхронизация за раз.
const LockKey = 35035

var titlePrefix = regexp.MustCompile(`(?i)^\s*PRD\s*[:\-—–]\s*`)

// Title — название проекта из заголовка документа: без префикса «PRD:».
func Title(title string) string {
	if t := strings.TrimSpace(titlePrefix.ReplaceAllString(title, "")); t != "" {
		return t
	}
	return strings.TrimSpace(title)
}

// truncate — обрезка длинной строки для сообщения об ошибке.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
