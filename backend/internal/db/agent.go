package db

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AgentSession struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type AgentMessage struct {
	ID         int64           `json:"id"`
	SessionID  string          `json:"sessionId"`
	Role       string          `json:"role"`
	Content    string          `json:"content"`
	ToolCalls  json.RawMessage `json:"toolCalls,omitempty"`
	ToolResult string          `json:"toolResult,omitempty"`
	Model      string          `json:"model"`
	TokensIn   int             `json:"tokensIn"`
	TokensOut  int             `json:"tokensOut"`
	CreatedAt  time.Time       `json:"createdAt"`
}

type AgentClient struct {
	pool *pgxpool.Pool
}

func NewAgentClient(pool *pgxpool.Pool) *AgentClient {
	return &AgentClient{pool: pool}
}

func (c *AgentClient) ListSessions(ctx context.Context, limit, offset int) ([]AgentSession, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := c.pool.Query(ctx,
		`SELECT id, created_at, updated_at FROM agent_sessions ORDER BY updated_at DESC LIMIT $1 OFFSET $2`,
		limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()

	var sessions []AgentSession
	for rows.Next() {
		var s AgentSession
		if err := rows.Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan session: %w", err)
		}
		sessions = append(sessions, s)
	}
	if sessions == nil {
		sessions = []AgentSession{}
	}
	return sessions, nil
}

func (c *AgentClient) CreateSession(ctx context.Context) (*AgentSession, error) {
	var s AgentSession
	err := c.pool.QueryRow(ctx,
		`INSERT INTO agent_sessions DEFAULT VALUES RETURNING id, created_at, updated_at`,
	).Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}
	return &s, nil
}

func (c *AgentClient) GetSession(ctx context.Context, id string) (*AgentSession, error) {
	var s AgentSession
	err := c.pool.QueryRow(ctx,
		`SELECT id, created_at, updated_at FROM agent_sessions WHERE id = $1`, id,
	).Scan(&s.ID, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}
	return &s, nil
}

func (c *AgentClient) DeleteSession(ctx context.Context, id string) error {
	_, err := c.pool.Exec(ctx, `DELETE FROM agent_sessions WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (c *AgentClient) ListMessages(ctx context.Context, sessionID string) ([]AgentMessage, error) {
	rows, err := c.pool.Query(ctx,
		`SELECT id, session_id, role, content, tool_calls, tool_result, model, tokens_in, tokens_out, created_at
		 FROM agent_messages WHERE session_id = $1 ORDER BY id ASC`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	defer rows.Close()

	var msgs []AgentMessage
	for rows.Next() {
		var m AgentMessage
		if err := rows.Scan(&m.ID, &m.SessionID, &m.Role, &m.Content, &m.ToolCalls, &m.ToolResult,
			&m.Model, &m.TokensIn, &m.TokensOut, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		msgs = append(msgs, m)
	}
	return msgs, nil
}

func (c *AgentClient) AddMessage(ctx context.Context, m AgentMessage) (*AgentMessage, error) {
	var created AgentMessage
	err := c.pool.QueryRow(ctx,
		`INSERT INTO agent_messages (session_id, role, content, tool_calls, tool_result, model, tokens_in, tokens_out)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		 RETURNING id, session_id, role, content, tool_calls, tool_result, model, tokens_in, tokens_out, created_at`,
		m.SessionID, m.Role, m.Content, m.ToolCalls, m.ToolResult, m.Model, m.TokensIn, m.TokensOut,
	).Scan(&created.ID, &created.SessionID, &created.Role, &created.Content, &created.ToolCalls,
		&created.ToolResult, &created.Model, &created.TokensIn, &created.TokensOut, &created.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("add message: %w", err)
	}

	// Update session's updated_at
	_, _ = c.pool.Exec(ctx,
		`UPDATE agent_sessions SET updated_at = now() WHERE id = $1`, m.SessionID)

	return &created, nil
}
