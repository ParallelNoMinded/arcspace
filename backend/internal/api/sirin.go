package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/sirin"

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
//
// Доменная часть вынесена в internal/sirin (ADR-065, MR-2); здесь — HTTP-адаптер.

// SirinDocument — PRD из Сирин, сохранённый в ArcSpace.
type SirinDocument = sirin.Document

// SirinSyncResult — итог синхронизации.
type SirinSyncResult = sirin.SyncResult

// SirinConfig — настройки из окружения.
type SirinConfig = sirin.Config

// SirinConfigFromEnv читает настройки из переменных окружения.
func SirinConfigFromEnv() SirinConfig { return sirin.ConfigFromEnv() }

// SirinSource — источник PRD для проекта: документ и зафиксированная ревизия.
func sirinSource(d sirin.Document, revisionID string) *PrdSource {
	return &PrdSource{UploadedAt: time.Now().UTC(), System: "sirin", DocumentID: d.DocumentID, Title: d.Title,
		URL: d.URL, Revision: d.Revision, RevisionID: revisionID, DocUpdated: d.UpdatedAt.UTC()}
}

// SirinHandler — /api/sirin (статус), PUT /api/sirin/since {since} (личная
// дата, пусто — общая), POST /api/sirin/sync (обновить из SalesWiki с даты
// пользователя), GET /api/sirin/documents (список с даты пользователя),
// GET /api/sirin/documents/{id} (текст и источник для стартового экрана).
func SirinHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg := sirin.ConfigFromEnv()
		path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/sirin"), "/")
		parts := strings.Split(path, "/")
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
		defer cancel()
		email := strings.ToLower(strings.TrimSpace(auth.ContextEmail(r.Context())))
		var userSince *time.Time
		if email != "" && r.Method != http.MethodPut {
			var err error
			if userSince, err = sirin.UserSince(ctx, pool, email); err != nil {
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
			// осознанно игнорируем: таблица может быть пуста — тогда last останется nil,
			// и статус покажет «ещё не синхронизировалось».
			// осознанно игнорируем: ошибка не влияет на результат операции.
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
			t, err := sirin.ParseSince(body.Since, time.Now())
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
			if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, sirin.LockKey).Scan(&locked); err != nil || !locked {
				JSONError(w, "синхронизация уже идёт", http.StatusConflict)
				return
			}
			defer func() {
				// осознанно игнорируем: снятие advisory-блокировки в defer —
				// ошибка не влияет на результат синхронизации, а блокировка снимется
				// при закрытии соединения.
				// осознанно игнорируем: ошибка не влияет на результат операции.
				_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, sirin.LockKey)
			}()
			res, err := sirin.Sync(ctx, pool, cfg, since)
			if err != nil {
				slog.Warn("sirin sync", "error", err)
				JSONError(w, "синхронизация с Сирин не удалась: "+truncate(err.Error(), 300), http.StatusBadGateway)
				return
			}
			writeJSON(w, http.StatusOK, res)
		case path == "documents" && r.Method == http.MethodGet:
			docs, err := sirin.ListDocuments(ctx, pool, since)
			if err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"since": since.Format("2006-01-02"), "documents": docs})
		case len(parts) == 2 && parts[0] == "documents" && r.Method == http.MethodGet:
			var d sirin.Document
			var revisionID string
			err := pool.QueryRow(ctx,
				`SELECT document_id, title, url, revision, doc_updated_at, synced_at, char_length(text), text, revision_id
				 FROM sirin_documents WHERE document_id=$1`, parts[1]).
				Scan(&d.DocumentID, &d.Title, &d.URL, &d.Revision, &d.UpdatedAt, &d.SyncedAt, &d.Chars, &d.Text, &revisionID)
			if err != nil {
				JSONError(w, "document not found", http.StatusNotFound)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"document": d, "projectTitle": sirin.Title(d.Title), "source": sirinSource(d, revisionID)})
		default:
			JSONError(w, "not found", http.StatusNotFound)
		}
	}
}

// writeSirinStatus — since: действующая дата пользователя; defaultSince —
// общая (SIRIN_SYNC_SINCE); userSince — личная или пусто.
func writeSirinStatus(w http.ResponseWriter, cfg sirin.Config, userSince, last *time.Time) {
	st := map[string]any{"enabled": cfg.Enabled(), "url": cfg.URL, "since": cfg.Since.Format("2006-01-02"),
		"defaultSince": cfg.Since.Format("2006-01-02"), "userSince": nil, "lastSync": last}
	if userSince != nil {
		st["since"], st["userSince"] = userSince.Format("2006-01-02"), userSince.Format("2006-01-02")
	}
	writeJSON(w, http.StatusOK, st)
}
