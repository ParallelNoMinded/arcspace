// Package auth реализует ролевую модель доступа (RBAC) к ArcSpace.
//
// Идентичность пользователя определяет внешний провайдер (oauth2-proxy с
// GitLab OIDC в production, X-Dev-Email от Vite-прокси в dev). Этот пакет
// маппит email на роль из таблицы app_users и проверяет права на маршрутах.
package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Role — уровень доступа пользователя.
type Role string

const (
	RoleDeveloper     Role = "developer"
	RoleAdmin         Role = "admin"
)

// DefaultRole присваивается новым пользователям при первом входе.
const DefaultRole = RoleDeveloper

var roleLevels = map[Role]int{
	RoleDeveloper:   0,
	RoleAdmin:       3,
}

// Level возвращает числовой уровень роли: developer < admin.
func (r Role) Level() int {
	if l, ok := roleLevels[r]; ok {
		return l
	}
	return -1
}

func (r Role) String() string {
	return string(r)
}

// ParseRole разбирает роль из строки (нечувствительно к регистру).
func ParseRole(s string) (Role, error) {
	r := Role(strings.TrimSpace(strings.ToLower(s)))
	if r.Level() < 0 {
		return "", fmt.Errorf("unknown role %q (allowed: developer, admin)", s)
	}
	return r, nil
}

// Заголовки, которые задаёт внешний провайдер идентичности.
//
// HeaderOIDCEmail — X-Forwarded-Email: oauth2-proxy (pass_user_headers) вырезает
// присланное клиентом значение и подставляет email сессии. X-Auth-Request-Email
// в апстрим oauth2-proxy не ставит и клиентский пропускает как есть — ему не доверяем.
const (
	HeaderOIDCEmail = "X-Forwarded-Email"
	HeaderDevEmail  = "X-Dev-Email"
)

// Mode — режим идентификации пользователей.
type Mode string

const (
	ModeOIDC Mode = "oidc"
	ModeDev  Mode = "dev"
)

// Valid проверяет, что режим поддерживается.
func (m Mode) Valid() bool { return m == ModeOIDC || m == ModeDev }

type ctxKey string

const (
	ctxKeyEmail ctxKey = "auth.email"
	ctxKeyRole  ctxKey = "auth.role"
)

// ContextEmail возвращает email из контекста запроса (пусто, если не аутентифицирован).
func ContextEmail(ctx context.Context) string {
	v, _ := ctx.Value(ctxKeyEmail).(string)
	return v
}

// ContextRole возвращает роль из контекста запроса.
func ContextRole(ctx context.Context) Role {
	v, _ := ctx.Value(ctxKeyRole).(Role)
	return v
}

// WithIdentity — контекст с email и ролью, как после middleware (для тестов
// хендлеров).
func WithIdentity(ctx context.Context, email string, role Role) context.Context {
	ctx = context.WithValue(ctx, ctxKeyEmail, email)
	return context.WithValue(ctx, ctxKeyRole, role)
}

// Store — репозиторий ролей: Postgres + in-memory кэш.
type Store struct {
	pool        *pgxpool.Pool
	adminEmails []string

	mu    sync.Mutex
	cache map[string]cacheEntry
}

type cacheEntry struct {
	role    Role
	expires time.Time
}

const cacheTTL = 60 * time.Second

// NewStore создаёт Store. pool может быть nil — тогда роли берутся из
// fallback-логики (ADMIN_EMAILS → admin, остальные — DefaultRole).
func NewStore(pool *pgxpool.Pool, adminEmails []string) *Store {
	return &Store{pool: pool, adminEmails: adminEmails, cache: make(map[string]cacheEntry)}
}

// Bootstrap гарантирует, что все адреса из ADMIN_EMAILS имеют роль admin.
func (s *Store) Bootstrap(ctx context.Context) {
	if s.pool == nil {
		return
	}
	for _, email := range s.adminEmails {
		email = strings.TrimSpace(email)
		if email == "" {
			continue
		}
		if _, err := s.pool.Exec(ctx,
			`INSERT INTO app_users (email, role) VALUES ($1, 'admin')
			 ON CONFLICT (email) DO UPDATE SET role = 'admin', updated_at = now()`,
			email); err != nil {
			slog.Warn("admin bootstrap failed", "email", email, "error", err)
			continue
		}
		s.mu.Lock()
		delete(s.cache, email)
		s.mu.Unlock()
		slog.Info("admin role ensured", "email", email)
	}
}

