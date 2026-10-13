package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestRuntimeProfileID(t *testing.T) {
	t.Setenv("HERMES_API_KEY", "shared-key")
	id := runtimeProfileID(" Kirill.Kukharev@raftds.com ")
	if !regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`).MatchString(id) || id != runtimeProfileID("kirill.kukharev@raftds.com") {
		t.Errorf("profile id: %q", id)
	}
	if k := runtimeProfileKey(id); len(k) != 48 || k != runtimeProfileKey(id) || k == runtimeProfileKey(runtimeProfileID("other@raftds.com")) {
		t.Errorf("profile key: %q", k)
	}
}

func TestProfileConfigAndEnsure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HERMES_API_KEY", "shared-key")
	t.Setenv("ARCSPACE_MCP_TOKEN", "mcp-token")
	base := "model:\n  provider: custom\n  base_url: http://arcspace:8080/hermes-llm/v1\n  default: anthropic/claude-opus-5.5\n" +
		"gateway:\n  multiplex_profiles: true\nmcp_servers:\n  arcspace:\n    url: http://arcspace:8080/mcp\nskills:\n  write_approval: true\n"
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}
	parse := func(raw []byte) map[string]any {
		m := map[string]any{}
		if err := yaml.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	raw, err := profileConfig(dir, RuntimeClaude, "claude-sonnet-4-6")
	if err != nil {
		t.Fatal(err)
	}
	c := parse(raw)
	model := c["model"].(map[string]any)
	if model["provider"] != "anthropic" || model["default"] != "claude-sonnet-4-6" || model["base_url"] != nil {
		t.Errorf("claude model: %v", model)
	}
	if c["gateway"] != nil || c["mcp_servers"] == nil || c["auth"].(map[string]any)["adopt_external_logins"] != false {
		t.Errorf("profile config: %v", c)
	}
	if ext := c["skills"].(map[string]any)["external_dirs"].([]any); len(ext) != 1 || ext[0] != "/opt/data/skills" {
		t.Errorf("skills: %v", c["skills"])
	}
	raw, _ = profileConfig(dir, RuntimeCodex, "gpt-5.6-terra")
	if m := parse(raw)["model"].(map[string]any); m["provider"] != "openai-codex" || m["default"] != "gpt-5.6-terra" || m["base_url"] != "https://chatgpt.com/backend-api/codex" {
		t.Errorf("codex model: %v", m)
	}
	raw, _ = profileConfig(dir, RuntimeDevProxy, "anthropic/claude-sonnet-4.6")
	if m := parse(raw)["model"].(map[string]any); m["provider"] != "custom" || m["default"] != "anthropic/claude-sonnet-4.6" {
		t.Errorf("dev proxy model: %v", m)
	}

	pdir, err := ensureProfile(dir, "u-abc", RuntimeClaude, "claude-sonnet-4-6")
	if err != nil {
		t.Fatal(err)
	}
	env, _ := os.ReadFile(filepath.Join(pdir, ".env"))
	if !strings.Contains(string(env), "API_SERVER_KEY="+runtimeProfileKey("u-abc")) || !strings.Contains(string(env), "ARCSPACE_MCP_TOKEN=mcp-token") {
		t.Errorf(".env: %s", env)
	}
	// Права 0600 проверяемы только на Unix (прод — Linux-контейнер); Windows chmod не поддерживает.
	if st, _ := os.Stat(filepath.Join(pdir, ".env")); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf(".env mode %v", st.Mode())
	}
	for _, sub := range []string{"sessions", "memories", "skills"} {
		if st, err := os.Stat(filepath.Join(pdir, sub)); err != nil || !st.IsDir() {
			t.Errorf("missing %s", sub)
		}
	}
	// Повторно — обновление модели, без пересоздания.
	if _, err := ensureProfile(dir, "u-abc", RuntimeCodex, "gpt-5.5"); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(filepath.Join(pdir, "config.yaml"))
	if !strings.Contains(string(cfg), "gpt-5.5") || !strings.Contains(string(cfg), "openai-codex") {
		t.Errorf("updated config: %s", cfg)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "profiles"))
	if len(entries) != 1 {
		t.Errorf("staging left behind: %v", entries)
	}
}

func TestClaudeLogin(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&calls, 1) == 1 {
			w.WriteHeader(http.StatusBadGateway) // основной адрес недоступен → запасной
			return
		}
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.Header.Get("User-Agent") != "axios/1.7.9" || body["grant_type"] != "authorization_code" || body["code"] != "the-code" ||
			body["client_id"] != claudeOAuthClientID || body["code_verifier"] == "" || body["redirect_uri"] != claudeRedirectURI {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"sk-ant-oat01-a","refresh_token":"sk-ant-ort01-r","expires_in":3600}`))
	}))
	t.Cleanup(srv.Close)
	saved := claudeTokenURLs
	claudeTokenURLs = []string{srv.URL + "/primary", srv.URL + "/fallback"}
	t.Cleanup(func() { claudeTokenURLs = saved })

	email := "a@b.c"
	u, _ := url.Parse(startClaudeLogin(email))
	q := u.Query()
	if u.Host != "claude.ai" || q.Get("client_id") != claudeOAuthClientID || q.Get("code_challenge_method") != "S256" || q.Get("scope") != claudeScopes || q.Get("code") != "true" {
		t.Fatalf("authorize url: %s", u)
	}
	if _, err := finishClaudeLogin(context.Background(), email, "the-code#wrong-state"); err == nil {
		t.Error("wrong state accepted")
	}
	cred, err := finishClaudeLogin(context.Background(), email, "the-code#"+q.Get("state"))
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]any
	_ = json.Unmarshal(cred, &c)
	if c["accessToken"] != "sk-ant-oat01-a" || c["refreshToken"] != "sk-ant-ort01-r" || c["expiresAt"].(float64) <= 0 {
		t.Errorf("credentials: %s", cred)
	}
	if _, err := finishClaudeLogin(context.Background(), email, "the-code#"+q.Get("state")); err == nil {
		t.Error("login must be single-use")
	}
}

