package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"arcspace/backend/internal/auth"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Обучение (ADR-049): общий тур первого входа (intro) и туры разделов.
//
//	GET  /api/me/tours                  — {tours: {<tour>: {version, completedAt}}}
//	POST /api/me/tours {tour, version}  — отметить, что пользователь прошёл тур
//
// Список туров и их версии — во фронтенде (features/onboarding/tours.ts):
// пройденная версия ниже текущей — тур покажется снова. Бэкенд хранит отметки.

var tourIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

type tourMark struct {
	Version     int       `json:"version"`
	CompletedAt time.Time `json:"completedAt"`
}

// ToursHandler — пройденные туры текущего пользователя и отметка прохождения.
func ToursHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := strings.ToLower(strings.TrimSpace(auth.ContextEmail(r.Context())))
		if email == "" {
			JSONError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.Method {
		case http.MethodGet:
			rows, err := pool.Query(r.Context(), `SELECT tour, version, completed_at FROM user_tours WHERE email=$1`, email)
			if err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			defer rows.Close()
			tours := map[string]tourMark{}
			for rows.Next() {
				var id string
				var m tourMark
				if err := rows.Scan(&id, &m.Version, &m.CompletedAt); err != nil {
					JSONError(w, "database error", http.StatusInternalServerError)
					return
				}
				tours[id] = m
			}
			writeJSON(w, http.StatusOK, map[string]any{"tours": tours})
		case http.MethodPost:
			var body struct {
				Tour    string `json:"tour"`
				Version int    `json:"version"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
				JSONError(w, "invalid JSON", http.StatusBadRequest)
				return
			}
			if !tourIDRe.MatchString(body.Tour) || body.Version < 1 || body.Version > 10000 {
				JSONError(w, "tour: [a-z0-9-], version: 1..10000", http.StatusBadRequest)
				return
			}
			var m tourMark
			if err := pool.QueryRow(r.Context(),
				`INSERT INTO user_tours (email, tour, version) VALUES ($1, $2, $3)
				 ON CONFLICT (email, tour) DO UPDATE SET version=GREATEST(user_tours.version, $3), completed_at=NOW()
				 RETURNING version, completed_at`, email, body.Tour, body.Version).Scan(&m.Version, &m.CompletedAt); err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			slog.Info("tour completed", "email", email, "tour", body.Tour, "version", m.Version)
			writeJSON(w, http.StatusOK, map[string]any{"tour": body.Tour, "mark": m})
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}
