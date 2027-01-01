package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.yaml.in/yaml/v3"
)

// Личный рантайм Hermes (ADR-045). Общего рантайма нет: каждый пользователь
// подключает свою подписку (Claude Pro/Max или ChatGPT/Codex) в личном
// кабинете, ArcSpace проводит вход OAuth и пишет личный профиль Hermes на его
// том (profiles/<id>/: config.yaml, .env, токены). Hermes обслуживает профили
// по /p/<id>/ (gateway.multiplex_profiles) и сам продлевает токены. Задачи
// Hermes пользователя идут только в его профиль.

const (
	RuntimeClaude   = "claude"
	RuntimeCodex    = "codex"
	RuntimeDevProxy = "dev-proxy" // только для стенда: модель через прокси ArcSpace (HERMES_RUNTIME_DEV_PROXY=true)

	defaultClaudeModel = "claude-sonnet-4-6"
	defaultCodexModel  = "gpt-5.6-terra"
	hermesUID          = 10000
)

// RuntimeModels — модели подписок для выбора в личном кабинете (первая — по умолчанию).
var RuntimeModels = map[string][]string{
	RuntimeClaude: {defaultClaudeModel, "claude-opus-4-8", "claude-sonnet-5", "claude-opus-5-5", "claude-haiku-4-5-20251001"},
	RuntimeCodex:  {defaultCodexModel, "gpt-5.6-sol", "gpt-5.6-luna", "gpt-5.5", "gpt-5.4-mini"},
}

// hermesProvider — провайдер Hermes для рантайма.
func hermesProvider(kind string) string {
	switch kind {
	case RuntimeClaude:
		return "anthropic"
	case RuntimeCodex:
		return "openai-codex"
	}
	return ""
}

// HermesDataDir — том Hermes, смонтированный в ArcSpace (HERMES_DATA_DIR).
func HermesDataDir() string { return strings.TrimSpace(os.Getenv("HERMES_DATA_DIR")) }

// hermesHomeInContainer — тот же том внутри контейнера Hermes (HERMES_HOME).
func hermesHomeInContainer() string {
	if v := strings.TrimSpace(os.Getenv("HERMES_HOME_IN_CONTAINER")); v != "" {
		return v
	}
	return "/opt/data"
}

func devProxyEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("HERMES_RUNTIME_DEV_PROXY")), "true")
}

// HermesRuntimesEnabled — личные рантаймы доступны: Hermes настроен и том смонтирован.
func HermesRuntimesEnabled() bool { return HermesConfigFromEnv().Enabled() && HermesDataDir() != "" }

// runtimeProfileID — профиль Hermes пользователя (^[a-z0-9][a-z0-9_-]{0,63}$).
func runtimeProfileID(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return "u-" + hex.EncodeToString(sum[:8])
}

// runtimeProfileKey — ключ Runs API профиля: HMAC общего ключа, хранить не нужно.
func runtimeProfileKey(profile string) string {
	m := hmac.New(sha256.New, []byte(HermesConfigFromEnv().APIKey))
	m.Write([]byte("arcspace-profile:" + profile))
	return hex.EncodeToString(m.Sum(nil))[:48]
}

// HermesRuntime — подключённый рантайм пользователя.
type HermesRuntime struct {
	Email       string    `json:"-"`
	Kind        string    `json:"kind"`
	Model       string    `json:"model"`
	Profile     string    `json:"profile"`
	ConnectedAt time.Time `json:"connectedAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

var errHermesRuntimeRequired = errors.New("подключите свой рантайм Hermes (Claude или Codex) в личном кабинете: клик по своему email в шапке")

func loadRuntime(ctx context.Context, pool *pgxpool.Pool, email string) (*HermesRuntime, error) {
	var rt HermesRuntime
	err := pool.QueryRow(ctx,
		`SELECT email, kind, model, profile, connected_at, updated_at FROM hermes_runtimes WHERE email=$1`,
		strings.ToLower(strings.TrimSpace(email))).Scan(&rt.Email, &rt.Kind, &rt.Model, &rt.Profile, &rt.ConnectedAt, &rt.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &rt, err
}

func saveRuntime(ctx context.Context, pool *pgxpool.Pool, rt HermesRuntime) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO hermes_runtimes (email, kind, model, profile) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (email) DO UPDATE SET kind=$2, model=$3, profile=$4, updated_at=NOW(),
		   connected_at = CASE WHEN hermes_runtimes.kind = $2 THEN hermes_runtimes.connected_at ELSE NOW() END`,
		strings.ToLower(strings.TrimSpace(rt.Email)), rt.Kind, rt.Model, rt.Profile)
	return err
}

