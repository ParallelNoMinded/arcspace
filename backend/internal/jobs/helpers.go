package jobs

import (
	"encoding/json"

	"github.com/google/uuid"
)

// dataRequired возвращает не nil JSON-текст для вставки в JSONB-колонку.
// Возвращается string, а не []byte: в simple protocol (PgBouncer) pgx кодирует
// []byte как bytea hex (\\x...), и PostgreSQL не может распарсить его как JSON.
func dataRequired(data []byte) string {
	if len(data) == 0 || string(data) == "null" {
		return "{}"
	}
	return string(data)
}

func resultOrNull(result []byte) interface{} {
	if len(result) == 0 || string(result) == "null" {
		return nil
	}
	return string(result)
}

func uuidOrNull(id string) interface{} {
	if id == "" {
		return nil
	}
	if _, err := uuid.Parse(id); err != nil {
		return nil
	}
	return id
}

func marshal(v interface{}) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("{}")
	}
	return b
}