func TestCodexLogin(t *testing.T) {
	var polls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/usercode":
			_, _ = w.Write([]byte(`{"user_code":"ABCD-1234","device_auth_id":"dev-1","interval":"1"}`))
		case "/devicetoken":
			if atomic.AddInt32(&polls, 1) == 1 {
				w.WriteHeader(http.StatusForbidden) // ещё не подтвердил
				return
			}
			_, _ = w.Write([]byte(`{"authorization_code":"auth-code","code_verifier":"ver"}`))
		case "/token":
			_ = r.ParseForm()
			if r.Form.Get("code") != "auth-code" || r.Form.Get("code_verifier") != "ver" || r.Form.Get("client_id") != codexOAuthClientID {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"eyJ.access","refresh_token":"rt-1","id_token":"x"}`))
		}
	}))
	t.Cleanup(srv.Close)
	saved := codexEndpoints
	codexEndpoints.UserCode, codexEndpoints.DeviceToken, codexEndpoints.Token = srv.URL+"/usercode", srv.URL+"/devicetoken", srv.URL+"/token"
	t.Cleanup(func() { codexEndpoints = saved })

	ctx := context.Background()
	p, err := startCodexLogin(ctx, "a@b.c")
	if err != nil || p.userCode != "ABCD-1234" || p.interval != 3 {
		t.Fatalf("start: %+v %v", p, err)
	}
	if _, done, err := pollCodexLogin(ctx, "a@b.c"); done || err != nil {
		t.Fatalf("first poll must be pending: %v %v", done, err)
	}
	authJSON, done, err := pollCodexLogin(ctx, "a@b.c")
	if !done || err != nil {
		t.Fatalf("second poll: %v %v", done, err)
	}
	var a struct {
		Version   int `json:"version"`
		Providers map[string]struct {
			Tokens   map[string]string `json:"tokens"`
			AuthMode string            `json:"auth_mode"`
		} `json:"providers"`
	}
	_ = json.Unmarshal(authJSON, &a)
	pc := a.Providers["openai-codex"]
	if a.Version != 1 || pc.Tokens["access_token"] != "eyJ.access" || pc.Tokens["refresh_token"] != "rt-1" || pc.AuthMode != "chatgpt" {
		t.Errorf("auth.json: %s", authJSON)
	}
	if _, _, err := pollCodexLogin(ctx, "a@b.c"); err == nil {
		t.Error("finished login must not poll again")
	}
}
