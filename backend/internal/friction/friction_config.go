package friction

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const frictionTable = "friction_config"

func LoadConfig(ctx context.Context, pool *pgxpool.Pool) (*FrictionConfig, error) {
	var rawJSON []byte
	var updatedAt time.Time

	err := pool.QueryRow(ctx,
		fmt.Sprintf(`SELECT config_json, updated_at FROM %s ORDER BY updated_at DESC LIMIT 1`, frictionTable),
	).Scan(&rawJSON, &updatedAt)

	if err != nil {
		slog.Warn("friction_config not found, using defaults", "error", err)
		cfg := DefaultFrictionConfig()
		return &cfg, nil
	}

	var cfg FrictionConfig
	if err := json.Unmarshal(rawJSON, &cfg); err != nil {
		slog.Warn("failed to parse friction_config, using defaults", "error", err)
		cfg := DefaultFrictionConfig()
		return &cfg, nil
	}
	if len(cfg.Domains) == 0 {
		slog.Warn("friction_config has empty domains, using defaults")
		cfg := DefaultFrictionConfig()
		return &cfg, nil
	}
	cfg.UpdatedAt = updatedAt.Format(time.RFC3339)
	return &cfg, nil
}

func SaveConfig(ctx context.Context, pool *pgxpool.Pool, cfg *FrictionConfig) error {
	rawJSON, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("friction: marshal config: %w", err)
	}

	_, err = pool.Exec(ctx,
		fmt.Sprintf(`INSERT INTO %s (config_json, updated_at) VALUES ($1, NOW())`, frictionTable),
		string(rawJSON),
	)
	if err != nil {
		return fmt.Errorf("friction: save config: %w", err)
	}
	return nil
}