// runtimeTarget — Runs API личного профиля автора задачи.
func runtimeTarget(ctx context.Context, pool *pgxpool.Pool, author string) (HermesConfig, *HermesRuntime, error) {
	cfg := HermesConfigFromEnv()
	if !cfg.Enabled() {
		return cfg, nil, fmt.Errorf("Hermes не настроен: задайте HERMES_API_URL и HERMES_API_KEY")
	}
	if HermesDataDir() == "" {
		return cfg, nil, fmt.Errorf("личные рантаймы Hermes не настроены на сервере (HERMES_DATA_DIR)")
	}
	rt, err := loadRuntime(ctx, pool, author)
	if err != nil {
		return cfg, nil, err
	}
	if rt == nil {
		return cfg, nil, errHermesRuntimeRequired
	}
	cfg.URL = strings.TrimRight(cfg.URL, "/") + "/p/" + rt.Profile
	cfg.APIKey = runtimeProfileKey(rt.Profile)
	cfg.Model, cfg.Provider = rt.Model, hermesProvider(rt.Kind)
	return cfg, rt, nil
}

// ─── Профиль Hermes на томе ──────────────────────────────────────────────────

// profileConfig — config.yaml профиля: основной конфиг Hermes (его пишет
// hermes-init из deploy/hermes) с моделью подписки и изоляцией профиля.
func profileConfig(dataDir, kind, model string) ([]byte, error) {
	base := map[string]any{}
	if raw, err := os.ReadFile(filepath.Join(dataDir, "config.yaml")); err == nil {
		if err := yaml.Unmarshal(raw, &base); err != nil {
			return nil, fmt.Errorf("config.yaml Hermes: %w", err)
		}
	}
	delete(base, "gateway")
	switch kind {
	case RuntimeClaude:
		base["model"] = map[string]any{"provider": "anthropic", "default": model}
	case RuntimeCodex:
		base["model"] = map[string]any{"provider": "openai-codex", "base_url": "https://chatgpt.com/backend-api/codex", "default": model}
	case RuntimeDevProxy:
		m, _ := base["model"].(map[string]any)
		if m == nil {
			m = map[string]any{}
		}
		m["default"] = model
		base["model"] = m
	default:
		return nil, fmt.Errorf("неизвестный рантайм %q", kind)
	}
	base["auth"] = map[string]any{"adopt_external_logins": false}
	skills, _ := base["skills"].(map[string]any)
	if skills == nil {
		skills = map[string]any{}
	}
	skills["write_approval"] = true
	skills["external_dirs"] = []string{hermesHomeInContainer() + "/skills"}
	base["skills"] = skills
	return yaml.Marshal(base)
}

func profileEnv(profile string) []byte {
	return []byte(fmt.Sprintf("# Профиль ArcSpace (ADR-045) — пишет ArcSpace, не редактировать.\nAPI_SERVER_KEY=%s\nARCSPACE_MCP_TOKEN=%s\n",
		runtimeProfileKey(profile), MCPTokenFromEnv()))
}

