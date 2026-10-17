package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"arcspace/backend/internal/auth"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Обучение при первом входе (ADR-049):
//
//	GET  /api/me/onboarding            — {completed, version, current, completedAt}
//	POST /api/me/onboarding {version}  — отметить, что пользователь прошёл тур
//
// OnboardingVersion — версия тура. Поднять её, когда обучение заметно
// изменилось: всем, кто проходил старую версию, тур покажется снова.
const OnboardingVersion = 1

type onboardingStatus struct {
	Completed   bool       `json:"completed"`
	Version     int        `json:"version"`
	Current     int        `json:"current"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

// OnboardingHandler — статус и отметка обучения текущего пользователя.
func OnboardingHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := strings.ToLower(strings.TrimSpace(auth.ContextEmail(r.Context())))
		if email == "" {
			JSONError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.Method {
		case http.MethodGet:
			st := onboardingStatus{Current: OnboardingVersion}
			var at time.Time
			err := pool.QueryRow(r.Context(), `SELECT version, completed_at FROM user_onboarding WHERE email=$1`, email).Scan(&st.Version, &at)
			switch {
			case errors.Is(err, pgx.ErrNoRows):
			case err != nil:
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			default:
				st.CompletedAt = &at
				st.Completed = st.Version >= OnboardingVersion
			}
			writeJSON(w, http.StatusOK, st)
		case http.MethodPost:
			var body struct {
				Version int `json:"version"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
				JSONError(w, "invalid JSON", http.StatusBadRequest)
				return
			}
			if body.Version != OnboardingVersion {
				JSONError(w, "устаревшая версия обучения — обновите страницу", http.StatusConflict)
				return
			}
			var at time.Time
			if err := pool.QueryRow(r.Context(),
				`INSERT INTO user_onboarding (email, version) VALUES ($1, $2)
				 ON CONFLICT (email) DO UPDATE SET version=GREATEST(user_onboarding.version, $2), completed_at=NOW()
				 RETURNING completed_at`, email, body.Version).Scan(&at); err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			slog.Info("onboarding completed", "email", email, "version", body.Version)
			writeJSON(w, http.StatusOK, onboardingStatus{Completed: true, Version: body.Version, Current: OnboardingVersion, CompletedAt: &at})
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}