// RoleFor возвращает роль пользователя. Неизвестные адреса создаются
// автоматически с DefaultRole. При недоступной БД используется fallback.
func (s *Store) RoleFor(ctx context.Context, email string) (Role, error) {
	if s.pool == nil {
		return s.fallbackRole(email), nil
	}

	now := time.Now()
	s.mu.Lock()
	if e, ok := s.cache[email]; ok && now.Before(e.expires) {
		role := e.role
		s.mu.Unlock()
		return role, nil
	}
	s.mu.Unlock()

	var role Role
	err := s.pool.QueryRow(ctx, `SELECT role FROM app_users WHERE email = $1`, email).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, ierr := s.pool.Exec(ctx,
			`INSERT INTO app_users (email, role) VALUES ($1, $2) ON CONFLICT (email) DO NOTHING`,
			email, string(DefaultRole)); ierr != nil {
			slog.Warn("user auto-create failed", "email", email, "error", ierr)
		}
		role = DefaultRole
	} else if err != nil {
		slog.Warn("role lookup failed, falling back", "email", email, "error", err)
		return s.fallbackRole(email), nil
	}

	s.mu.Lock()
	s.cache[email] = cacheEntry{role: role, expires: now.Add(cacheTTL)}
	s.mu.Unlock()

	// Первый вход: фиксируем last_login_at один раз (NULL → now).
	// Ошибка не фатальна и на роль не влияет.
	if _, terr := s.pool.Exec(ctx,
		`UPDATE app_users SET last_login_at = now() WHERE email = $1 AND last_login_at IS NULL`,
		email); terr != nil {
		slog.Warn("last login touch failed", "email", email, "error", terr)
	}
	return role, nil
}

// fallbackRole используется, когда БД недоступна.
func (s *Store) fallbackRole(email string) Role {
	for _, a := range s.adminEmails {
		if strings.EqualFold(strings.TrimSpace(a), email) {
			return RoleAdmin
		}
	}
	return DefaultRole
}

// SetRole назначает роль пользователю (создаёт запись при необходимости).
func (s *Store) SetRole(ctx context.Context, email string, role Role) error {
	if s.pool == nil {
		return errors.New("database not available")
	}
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO app_users (email, role) VALUES ($1, $2)
		 ON CONFLICT (email) DO UPDATE SET role = $2, updated_at = now()`,
		email, string(role)); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.cache, email)
	s.mu.Unlock()
	return nil
}

// RoleOf возвращает текущую роль без автосоздания ("" — записи нет).
func (s *Store) RoleOf(ctx context.Context, email string) Role {
	if s.pool == nil {
		return ""
	}
	var role Role
	if err := s.pool.QueryRow(ctx, `SELECT role FROM app_users WHERE email = $1`, email).Scan(&role); err != nil {
		return ""
	}
	return role
}

// DeleteUser удаляет доступ пользователя (запись app_users).
// При мягком whitelist повторный вход пересоздаст запись с DefaultRole.
func (s *Store) DeleteUser(ctx context.Context, email string) error {
	if s.pool == nil {
		return errors.New("database not available")
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM app_users WHERE email = $1`, email); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.cache, email)
	s.mu.Unlock()
	return nil
}

// RoleAuditEntry — строка журнала смены ролей.
type RoleAuditEntry struct {
	Actor     string    `json:"actor"`
	Email     string    `json:"email"`
	OldRole   string    `json:"old_role"`
	NewRole   string    `json:"new_role"`
	CreatedAt time.Time `json:"created_at"`
}

// LogRoleChange пишет событие в журнал (best-effort: ошибка только логируется).
func (s *Store) LogRoleChange(ctx context.Context, actor, email, oldRole, newRole string) {
	if s.pool == nil {
		return
	}
	if _, err := s.pool.Exec(ctx,
		`INSERT INTO role_audit (actor, email, old_role, new_role) VALUES ($1, $2, $3, $4)`,
		actor, email, oldRole, newRole); err != nil {
		slog.Warn("role audit write failed", "email", email, "error", err)
	}
}

// Journal возвращает последние события смены ролей.
func (s *Store) Journal(ctx context.Context, limit int) ([]RoleAuditEntry, error) {
	if s.pool == nil {
		return nil, errors.New("database not available")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx,
		`SELECT actor, email, old_role, new_role, created_at FROM role_audit ORDER BY created_at DESC LIMIT $1`,
		limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RoleAuditEntry
	for rows.Next() {
		var e RoleAuditEntry
		if err := rows.Scan(&e.Actor, &e.Email, &e.OldRole, &e.NewRole, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// User — запись о пользователе. LastLoginAt == nil означает, что
// пользователь ни разу не входил («ожидает регистрации»: запись создана
// заранее через белый список).
type User struct {
	Email       string     `json:"email"`
	Role        Role       `json:"role"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
}

// List возвращает всех пользователей.
func (s *Store) List(ctx context.Context) ([]User, error) {
	if s.pool == nil {
		return nil, errors.New("database not available")
	}
	rows, err := s.pool.Query(ctx,
		`SELECT email, role, created_at, updated_at, last_login_at FROM app_users ORDER BY email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.Email, &u.Role, &u.CreatedAt, &u.UpdatedAt, &u.LastLoginAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// Authenticate — middleware: проверяет идентичность и загружает роль.
func Authenticate(mode Mode, store *Store) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var email string
			switch mode {
			case ModeOIDC:
				email = strings.TrimSpace(r.Header.Get(HeaderOIDCEmail))
			case ModeDev:
				email = strings.TrimSpace(r.Header.Get(HeaderDevEmail))
			}
			if email == "" {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
			role, err := store.RoleFor(r.Context(), email)
			if err != nil {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), ctxKeyEmail, email)
			ctx = context.WithValue(ctx, ctxKeyRole, role)
			next(w, r.WithContext(ctx))
		}
	}
}

// RequireRole — middleware: требует роль не ниже min.
func RequireRole(min Role) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if ContextRole(r.Context()).Level() < min.Level() {
				http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
				return
			}
			next(w, r)
		}
	}
}
