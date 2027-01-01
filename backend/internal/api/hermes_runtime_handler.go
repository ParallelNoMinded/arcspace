package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"arcspace/backend/internal/auth"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Личный кабинет → «Рантайм Hermes» (ADR-045): /api/me/hermes-runtime
//   GET                  статус, модели подписок
//   POST /claude/start   ссылка входа claude.ai
//   POST /claude/finish  {code, model?} — код со страницы Anthropic
//   POST /codex/start    код и ссылка входа OpenAI
//   POST /codex/poll     {model?} — завершён ли вход
//   POST /dev/connect    {model?} — только стенд (HERMES_RUNTIME_DEV_PROXY)
//   PUT  /model          {model}
//   POST /check          тестовая задача Hermes в профиле
//   DELETE               отключить: удалить токены из профиля

type runtimeStatus struct {
	Available bool                `json:"available"`
	Reason    string              `json:"reason,omitempty"`
	Connected bool                `json:"connected"`
	Runtime   *HermesRuntime      `json:"runtime,omitempty"`
	Models    map[string][]string `json:"models"`
	DevProxy  bool                `json:"devProxy,omitempty"`
}

// HermesRuntimeHandler — API личного рантайма Hermes текущего пользователя.
func HermesRuntimeHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email := strings.ToLower(strings.TrimSpace(auth.ContextEmail(r.Context())))
		if email == "" {
			JSONError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/me/hermes-runtime"), "/")
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
		defer cancel()
		if path == "" && r.Method == http.MethodGet {
			writeRuntimeStatus(ctx, w, pool, email)
			return
		}
		if !HermesRuntimesEnabled() {
			JSONError(w, "личные рантаймы Hermes не настроены на сервере", http.StatusServiceUnavailable)
			return
		}
		var body struct {
			Code  string `json:"code"`
			Model string `json:"model"`
		}
		if r.Body != nil && r.ContentLength != 0 {
			// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
			_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body)
		}
		connect := func(kind, model string, cred string, credData []byte) {
			if err := connectRuntime(ctx, pool, email, kind, model, cred, credData); err != nil {
				slog.Error("hermes runtime connect", "email", email, "kind", kind, "error", err)
				JSONError(w, "не удалось записать профиль Hermes: "+err.Error(), http.StatusInternalServerError)
				return
			}
			slog.Info("hermes runtime connected", "email", email, "kind", kind, "model", model)
			writeRuntimeStatus(ctx, w, pool, email)
		}
		switch {
		case path == "claude/start" && r.Method == http.MethodPost:
			writeJSON(w, http.StatusOK, map[string]string{"authorizeUrl": startClaudeLogin(email)})
		case path == "claude/finish" && r.Method == http.MethodPost:
			cred, err := finishClaudeLogin(ctx, email, body.Code)
			if err != nil {
				JSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
			connect(RuntimeClaude, pickModel(RuntimeClaude, body.Model), claudeCredFile, cred)
		case path == "codex/start" && r.Method == http.MethodPost:
			p, err := startCodexLogin(ctx, email)
			if err != nil {
				JSONError(w, err.Error(), http.StatusBadGateway)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"userCode": p.userCode, "verificationUrl": codexVerificationURL, "interval": p.interval})
		case path == "codex/poll" && r.Method == http.MethodPost:
			cred, done, err := pollCodexLogin(ctx, email)
			switch {
			case err != nil:
				JSONError(w, err.Error(), http.StatusBadRequest)
			case !done:
				writeJSON(w, http.StatusOK, map[string]string{"status": "pending"})
			default:
				connect(RuntimeCodex, pickModel(RuntimeCodex, body.Model), codexCredFile, cred)
			}
		case path == "dev/connect" && r.Method == http.MethodPost && devProxyEnabled():
			model := strings.TrimSpace(body.Model)
			if model == "" {
				model = "anthropic/claude-sonnet-4.6"
			}
			connect(RuntimeDevProxy, model, "", nil)
		case path == "model" && r.Method == http.MethodPut:
			rt, err := loadRuntime(ctx, pool, email)
			if err != nil || rt == nil {
				JSONError(w, "рантайм не подключён", http.StatusBadRequest)
				return
			}
			model := strings.TrimSpace(body.Model)
			if model == "" {
				JSONError(w, "model required", http.StatusBadRequest)
				return
			}
			if _, err := ensureProfile(HermesDataDir(), rt.Profile, rt.Kind, model); err != nil {
				JSONError(w, "не удалось обновить профиль Hermes: "+err.Error(), http.StatusInternalServerError)
				return
			}
			rt.Model = model
			if err := saveRuntime(ctx, pool, *rt); err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			writeRuntimeStatus(ctx, w, pool, email)
		case path == "check" && r.Method == http.MethodPost:
			checkRuntime(ctx, w, pool, email)
		case path == "" && r.Method == http.MethodDelete:
			if rt, _ := loadRuntime(ctx, pool, email); rt != nil {
				removeProfileCredentials(HermesDataDir(), rt.Profile)
			}
			if _, err := pool.Exec(ctx, `DELETE FROM hermes_runtimes WHERE email=$1`, email); err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			slog.Info("hermes runtime disconnected", "email", email)
			writeRuntimeStatus(ctx, w, pool, email)
		default:
			JSONError(w, "not found", http.StatusNotFound)
		}
	}
}

