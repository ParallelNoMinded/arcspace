package api

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"arcspace/backend/internal/friction"

	"github.com/jackc/pgx/v5/pgxpool"
)

func FrictionConfigGetHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cfg, err := friction.LoadConfig(r.Context(), pool)
		if err != nil {
			slog.Warn("FrictionConfigGet: load", "error", err)
			cfg = new(friction.FrictionConfig)
			*cfg = friction.DefaultFrictionConfig()
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(cfg)
	}
}

func FrictionConfigUpdateHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var cfg friction.FrictionConfig
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			JSONError(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		if err := friction.SaveConfig(r.Context(), pool, &cfg); err != nil {
			slog.Error("FrictionConfigUpdate: save", "error", err)
			JSONError(w, "failed to save config", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "saved"})
	}
}
