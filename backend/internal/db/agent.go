package db

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type AgentSession struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	UserID         string    `json:"-"`
	Provider       string    `json:"provider"`
	Model          string    `json:"model"`
	ModelOwner     string    `json:"modelOwner"`
	SkillNames     []string  `json:"skillNames"`
	MCPNames       []string  `json:"mcpNames"`
	ClaudeMdPaths  []string  `json:"claudeMdPaths"`
	ProjectIDs     []string  `json:"projectIds"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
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

const agentSessionCols = `id, title, user_id, provider, model,
	COALESCE(model_owner,''),
	COALESCE(skill_names::text, '[]'), COALESCE(mcp_names::text, '[]'),
	COALESCE(claude_md_paths::text, '[]'), COALESCE(project_ids::text, '[]'),
	created_at, updated_at`

func scanSession(row interface{ Scan(...any) error }) (*AgentSession, error) {
	var s AgentSession
	var skills, mcp, claude, projects []byte
	if err := row.Scan(&s.ID, &s.Title, &s.UserID, &s.Provider, &s.Model, &s.ModelOwner,
		&skills, &mcp, &claude, &projects, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	// JSONB-колонки: битый или пустой JSON даёт пустой список — это допустимо,
	// сессия остаётся работоспособной.
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(skills, &s.SkillNames)
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(mcp, &s.MCPNames)
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(claude, &s.ClaudeMdPaths)
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(projects, &s.ProjectIDs)
	return &s, nil
}

func jsonb(v []string) string {
	if v == nil {
		v = []string{}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func (c *AgentClient) ListSessions(ctx context.Context, userID string, limit, offset int) ([]AgentSession, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := c.pool.Query(ctx,
		`SELECT `+agentSessionCols+` FROM agent_sessions
		 WHERE user_id = $1 ORDER BY updated_at DESC LIMIT $2 OFFSET $3`,
		userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()

	var sessions []AgentSession
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("scan session: %w", err)
		}
		sessions = append(sessions, *s)
	}
	if sessions == nil {
		sessions = []AgentSession{}
	}
	return sessions, nil
}

func (c *AgentClient) CreateSession(ctx context.Context, userID, title string) (*AgentSession, error) {
	row := c.pool.QueryRow(ctx,
		`INSERT INTO agent_sessions (user_id, title) VALUES ($1, $2)
		 RETURNING `+agentSessionCols,
		userID, title)
	s, err := scanSession(row)
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}
	return s, nil
}

func (c *AgentClient) GetSession(ctx context.Context, id, userID string) (*AgentSession, error) {
	row := c.pool.QueryRow(ctx,
		`SELECT `+agentSessionCols+` FROM agent_sessions WHERE id = $1 AND user_id = $2`,
		id, userID)
	s, err := scanSession(row)
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}
	return s, nil
}

// UpdateSessionConfig replaces the connection config and title of a thread.
func (c *AgentClient) UpdateSessionConfig(ctx context.Context, id, userID string, patch AgentSession) (*AgentSession, error) {
	row := c.pool.QueryRow(ctx,
		`UPDATE agent_sessions SET
			title = $3, provider = $4, model = $5, model_owner = $6,
			skill_names = $7, mcp_names = $8, claude_md_paths = $9, project_ids = $10,
			updated_at = now()
		 WHERE id = $1 AND user_id = $2
		 RETURNING `+agentSessionCols,
		id, userID, patch.Title, patch.Provider, patch.Model, patch.ModelOwner,
		jsonb(patch.SkillNames), jsonb(patch.MCPNames), jsonb(patch.ClaudeMdPaths), jsonb(patch.ProjectIDs))
	s, err := scanSession(row)
	if err != nil {
		return nil, fmt.Errorf("update session: %w", err)
	}
	return s, nil
}

func (c *AgentClient) DeleteSession(ctx context.Context, id, userID string) error {
	_, err := c.pool.Exec(ctx, `DELETE FROM agent_sessions WHERE id = $1 AND user_id = $2`, id, userID)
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
	if _, err := c.pool.Exec(ctx,
		`UPDATE agent_sessions SET updated_at = now() WHERE id = $1`, m.SessionID); err != nil {
		slog.Warn("agent: update session updated_at", "session", m.SessionID, "error", err)
	}

	return &created, nil
}
