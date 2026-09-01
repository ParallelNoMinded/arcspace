package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AICredentials struct {
	MistralAPIKey  string
	OpenRouterKey string
}

var vaultSecretNames = []string{"MISTRAL_API_KEY", "OPENROUTER_API_KEY"}

func FetchAICredentials(pool *pgxpool.Pool) (*AICredentials, error) {
	if pool == nil {
		return nil, fmt.Errorf("no database pool")
	}

	ctx := context.Background()
	rows, err := pool.Query(ctx, `
		SELECT name, decrypted_secret
		FROM vault.secrets
		WHERE name = ANY($1)
	`, vaultSecretNames)
	if err != nil {
		return nil, fmt.Errorf("vault query: %w", err)
	}
	defer rows.Close()

	creds := &AICredentials{}
	for rows.Next() {
		var name, secret string
		if err := rows.Scan(&name, &secret); err != nil {
			continue
		}
		switch name {
		case "MISTRAL_API_KEY":
			creds.MistralAPIKey = secret
		case "OPENROUTER_API_KEY":
			creds.OpenRouterKey = secret
		}
	}

	return creds, nil
}