// writeFileAtomic — запись через временный файл с правами и владельцем Hermes.
func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		slog.Warn("hermes: chmod temp file", "path", tmp, "error", err)
	}
	if err := os.Chown(tmp, hermesUID, hermesUID); err != nil {
		slog.Warn("hermes: chown temp file", "path", tmp, "error", err)
	}
	return os.Rename(tmp, path)
}

// ensureProfile — профиль пользователя на томе Hermes: новый собирается во
// временной папке и публикуется переименованием; существующий — обновление
// config.yaml и .env.
func ensureProfile(dataDir, profile, kind, model string) (string, error) {
	cfgYAML, err := profileConfig(dataDir, kind, model)
	if err != nil {
		return "", err
	}
	root := filepath.Join(dataDir, "profiles")
	dir := filepath.Join(root, profile)
	if _, err := os.Stat(dir); err == nil {
		if err := writeFileAtomic(filepath.Join(dir, "config.yaml"), cfgYAML, 0o644); err != nil {
			return "", err
		}
		return dir, writeFileAtomic(filepath.Join(dir, ".env"), profileEnv(profile), 0o600)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	if err := os.Chown(root, hermesUID, hermesUID); err != nil {
		slog.Warn("hermes: chown profiles root", "path", root, "error", err)
	}
	stage, err := os.MkdirTemp(root, "."+profile+".staging-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	for _, sub := range []string{"memories", "sessions", "skills", "logs", "plans", "workspace", "home"} {
		if err := os.MkdirAll(filepath.Join(stage, sub), 0o755); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(filepath.Join(stage, "config.yaml"), cfgYAML, 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(stage, ".env"), profileEnv(profile), 0o600); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(stage, ".no-bundled-skills"), nil, 0o644); err != nil {
		return "", err
	}
	if err := filepath.Walk(stage, func(p string, _ os.FileInfo, _ error) error { return os.Chown(p, hermesUID, hermesUID) }); err != nil {
		slog.Warn("hermes: chown profile stage", "path", stage, "error", err)
	}
	if err := os.Chmod(stage, 0o755); err != nil {
		slog.Warn("hermes: chmod profile stage", "path", stage, "error", err)
	}
	if err := os.Rename(stage, dir); err != nil {
		return "", err
	}
	return dir, nil
}

const (
	claudeCredFile = ".anthropic_oauth.json"
	codexCredFile  = "auth.json"
)

func removeProfileCredentials(dataDir, profile string) {
	dir := filepath.Join(dataDir, "profiles", profile)
	for _, f := range []string{claudeCredFile, codexCredFile} {
		// осознанно игнорируем: файла может не быть — это обычный случай.
		_ = os.Remove(filepath.Join(dir, f))
	}
}

// ─── OAuth: Claude Pro/Max (PKCE, код вставляется вручную) ───────────────────

const (
	claudeOAuthClientID = "9d1c250a-e61b-44d9-88ed-5944d1962f5e"
	claudeRedirectURI   = "https://console.anthropic.com/oauth/code/callback"
	claudeScopes        = "org:create_api_key user:profile user:inference"
	claudeAuthorizeURL  = "https://claude.ai/oauth/authorize"
)

// claudeTokenURLs — обмен кода (основной и запасной адрес; в тестах подменяются).
var claudeTokenURLs = []string{"https://platform.claude.com/v1/oauth/token", "https://console.anthropic.com/v1/oauth/token"}

type pendingClaude struct {
	verifier, state string
	expires         time.Time
}

type pendingCodex struct {
	deviceAuthID, userCode string
	interval               int
	expires                time.Time
}

var (
	pendingMu      sync.Mutex
	pendingClaudes = map[string]pendingClaude{}
	pendingCodexes = map[string]pendingCodex{}
)

func randomURLSafe(n int) string {
	b := make([]byte, n)
	// осознанно игнорируем: с Go 1.24 crypto/rand.Read не возвращает ошибку
	// и всегда заполняет буфер целиком (паника — только при отказе ОС).
	// осознанно игнорируем: ошибка не влияет на результат операции.
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// startClaudeLogin — ссылка авторизации claude.ai (PKCE S256) для пользователя.
func startClaudeLogin(email string) string {
	verifier := randomURLSafe(32)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	state := randomURLSafe(32)
	pendingMu.Lock()
	pendingClaudes[email] = pendingClaude{verifier: verifier, state: state, expires: time.Now().Add(20 * time.Minute)}
	pendingMu.Unlock()
	q := url.Values{
		"code": {"true"}, "client_id": {claudeOAuthClientID}, "response_type": {"code"},
		"redirect_uri": {claudeRedirectURI}, "scope": {claudeScopes},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"}, "state": {state},
	}
	return claudeAuthorizeURL + "?" + q.Encode()
}

var oauthHTTP = &http.Client{Timeout: 30 * time.Second}

// finishClaudeLogin — обмен вставленного кода «code#state» на токены;
// возвращает содержимое .anthropic_oauth.json.
func finishClaudeLogin(ctx context.Context, email, pasted string) ([]byte, error) {
	pendingMu.Lock()
	p, ok := pendingClaudes[email]
	pendingMu.Unlock()
	if !ok || time.Now().After(p.expires) {
		return nil, errors.New("вход не начат или устарел — нажмите «Войти через Claude» ещё раз")
	}
	pasted = strings.TrimSpace(pasted)
	code, state, _ := strings.Cut(pasted, "#")
	if code == "" {
		return nil, errors.New("вставьте код со страницы Anthropic целиком")
	}
	if state != "" && state != p.state {
		return nil, errors.New("код от другой попытки входа — начните вход заново")
	}
	body, _ := json.Marshal(map[string]string{
		"grant_type": "authorization_code", "client_id": claudeOAuthClientID, "code": code,
		"state": p.state, "redirect_uri": claudeRedirectURI, "code_verifier": p.verifier,
	})
	var lastErr error
	for _, u := range claudeTokenURLs {
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		// UA claude-code/… или браузера Anthropic отвечает 429 (как в Hermes).
		req.Header.Set("User-Agent", "axios/1.7.9")
		var tok struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
			ExpiresIn    int64  `json:"expires_in"`
		}
		if err := doOAuth(req, &tok); err != nil {
			lastErr = err
			continue
		}
		if tok.AccessToken == "" || tok.RefreshToken == "" {
			lastErr = errors.New("Anthropic не вернул токены")
			continue
		}
		if tok.ExpiresIn <= 0 {
			tok.ExpiresIn = 3600
		}
		pendingMu.Lock()
		delete(pendingClaudes, email)
		pendingMu.Unlock()
		return json.Marshal(map[string]any{"accessToken": tok.AccessToken, "refreshToken": tok.RefreshToken,
			"expiresAt": time.Now().Add(time.Duration(tok.ExpiresIn) * time.Second).UnixMilli()})
	}
	return nil, fmt.Errorf("вход в Claude не удался: %w", lastErr)
}

// ─── OAuth: ChatGPT / Codex (вход по коду устройства) ────────────────────────

const (
	codexOAuthClientID   = "app_EMoamEEZ73f0CkXaXp7hrann"
	codexVerificationURL = "https://auth.openai.com/codex/device"
	codexRedirectURI     = "https://auth.openai.com/deviceauth/callback"
)

// codexEndpoints — адреса OpenAI (в тестах подменяются).
var codexEndpoints = struct{ UserCode, DeviceToken, Token string }{
	"https://auth.openai.com/api/accounts/deviceauth/usercode",
	"https://auth.openai.com/api/accounts/deviceauth/token",
	"https://auth.openai.com/oauth/token",
}

func startCodexLogin(ctx context.Context, email string) (pendingCodex, error) {
	body, _ := json.Marshal(map[string]string{"client_id": codexOAuthClientID})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, codexEndpoints.UserCode, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	var out struct {
		UserCode     string `json:"user_code"`
		DeviceAuthID string `json:"device_auth_id"`
		Interval     any    `json:"interval"`
	}
	if err := doOAuth(req, &out); err != nil {
		return pendingCodex{}, fmt.Errorf("вход в ChatGPT не начался: %w", err)
	}
	if out.UserCode == "" || out.DeviceAuthID == "" {
		return pendingCodex{}, errors.New("OpenAI не вернул код устройства")
	}
	interval := 5
	switch v := out.Interval.(type) {
	case float64:
		interval = int(v)
	case string:
		// осознанно игнорируем: при нечисловой строке interval останется 5 —
		// безопасное значение по умолчанию.
		// осознанно игнорируем: ошибка не влияет на результат операции.
		_, _ = fmt.Sscan(v, &interval)
	}
	if interval < 3 {
		interval = 3
	}
	p := pendingCodex{deviceAuthID: out.DeviceAuthID, userCode: out.UserCode, interval: interval, expires: time.Now().Add(15 * time.Minute)}
	pendingMu.Lock()
	pendingCodexes[email] = p
	pendingMu.Unlock()
	return p, nil
}

// pollCodexLogin — один опрос входа; done=false — пользователь ещё не ввёл
// код. По успеху возвращает содержимое auth.json профиля.
func pollCodexLogin(ctx context.Context, email string) (authJSON []byte, done bool, err error) {
	pendingMu.Lock()
	p, ok := pendingCodexes[email]
	pendingMu.Unlock()
	if !ok || time.Now().After(p.expires) {
		return nil, false, errors.New("вход не начат или код устарел — начните вход заново")
	}
	body, _ := json.Marshal(map[string]string{"device_auth_id": p.deviceAuthID, "user_code": p.userCode})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, codexEndpoints.DeviceToken, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := oauthHTTP.Do(req)
	if err != nil {
		return nil, false, nil // сеть — повторим на следующем опросе
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound {
		return nil, false, nil
	}
	if resp.StatusCode >= 300 {
		return nil, false, fmt.Errorf("вход в ChatGPT: HTTP %d %s", resp.StatusCode, truncate(strings.TrimSpace(string(data)), 200))
	}
	var dev struct {
		AuthorizationCode string `json:"authorization_code"`
		CodeVerifier      string `json:"code_verifier"`
	}
	if err := json.Unmarshal(data, &dev); err != nil || dev.AuthorizationCode == "" {
		return nil, false, errors.New("вход в ChatGPT: неожиданный ответ OpenAI")
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {dev.AuthorizationCode},
		"redirect_uri": {codexRedirectURI}, "client_id": {codexOAuthClientID}, "code_verifier": {dev.CodeVerifier}}
	treq, _ := http.NewRequestWithContext(ctx, http.MethodPost, codexEndpoints.Token, strings.NewReader(form.Encode()))
	treq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var tok struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	if err := doOAuth(treq, &tok); err != nil {
		return nil, false, fmt.Errorf("вход в ChatGPT: %w", err)
	}
	if tok.AccessToken == "" || tok.RefreshToken == "" {
		return nil, false, errors.New("OpenAI не вернул токены")
	}
	pendingMu.Lock()
	delete(pendingCodexes, email)
	pendingMu.Unlock()
	now := time.Now().UTC().Format(time.RFC3339)
	authJSON, err = json.MarshalIndent(map[string]any{
		"version": 1, "updated_at": now, "active_provider": "openai-codex",
		"providers": map[string]any{"openai-codex": map[string]any{
			"tokens":       map[string]string{"access_token": tok.AccessToken, "refresh_token": tok.RefreshToken},
			"last_refresh": now, "auth_mode": "chatgpt",
		}},
		"credential_pool": map[string]any{},
	}, "", "  ")
	return authJSON, true, err
}

func doOAuth(req *http.Request, out any) error {
	resp, err := oauthHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d %s", resp.StatusCode, truncate(strings.TrimSpace(string(data)), 200))
	}
	return json.Unmarshal(data, out)
}