func pickModel(kind, model string) string {
	if m := strings.TrimSpace(model); m != "" {
		return m
	}
	return RuntimeModels[kind][0]
}

// connectRuntime — профиль Hermes с моделью и токенами подписки + запись в БД.
func connectRuntime(ctx context.Context, pool *pgxpool.Pool, email, kind, model, credFile string, credData []byte) error {
	profile := runtimeProfileID(email)
	dir, err := ensureProfile(HermesDataDir(), profile, kind, model)
	if err != nil {
		return err
	}
	// Другая подписка — убрать токены прежней, чтобы Hermes не взял их.
	removeProfileCredentials(HermesDataDir(), profile)
	if credFile != "" {
		if err := writeFileAtomic(filepath.Join(dir, credFile), credData, 0o600); err != nil {
			return err
		}
	}
	return saveRuntime(ctx, pool, HermesRuntime{Email: email, Kind: kind, Model: model, Profile: profile})
}

func writeRuntimeStatus(ctx context.Context, w http.ResponseWriter, pool *pgxpool.Pool, email string) {
	st := runtimeStatus{Available: HermesRuntimesEnabled(), Models: RuntimeModels, DevProxy: devProxyEnabled()}
	if !st.Available {
		st.Reason = "Hermes или том профилей не настроены на сервере"
	}
	if pool != nil {
		rt, err := loadRuntime(ctx, pool, email)
		if err != nil {
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		st.Runtime, st.Connected = rt, rt != nil
	}
	writeJSON(w, http.StatusOK, st)
}

// checkRuntime — короткая задача Hermes в профиле пользователя: проверяет
// весь путь (профиль, токены подписки, модель).
func checkRuntime(ctx context.Context, w http.ResponseWriter, pool *pgxpool.Pool, email string) {
	cfg, rt, err := runtimeTarget(ctx, pool, email)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	started := time.Now()
	id := "check-" + randomURLSafe(6)
	out, _, err := runHermes(ctx, cfg, id, "arcspace-check-", "Ответь одним словом: готов.",
		"Это проверка подключения. Не вызывай инструменты, просто ответь.", func(string, interface{}) {})
	res := map[string]any{"ok": err == nil, "model": rt.Model, "seconds": fmt.Sprintf("%.1f", time.Since(started).Seconds())}
	if err != nil {
		res["error"] = truncate(err.Error(), 400)
	} else {
		res["reply"] = truncate(strings.TrimSpace(out), 200)
	}
	writeJSON(w, http.StatusOK, res)
}

// writeRuntimeRequired — 409 с кодом hermes_runtime_required: интерфейс
// предлагает открыть личный кабинет и подключить рантайм.
func writeRuntimeRequired(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "code": "hermes_runtime_required"})
}
