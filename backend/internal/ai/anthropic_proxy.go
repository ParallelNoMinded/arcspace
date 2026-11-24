package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/db"
	"arcspace/backend/internal/llmlog"
	"arcspace/backend/internal/mcp"
	"arcspace/backend/internal/observability"
	"arcspace/backend/internal/vault"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pkoukk/tiktoken-go"
)

// fsBuiltinTools — файловые инструменты, доступные только роли admin.
var fsBuiltinTools = map[string]bool{
	"read_file":   true,
	"write_file":  true,
	"list_dir":    true,
	"grep_search": true,
	"rename":      true,
	"create_dir":  true,
	"delete":      true,
}

// filterAdminTools оставляет не-admin пользователям только безопасные
// builtin-инструменты чтения БД; файловые и внешние MCP-инструменты убирает.
func filterAdminTools(tools []openaiTool, role auth.Role) []openaiTool {
	if role.Level() >= auth.RoleAdmin.Level() {
		return tools
	}
	var out []openaiTool
	for _, t := range tools {
		skillName, toolName := parseToolName(t.Function.Name)
		if skillName != "builtin" || fsBuiltinTools[toolName] {
			continue
		}
		out = append(out, t)
	}
	return out
}

func toolAllowedFor(role auth.Role, skillName, toolName string) bool {
	if role.Level() >= auth.RoleAdmin.Level() {
		return true
	}
	return skillName == "builtin" && !fsBuiltinTools[toolName]
}

type anthropicRequest struct {
	areq      *anthropicMsgReq
	client    *http.Client
	baseURL   string
	apiKey    string
	model     string
	model2    string
	provider  string // идентификатор провайдера — попадает в диагностику ошибок (ТЗ п.2)
	keySource string // "env" или "vault:last4" — источник API-ключа (ТЗ п.2)
	msgs      []openaiMsg
	tools     []openaiTool
	mcpHost   *mcp.MCPHost
	role      auth.Role
	session   *db.AgentSession
	deps      *AnthropicDeps
}

// resolveChatModel определяет (провайдер, модель) для чат-запроса.
// Model id может сам содержать "/" (напр. "openrouter/free") — слепая резка
// по первому слэшу давала бы ("openrouter", "free") и 404 No endpoints.
// Поэтому сначала проверяем полное совпадение с известной моделью провайдера
// (стор + vault), и только потом — стандартный Resolve.
func resolveChatModel(ctx context.Context, mr *ModelRouter, store *mcp.ProviderStore, vlt *vault.Vault, email, s string) (string, string) {
	st := strings.TrimSpace(s)
	if st != "" && strings.Contains(st, "/") && store != nil {
		for _, p := range store.List() {
			if st == p.Model || (p.Model2 != "" && st == p.Model2) {
				return p.Name, st
			}
			if vlt != nil && email != "" {
				if _, m := vlt.ResolveEffective(ctx, email, p.Name); m != "" && st == m {
					return p.Name, st
				}
			}
		}
	}
	return mr.Resolve(st)
}

// AnthropicDeps bundles the optional dependencies for thread-aware chat.
type AnthropicDeps struct {
	MR         *ModelRouter
	Store      *mcp.ProviderStore
	MCPHost    *mcp.MCPHost
	Agent      *db.AgentClient // nil — no session persistence
	SkillStore *mcp.SkillStore // nil — no skill context
	ClaudeDir  string          // folder with claude.md files
	Pool       *pgxpool.Pool   // nil — no project context
	Vault      *vault.Vault    // nil/disabled — ключи только из глобального стора
	// Routing — ключ и модель группы «Чат помощника» (администрирование,
	// ADR-036) для тредов без явно выбранной модели; nil — не применяется.
	Routing *TaskRouting
}

func AnthropicHandler(deps AnthropicDeps) http.HandlerFunc {
	client := &http.Client{Timeout: HTTPClientTimeout}

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		var areq anthropicMsgReq
		if err := json.NewDecoder(r.Body).Decode(&areq); err != nil {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
			return
		}

		role := auth.ContextRole(r.Context())

		// Thread-aware mode: load the session (owner-checked), apply its
		// provider/model, inject connected context, restrict tools.
		var sess *db.AgentSession
		if deps.Agent != nil && areq.SessionID != "" {
			email := auth.ContextEmail(r.Context())
			loaded, err := deps.Agent.GetSession(r.Context(), areq.SessionID, email)
			if err != nil {
				slog.Warn("agent session load", "session_id", areq.SessionID, "error", err)
				http.Error(w, `{"error":"session not found"}`, http.StatusNotFound)
				return
			}
			sess = loaded
		}

		providerID, modelName := resolveChatModel(r.Context(), deps.MR, deps.Store, deps.Vault, auth.ContextEmail(r.Context()), areq.Model)
		if sess != nil && sess.Provider != "" && sess.Model != "" {
			providerID, modelName = resolveChatModel(r.Context(), deps.MR, deps.Store, deps.Vault, auth.ContextEmail(r.Context()), sess.Model)
		}
		// NVIDIA API отвечает 410/404 на имена моделей без префикса "nvidia/"
		modelName = mcp.NormalizeNvidiaModel(providerID, modelName)
		prov := deps.Store.Get(providerID)
		if prov == nil {
			slog.Error("provider not found", "provider_id", providerID)
			http.Error(w, fmt.Sprintf(`{"error":"provider %q not found"}`, providerID), http.StatusBadRequest)
			return
		}

		baseURL := prov.BaseURL
		if !strings.HasSuffix(baseURL, "/chat/completions") {
			baseURL = strings.TrimRight(baseURL, "/") + "/chat/completions"
		}

		// Ключ: персональный (точный по (provider, model)) → персональный
		// провайдер-уровень → общий ключ владельца (provider, model) →
		// глобальный legacy (GlobalOwner) → env-стор. Плейнтекст наружу не
		// отдаётся; логируем только факт и last4.
		// Явный выбор общей модели на треде (session.model_owner) исполняется
		// ровно ключом её владельца; если общая модель более недоступна — 422
		// MODEL_KEY_REVOKED, тред обязан перевыбрать модель.
		apiKey := prov.APIKey
		keySource := "env"
		revoked := false
		if deps.Vault != nil {
			apiKey, keySource, revoked = resolveChatKey(r.Context(), deps, auth.ContextEmail(r.Context()), sess, providerID, modelName)
		}
		model2 := prov.Model2
		// Треды без явно выбранной модели — ключ и модель группы «Чат помощника».
		if sess == nil || sess.Model == "" {
			if rr, ok, err := deps.Routing.Resolve(r.Context(), GroupChat); ok {
				if err != nil {
					slog.Warn("chat task route", "error", err)
					http.Error(w, fmt.Sprintf(`{"type":"error","error":{"type":"error","message":%q}}`, "модель чата: "+err.Error()), http.StatusServiceUnavailable)
					return
				}
				providerID, modelName, apiKey, model2, revoked = rr.Provider, rr.Model, rr.Key, "", false
				keySource = rr.KeySource + " " + KeyHint(rr.Key)
				baseURL = rr.BaseURL
				if !strings.HasSuffix(baseURL, "/chat/completions") {
					baseURL = strings.TrimRight(baseURL, "/") + "/chat/completions"
				}
			}
		}
		if revoked {
			slog.Warn("model key revoked", "provider", providerID, "model", modelName, "session", areq.SessionID)
			http.Error(w, `{"type":"error","error":{"type":"error","message":"MODEL_KEY_REVOKED"}}`, http.StatusUnprocessableEntity)
			return
		}

		if areq.MaxTokens == 0 {
			areq.MaxTokens = DefaultMaxTokens
		}

		if areq.System == nil {
			if sess != nil {
				areq.System = buildContextSystemPrompt(deps.MCPHost, &deps, sess, areq.Context)
			} else {
				areq.System = injectSystemPrompt(deps.MCPHost)
			}
		}

		msgs := deps.MR.convertMessages(&areq)
		if len(msgs) == 0 {
			http.Error(w, `{"error":"no messages"}`, http.StatusBadRequest)
			return
		}

		tools := filterAdminTools(convertTools(areq.Tools, deps.MCPHost), role)
		if sess != nil && len(sess.MCPNames) > 0 {
			tools = filterToolsByMCP(tools, sess.MCPNames)
		}

		req := &anthropicRequest{
			areq:      &areq,
			client:    client,
			baseURL:   baseURL,
			apiKey:    apiKey,
			model:     modelName,
			model2:    model2,
			provider:  providerID,
			keySource: keySource,
			msgs:      msgs,
			tools:     tools,
			mcpHost:   deps.MCPHost,
			role:      role,
			session:   sess,
			deps:      &deps,
		}

		if areq.Stream {
			handleAnthropicStream(w, r, req)
		} else {
			handleAnthropicNonStreaming(w, r, req)
		}
	}
}

// filterToolsByMCP keeps builtin tools always and only the MCP servers the
// user has connected to the thread.
func filterToolsByMCP(tools []openaiTool, mcpNames []string) []openaiTool {
	allowed := make(map[string]bool, len(mcpNames))
	for _, n := range mcpNames {
		allowed[n] = true
	}
	var out []openaiTool
	for _, t := range tools {
		skillName, _ := parseToolName(t.Function.Name)
		if skillName == "builtin" || allowed[skillName] {
			out = append(out, t)
		}
	}
	return out
}

// resolveChatKey выбирает API-ключ для запроса в порядке приоритета:
//   1. явный выбор общей модели на треде (session.model_owner) — только ключ
//      её владельца; если общая модель удалена/отозвана — (revoked=true);
//   2. персональный ключ по точной модели (provider, model);
//   3. персональный ключ на уровне провайдера (model='');
//   4. общий ключ (provider, model) как фолбэк для пользователей без своих ключей;
//   5. глобальный legacy-ключ (GlobalOwner, кастомные провайдеры на env);
//   6. env-стор ProviderStore (ключ кастомного провайдера / ADMIN).
func resolveChatKey(ctx context.Context, deps AnthropicDeps, email string, sess *db.AgentSession, providerID, modelName string) (string, string, bool) {
	if sess != nil && sess.ModelOwner != "" {
		owner, k, _ := deps.Vault.ResolveShared(ctx, providerID, modelName)
		if owner == sess.ModelOwner && k != "" {
			return k, "vault:shared:" + keyLast4(k), false
		}
		slog.Warn("shared model no longer available",
			"provider", providerID, "model", modelName, "owner", sess.ModelOwner)
		return "", "", true
	}
	if email != "" {
		if k, _ := deps.Vault.ResolveModel(ctx, email, providerID, modelName); k != "" {
			return k, "vault:personal:" + keyLast4(k), false
		}
		if k, _ := deps.Vault.Resolve(ctx, email, providerID); k != "" {
			return k, "vault:" + keyLast4(k), false
		}
	}
	if _, k, _ := deps.Vault.ResolveShared(ctx, providerID, modelName); k != "" {
		return k, "vault:shared:" + keyLast4(k), false
	}
	if k, _ := deps.Vault.Resolve(ctx, vault.GlobalOwner, providerID); k != "" {
		return k, "vault:global:" + keyLast4(k), false
	}
	return "", "env", false
}

const (
	contextProjectLimit  = 16_000 // chars for all connected projects
	contextClaudeMdLimit = 8_000  // chars per claude.md file
	contextRequirements  = 4_000  // chars of requirements per project
	contextTotalLimit    = 60_000 // chars for the whole injected context
)

// buildContextSystemPrompt renders the base prompt plus the context the user
// connected to the thread: projects, skills, claude.md files and MCP servers.
func buildContextSystemPrompt(mcpHost *mcp.MCPHost, deps *AnthropicDeps, sess *db.AgentSession, pageContext *chatContext) json.RawMessage {
	base := injectSystemPrompt(mcpHost)
	var sb strings.Builder
	sb.WriteString(strings.TrimSuffix(string(base), "\n"))
	sb.WriteString("\n\n## Connected context\n")
	sb.WriteString("The following context was explicitly connected to this dialog by the user. " +
		"Use it to answer questions about the connected projects, skills, guidelines and tools.\n")
	sb.WriteString("IMPORTANT: Answer questions about the connected skills, projects, files and MCP servers " +
		"directly from this context. Do NOT call tools when the answer is already available here " +
		"(e.g. \"what skills do you have\", \"what is connected\"). " +
		"After calling tools, ALWAYS finish your reply with a plain-text answer to the user.\n")
	if pageContext != nil && strings.TrimSpace(pageContext.Page) != "" {
		sb.WriteString("\n### Current workspace page\nThe user is currently viewing: ")
		sb.WriteString(truncateChars(strings.TrimSpace(pageContext.Page), 300))
		if name := strings.TrimSpace(pageContext.ProjectName); name != "" {
			sb.WriteString(" (project: " + truncateChars(name, 300) + ")")
		}
		sb.WriteString(". Use this as the focus of the answer.\n")
	}

	if deps.Pool != nil && len(sess.ProjectIDs) > 0 {
		sb.WriteString("\n### Connected projects\n")
		budget := contextProjectLimit
		for _, pid := range sess.ProjectIDs {
			if budget <= 0 {
				break
			}
			var req string
			var result []byte
			err := deps.Pool.QueryRow(context.Background(),
				`SELECT requirements, COALESCE(result::text, '') FROM saved_projects WHERE id = $1`, pid,
			).Scan(&req, &result)
			if err != nil {
				continue
			}
			req = truncateChars(req, contextRequirements)
			summary := projectSummary(result)
			block := fmt.Sprintf("\n#### Project %s\n%s\n%s\n", pid, req, summary)
			if len(block) > budget {
				block = truncateChars(block, budget)
			}
			sb.WriteString(block)
			budget -= len(block)
		}
	}
	if deps.Pool != nil && pageContext != nil && pageContext.DiagramTab != "" && len(sess.ProjectIDs) > 0 {
		if key, ok := diagramResultKey(pageContext.DiagramTab); ok {
			var result []byte
			err := deps.Pool.QueryRow(context.Background(),
				`SELECT COALESCE(result::text, '') FROM saved_projects WHERE id = $1`, sess.ProjectIDs[0],
			).Scan(&result)
			if err == nil {
				if code := diagramSource(result, key, pageContext.DiagramTab, pageContext.DiagramView); code != "" {
					sb.WriteString("\n### Current diagram source\n")
					view := pageContext.DiagramTab
					if pageContext.DiagramView != "" && pageContext.DiagramView != "runtime" {
						view += " / " + pageContext.DiagramView
					}
					sb.WriteString("The user is viewing diagram " + view + ". Its current PlantUML source follows. ")
					sb.WriteString("When asked to change this diagram, propose a complete replacement in a fenced ```puml block. Do not claim it was applied; the user must confirm it in the interface. Preserve unrelated elements.\n```puml\n")
					sb.WriteString(truncateChars(code, 18_000))
					sb.WriteString("\n```\n")
				}
			}
		}
	}

	if deps.Pool != nil && pageContext != nil && pageContext.MLDoc != "" && len(sess.ProjectIDs) > 0 {
		sb.WriteString(loadMLDocContext(context.Background(), deps.Pool, sess.ProjectIDs[0], pageContext.MLDoc))
	}

	if deps.SkillStore != nil && len(sess.SkillNames) > 0 {
		sb.WriteString("\n### Connected skills\n")
		for _, name := range sess.SkillNames {
			sk := deps.SkillStore.Get(name)
			if sk == nil {
				continue
			}
			desc := ""
			if sk.SKILL != nil {
				desc = sk.SKILL.Description
			}
			sb.WriteString(fmt.Sprintf("\n#### Skill %s\nDescription: %s\n", name, truncateChars(desc, 500)))
			body, err := os.ReadFile(filepath.Join(sk.Dir, "SKILL.md"))
			if err == nil && len(body) > 0 {
				sb.WriteString("Full SKILL.md content (follow its methodology when the user asks to apply this skill):\n")
				sb.WriteString(truncateChars(string(body), contextClaudeMdLimit) + "\n")
			}
		}
	}

	if deps.ClaudeDir != "" && len(sess.ClaudeMdPaths) > 0 {
		sb.WriteString("\n### Connected claude.md files\n")
		for _, name := range sess.ClaudeMdPaths {
			if name == "" || strings.Contains(name, "/") || strings.Contains(name, "\\") || strings.Contains(name, "..") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(deps.ClaudeDir, name))
			if err != nil {
				continue
			}
			sb.WriteString(fmt.Sprintf("\n#### %s\n%s\n", name, truncateChars(string(data), contextClaudeMdLimit)))
		}
	}

	if mcpHost != nil && len(sess.MCPNames) > 0 {
		sb.WriteString("\n### Connected MCP servers and their tools\n")
		bySkill := map[string][]string{}
		for _, t := range mcpHost.AllTools() {
			if containsStr(sess.MCPNames, t.SkillName) {
				bySkill[t.SkillName] = append(bySkill[t.SkillName], t.Tool.Name)
			}
		}
		for _, name := range sess.MCPNames {
			if tools, ok := bySkill[name]; ok && len(tools) > 0 {
				sb.WriteString(fmt.Sprintf("\n#### %s\nTools: %s\n", name, strings.Join(tools, ", ")))
			} else {
				sb.WriteString(fmt.Sprintf("\n#### %s\n(server not running)\n", name))
			}
		}
	}

	prompt := sb.String()
	if len(prompt) > contextTotalLimit {
		prompt = truncateChars(prompt, contextTotalLimit)
	}
	raw, _ := json.Marshal(prompt)
	return raw
}

// projectSummary extracts a compact summary (epics, stories, tasks, hours)
// from the project's analysis result JSON without depending on api types.
func projectSummary(resultJSON []byte) string {
	var raw map[string]interface{}
	if err := json.Unmarshal(resultJSON, &raw); err != nil {
		return ""
	}
	var sb strings.Builder

	if epics, ok := raw["wbsEpics"].([]interface{}); ok && len(epics) > 0 {
		var names []string
		for _, e := range epics {
			if m, ok := e.(map[string]interface{}); ok {
				if n, ok := m["name"].(string); ok {
					names = append(names, n)
				}
			}
		}
		if len(names) > 0 {
			sb.WriteString("WBS epics: " + strings.Join(names, ", ") + "\n")
		}
	}
	if stories, ok := raw["wbsStories"].([]interface{}); ok {
		sb.WriteString(fmt.Sprintf("WBS stories: %d\n", len(stories)))
	}
	totalHours := 0.0
	if tasks, ok := raw["wbsTasks"].([]interface{}); ok {
		for _, t := range tasks {
			if m, ok := t.(map[string]interface{}); ok {
				if h, ok := m["estimatedHours"].(float64); ok {
					totalHours += h
				}
			}
		}
		sb.WriteString(fmt.Sprintf("WBS tasks: %d, total estimated hours: %.0f\n", len(tasks), totalHours))
	}
	if sb.Len() == 0 {
		return ""
	}
	return "Summary: " + strings.TrimSpace(sb.String())
}

func diagramResultKey(tab string) (string, bool) {
	keys := map[string]string{
		"c1": "c1Context", "c2": "c2Containers", "c3": "_c3", "deploy": "_deploy",
		"sequence": "_sequence", "er": "_er",
	}
	key, ok := keys[tab]
	return key, ok
}

func diagramSource(resultJSON []byte, key, tab, view string) string {
	var result map[string]json.RawMessage
	if json.Unmarshal(resultJSON, &result) != nil {
		return ""
	}
	var diagram struct {
		PumlCode    string            `json:"pumlCode"`
		DeployViews map[string]string `json:"deployViews"`
	}
	if json.Unmarshal(result[key], &diagram) != nil {
		return ""
	}
	if tab == "deploy" && view != "" && view != "runtime" && diagram.DeployViews[view] != "" {
		return strings.TrimSpace(diagram.DeployViews[view])
	}
	return strings.TrimSpace(diagram.PumlCode)
}

func truncateChars(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "..."
}

func containsStr(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// proxyPurpose — назначение вызовов чата через Anthropic-совместимый прокси.
const proxyPurpose = "chat.proxy"

// recordProxyCall пишет вызов прокси в журнал LLM и метрику стоимости.
// Прокси ходит к провайдеру напрямую, мимо OpenAICompatibleProvider, и раньше
// его расход не попадал ни в журнал, ни в бюджет.
func recordProxyCall(ctx context.Context, req *anthropicRequest, d time.Duration, in, out int, err error) {
	call := llmlog.Call{Provider: req.provider, Model: req.model, Purpose: proxyPurpose, PromptVersion: PromptVersion,
		Outcome: "ok", DurationMs: d.Milliseconds(), PromptTokens: in, CompletionTokens: out}
	// Chat with one connected project is charged to it; with several the
	// split is unknown, so the call stays on the user only.
	if req.session != nil && len(req.session.ProjectIDs) == 1 {
		call.ProjectID = req.session.ProjectIDs[0]
	}
	if err != nil {
		call.Outcome, call.Error = "error", err.Error()
	} else {
		price, priced := LookupModelPrice(req.model)
		call.CostUSD = CostUSD(price, in, out)
		if !priced && in+out > 0 {
			warnUnpriced(req.model)
		}
	}
	llmlog.RecordContext(ctx, call)
	if m := observability.Global(); m != nil && m.Metrics != nil && call.CostUSD > 0 {
		m.Metrics.AICost.WithLabelValues(req.provider, req.model, proxyPurpose, "USD").Add(call.CostUSD)
	}
}

// persistAssistantMessage saves the final assistant reply into the thread.
func persistAssistantMessage(req *anthropicRequest, content, model string, tokensIn, tokensOut int) {
	if req == nil || req.session == nil || req.deps == nil || req.deps.Agent == nil {
		return
	}
	if _, err := req.deps.Agent.AddMessage(context.Background(), db.AgentMessage{
		SessionID: req.session.ID,
		Role:      "assistant",
		Content:   content,
		Model:     model,
		TokensIn:  tokensIn,
		TokensOut: tokensOut,
	}); err != nil {
		slog.Warn("persist assistant message", "session_id", req.session.ID, "error", err)
	}
}

// setUpstreamHeaders добавляет площадко-специфичные заголовки исходящего
// запроса: agentrouter.org без claude-cli UA отвечает 401
// "unauthorized client detected" (тот же набор, что providerTransport для agentrouter).
// sid — стабильный id диалога для x-opencode-session (шлюзы вроде
// opencode.ai/zen без него отвечают MissingSessionID).
func setUpstreamHeaders(h http.Header, provider, sid string) {
	if strings.EqualFold(provider, "agentrouter") {
		h.Set("User-Agent", "claude-cli/2.1.158 (external, sdk-cli)")
		h.Set("Originator", "claude-cli")
	}
	if sid != "" {
		h.Set(SessionHeader, sid)
	}
}

// chatSessionID — стабильный id диалога для x-opencode-session:
// id треда, иначе email автора.
func chatSessionID(r *http.Request, req *anthropicRequest) string {
	if req != nil && req.session != nil && req.session.ID != "" {
		return req.session.ID
	}
	return auth.ContextEmail(r.Context())
}

func handleAnthropicStream(w http.ResponseWriter, r *http.Request, req *anthropicRequest) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, `{"error":"streaming not supported"}`, http.StatusInternalServerError)
		return
	}

	msgs := truncateMessages(req.msgs, req.tools, MaxContextBytes)
	start := time.Now()

	oaiReq := map[string]interface{}{
		"model":       req.model,
		"messages":    msgs,
		"temperature": req.areq.Temperature,
		"max_tokens":  req.areq.MaxTokens,
		"stream":      true,
	}
	if len(req.tools) > 0 {
		oaiReq["tools"] = req.tools
	}

	doRequest := func(model string) (*http.Response, error) {
		oaiReq["model"] = model
		body, _ := json.Marshal(oaiReq)
		apiReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost,
			req.baseURL, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		apiReq.Header.Set("Content-Type", "application/json")
		apiReq.Header.Set("Authorization", "Bearer "+req.apiKey)
		setUpstreamHeaders(apiReq.Header, req.provider, chatSessionID(r, req))
		return req.client.Do(apiReq)
	}

	httpResp, err := doRequest(req.model)
	if err != nil && req.model2 != "" && req.model2 != req.model && isRetryableUpstreamError(err) {
		slog.Warn("anthropic model fallback", "from", req.model, "to", req.model2, "error", err)
		req.model = req.model2
		httpResp, err = doRequest(req.model)
	}
	if err != nil {
		recordProxyCall(r.Context(), req, time.Since(start), 0, 0, err)
		http.Error(w, `{"error":"upstream unavailable"}`, http.StatusBadGateway)
		return
	}
	defer httpResp.Body.Close()

	// TZ p.2: streaming ignored the upstream status — 402/429 were swallowed
	// and the chat returned an empty reply. Check before message_start.
	if httpResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(httpResp.Body, 8192))
		recordProxyCall(r.Context(), req, time.Since(start), 0, 0, fmt.Errorf("upstream %d", httpResp.StatusCode))
		writeUpstreamError(w, httpResp.StatusCode, req, body)
		return
	}

	fmt.Fprintf(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_%x\",\"type\":\"message\",\"role\":\"assistant\",\"content\":[],\"model\":\"%s\"}}\n\n", time.Now().UnixNano(), req.model)
	flusher.Flush()

	fmt.Fprintf(w, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
	flusher.Flush()

	decoder := json.NewDecoder(httpResp.Body)
	var fullContent strings.Builder
	var reported Usage
	for {
		var streamLine struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if err := decoder.Decode(&streamLine); err != nil {
			break
		}
		if streamLine.Usage != nil {
			mergeUsage(&reported, &Usage{PromptTokens: streamLine.Usage.PromptTokens, CompletionTokens: streamLine.Usage.CompletionTokens})
		}
		if len(streamLine.Choices) == 0 {
			continue
		}
		delta := streamLine.Choices[0].Delta.Content
		if delta != "" {
			fullContent.WriteString(delta)
			escaped := strings.ReplaceAll(delta, "\n", "\\n")
			escaped = strings.ReplaceAll(escaped, "\r", "\\r")
			fmt.Fprintf(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"%s\"}}\n\n", escaped)
			flusher.Flush()
		}
		if streamLine.Choices[0].FinishReason != "" {
			break
		}
	}

	// Usage: что сообщил провайдер, иначе оценка в токенах (раньше output_tokens
	// был длиной текста в байтах, prompt не считался вовсе).
	if reported.PromptTokens == 0 {
		for _, m := range msgs {
			reported.PromptTokens += msgTokens(m)
		}
		for _, t := range req.tools {
			reported.PromptTokens += toolTokens(t)
		}
	}
	if reported.CompletionTokens == 0 {
		reported.CompletionTokens = countTokens(fullContent.String())
	}
	fmt.Fprintf(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\",\"stop_sequence\":null},\"usage\":{\"output_tokens\":%d}}\n\n", reported.CompletionTokens)
	fmt.Fprintf(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	flusher.Flush()
	recordProxyCall(r.Context(), req, time.Since(start), reported.PromptTokens, reported.CompletionTokens, nil)

	content := fullContent.String()
	if content == "" {
		content = "(инструменты вызваны — уточните вопрос, чтобы продолжить)"
	}
	persistAssistantMessage(req, content, req.model, reported.PromptTokens, reported.CompletionTokens)
}

func handleAnthropicNonStreaming(w http.ResponseWriter, r *http.Request, req *anthropicRequest) {
	maxRounds := MaxToolCallRounds
	totalInput := 0
	totalOutput := 0
	finalModel := req.model
	msgs := req.msgs
	tools := req.tools
	usedModel2 := false
	modelAttempts := 0
	const maxModelAttempts = 3
	start := time.Now()

	for round := 0; round < maxRounds; round++ {
		// Truncate oldest messages if the request exceeds the upstream size limit
		msgs = truncateMessages(msgs, tools, MaxContextBytes)

		oaiReq := map[string]interface{}{
			"model":       req.model,
			"messages":    msgs,
			"temperature": req.areq.Temperature,
			"max_tokens":  req.areq.MaxTokens,
		}
		if len(tools) > 0 {
			oaiReq["tools"] = tools
		}

		raw, _ := json.Marshal(oaiReq)
		slog.Debug("anthropic proxy request", "provider", req.model, "model", req.model, "round", round, "tools", len(tools), "msgs", len(msgs), "bytes", len(raw))

		apiReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost,
			req.baseURL, bytes.NewReader(raw))
		if err != nil {
			http.Error(w, `{"error":"upstream request failed"}`, http.StatusBadGateway)
			return
		}
		apiReq.Header.Set("Content-Type", "application/json")
		apiReq.Header.Set("Authorization", "Bearer "+req.apiKey)
		setUpstreamHeaders(apiReq.Header, req.provider, chatSessionID(r, req))

		httpResp, err := req.client.Do(apiReq)
		if err != nil {
			// Фолбэк на запасную модель: только до первого успешного ответа
			// upstream (usedModel2 защищает от повторных фолбэков). История
			// с результатами инструментов валидна для новой модели.
			if !usedModel2 && req.model2 != "" && req.model2 != req.model && isRetryableUpstreamError(err) {
				usedModel2 = true
				modelAttempts = 0
				slog.Warn("anthropic model fallback", "from", req.model, "to", req.model2, "error", err)
				req.model = req.model2
				round = -1
				continue
			}
			if isRetryableUpstreamError(err) && modelAttempts < maxModelAttempts {
				modelAttempts++
				slog.Warn("anthropic proxy retry", "model", req.model, "attempt", modelAttempts, "error", err)
				if !sleepCtx(r.Context(), backoffDelay(modelAttempts)) {
					return
				}
				round = -1
				continue
			}
			recordProxyCall(r.Context(), req, time.Since(start), totalInput, totalOutput, err)
			http.Error(w, `{"error":"upstream unavailable"}`, http.StatusBadGateway)
			return
		}

		body, err := io.ReadAll(httpResp.Body)
		httpResp.Body.Close()
		if err != nil {
			http.Error(w, `{"error":"upstream read failed"}`, http.StatusBadGateway)
			return
		}

		if httpResp.StatusCode != http.StatusOK {
			if !usedModel2 && req.model2 != "" && req.model2 != req.model && isRetryableStatus(httpResp.StatusCode) {
				usedModel2 = true
				modelAttempts = 0
				slog.Warn("anthropic model fallback", "from", req.model, "to", req.model2, "code", httpResp.StatusCode, "body", string(body))
				req.model = req.model2
				round = -1
				continue
			}
			if isRetryableStatus(httpResp.StatusCode) && modelAttempts < maxModelAttempts {
				modelAttempts++
				slog.Warn("anthropic proxy retry", "model", req.model, "attempt", modelAttempts, "code", httpResp.StatusCode, "body", string(body))
				if !sleepCtx(r.Context(), backoffDelay(modelAttempts)) {
					return
				}
				round = -1
				continue
			}
			recordProxyCall(r.Context(), req, time.Since(start), totalInput, totalOutput, fmt.Errorf("upstream %d", httpResp.StatusCode))
			writeUpstreamError(w, httpResp.StatusCode, req, body)
			return
		}

		var oaiResp openaiChatResp
		if err := json.Unmarshal(body, &oaiResp); err != nil {
			slog.Error("anthropic proxy unmarshal", "error", err, "body", string(body))
			http.Error(w, `{"error":"upstream parse failed"}`, http.StatusBadGateway)
			return
		}

		totalInput += oaiResp.Usage.PromptTokens
		totalOutput += oaiResp.Usage.CompletionTokens
		if oaiResp.Model != "" {
			finalModel = oaiResp.Model
		}

		if len(oaiResp.Choices) == 0 {
			http.Error(w, `{"error":"no choices"}`, http.StatusBadGateway)
			return
		}

		choice := oaiResp.Choices[0]
		toolCalls, invalidToolCalls := validToolCalls(choice.Message.ToolCalls)
		if invalidToolCalls > 0 {
			slog.Warn("upstream returned malformed tool call arguments", "model", req.model, "count", invalidToolCalls)
		}
		choice.Message.ToolCalls = toolCalls
		assistantMsg := openaiMsg{Role: "assistant", Content: choice.Message.Content}
		if len(choice.Message.ToolCalls) > 0 {
			assistantMsg.ToolCalls = choice.Message.ToolCalls
		}
		msgs = append(msgs, assistantMsg)

		if len(choice.Message.ToolCalls) == 0 || round == maxRounds-1 {
			content := choice.Message.Content
			if content == "" && len(choice.Message.ToolCalls) > 0 {
				slog.Warn("tool loop exhausted", "model", req.model, "round", round, "toolCalls", len(choice.Message.ToolCalls), "inputTokens", totalInput)
			}
			if content == "" {
				if invalidToolCalls > 0 {
					content = "Модель вернула неполный вызов инструмента. Выберите другую модель и повторите запрос."
				} else {
					content = "(инструменты вызваны — уточните вопрос, чтобы продолжить)"
				}
			}
			resp := anthropicMsgResp{
				ID:         fmt.Sprintf("msg_%x", time.Now().UnixNano()),
				Type:       "message",
				Role:       "assistant",
				Content:    []anthropicContentBlock{{Type: "text", Text: content}},
				Model:      finalModel,
				StopReason: "end_turn",
				Usage: anthropicUsage{
					InputTokens:  totalInput,
					OutputTokens: totalOutput,
				},
			}
			persistAssistantMessage(req, content, finalModel, totalInput, totalOutput)
			recordProxyCall(r.Context(), req, time.Since(start), totalInput, totalOutput, nil)
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(resp)
			return
		}

		msgs = append(msgs, executeToolCalls(r.Context(), choice.Message.ToolCalls, req)...)
	}
}

// validToolCalls leaves only calls whose arguments can safely be sent back to
// an OpenAI-compatible upstream. Some free models return a truncated JSON
// argument string; echoing it in the next tool round makes OpenRouter reject
// the entire conversation with HTTP 400.
func validToolCalls(toolCalls []openaiToolCall) ([]openaiToolCall, int) {
	valid := make([]openaiToolCall, 0, len(toolCalls))
	invalid := 0
	for _, tc := range toolCalls {
		var args map[string]json.RawMessage
		if strings.TrimSpace(tc.Function.Arguments) == "" || json.Unmarshal([]byte(tc.Function.Arguments), &args) != nil || args == nil {
			invalid++
			continue
		}
		valid = append(valid, tc)
	}
	return valid, invalid
}

func executeToolCalls(ctx context.Context, toolCalls []openaiToolCall, req *anthropicRequest) []openaiMsg {
	msgs := make([]openaiMsg, 0, len(toolCalls))
	for _, tc := range toolCalls {
		skillName, toolName := parseToolName(tc.Function.Name)
		if !toolAllowedFor(req.role, skillName, toolName) {
			msgs = append(msgs, openaiMsg{
				Role:       "tool",
				ToolCallID: tc.ID,
				Content:    "Error: tool " + tc.Function.Name + " is not allowed for your role",
			})
			continue
		}
		result, execErr := req.mcpHost.CallTool(ctx, skillName, toolName, json.RawMessage(tc.Function.Arguments))
		resultText := ""
		if execErr != nil {
			resultText = fmt.Sprintf("Error: %s", execErr.Error())
		} else if result != nil && len(result.Content) > 0 {
			for _, c := range result.Content {
				resultText += c.Text
			}
		}
		slog.Info("tool call", "skill", skillName, "tool", toolName, "bytes", len(resultText), "error", execErr != nil)

		msgs = append(msgs, openaiMsg{
			Role:       "tool",
			ToolCallID: tc.ID,
			Content:    resultText,
		})
	}
	return msgs
}

func AnthropicTokenCountHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		var req struct {
			Model    string         `json:"model"`
			Messages []anthropicMsg `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
			return
		}
		tokens := 0
		for _, m := range req.Messages {
			switch v := m.Content.(type) {
			case string:
				tokens += len(strings.Fields(v))
			case []interface{}:
				for _, block := range v {
					if b, ok := block.(map[string]interface{}); ok {
						if t, ok := b["text"].(string); ok {
							tokens += len(strings.Fields(t))
						}
					}
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]int{"input_tokens": tokens})
	}
}

func AnthropicModelsHandler(store *mcp.ProviderStore, vlt *vault.Vault) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		seen := map[string]bool{}
		var data []map[string]interface{}
		add := func(id string) {
			if id != "" && !seen[id] {
				seen[id] = true
				data = append(data, map[string]interface{}{"id": id, "object": "model"})
			}
		}
		// Базово — включённые провайдеры из env-стора (CLI/headless работают
		// без vault). Поверх — персональные модели пользователя и общие.
		for _, p := range store.List() {
			if !p.Enabled {
				continue
			}
			add(p.Name + "/" + p.Model)
			if p.Model2 != "" && p.Model2 != p.Model {
				add(p.Name + "/" + p.Model2)
			}
		}
		if vlt != nil {
			if email := auth.ContextEmail(r.Context()); email != "" {
				for _, e := range vlt.ListOwner(r.Context(), email) {
					if e.Model != "" {
						add(e.Provider + "/" + e.Model)
					}
				}
			}
			for _, e := range vlt.ListShared(r.Context()) {
				if e.Model != "" {
					add(e.Provider + "/" + e.Model)
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
	}
}

func injectSystemPrompt(mcpHost *mcp.MCPHost) json.RawMessage {
	prompt := `You are an AI assistant in ArcSpace. You operate inside /workspace.

## Workspace structure
- /.claude/rules/        — project rules (architecture, code style, security). Read on session start.
- /.claude/commands/     — slash-command workflows: /brainstorm, /define, /design, /build, /ship.
- /.claude/agents/       — sub-agent definitions for specialized tasks (review, test, security audit).
- /.claude/settings.json — agent permissions, hooks, environment config.
- /spec/                 — project requirements, PRDs, API specs, feasibility reports.
- /mcp/                  — MCP server config files.
- /skills/               — skill definitions (SKILL.md with tools, commands, MCP configs).

## Workflow
1. Read /.claude/rules/*.md at start of every session — they define project conventions.
2. Use slash commands from /.claude/commands/ for structured workflows (e.g. /brainstorm → read spec → clarify requirements).
3. Load project specs from /spec/ when the user asks about requirements or architecture.
4. MCP servers defined in /skills/user-mcp.json are running — you can call their tools. Edit env vars (tokens, webhooks) via the UI or directly in user-mcp.json.
5. When the user mentions "skill", check /skills/<name>/SKILL.md for available tools.

Be concise. Focus on the user's task. Use tools when relevant.`

	raw, _ := json.Marshal(prompt)
	return raw
}

const MaxContextBytes = 200_000

var tiktokenOnce sync.Once
var tiktokenEnc *tiktoken.Tiktoken

func getTiktoken() *tiktoken.Tiktoken {
	tiktokenOnce.Do(func() {
		enc, err := tiktoken.GetEncoding("cl100k_base")
		if err != nil {
			slog.Error("tiktoken init failed", "error", err)
			return
		}
		tiktokenEnc = enc
	})
	return tiktokenEnc
}

func countTokens(text string) int {
	enc := getTiktoken()
	if enc == nil {
		return len(text) / 3
	}
	return len(enc.Encode(text, nil, nil))
}

func msgTokens(m openaiMsg) int {
	n := countTokens(m.Content) + 10
	if m.Role == "assistant" && len(m.ToolCalls) > 0 {
		n += 50 * len(m.ToolCalls)
	}
	return n
}

func toolTokens(t openaiTool) int {
	paramsStr := string(t.Function.Parameters)
	return countTokens(t.Function.Name) + countTokens(t.Function.Description) + countTokens(paramsStr) + 10
}

const MaxContextTokens = 80_000

func truncateMessages(msgs []openaiMsg, tools []openaiTool, _ int) []openaiMsg {
	total := 0
	for _, m := range msgs {
		total += msgTokens(m)
	}
	for _, t := range tools {
		total += toolTokens(t)
	}
	if total <= MaxContextTokens {
		return msgs
	}

	var system []openaiMsg
	var history []openaiMsg
	for _, m := range msgs {
		if m.Role == "system" {
			system = append(system, m)
		} else {
			history = append(history, m)
		}
	}

	sysTokens := 0
	for _, m := range system {
		sysTokens += msgTokens(m)
	}
	remaining := MaxContextTokens - sysTokens
	if remaining <= 0 {
		return system
	}

	var kept []openaiMsg
	keptTokens := 0
	for i := len(history) - 1; i >= 0; i-- {
		n := msgTokens(history[i])
		if keptTokens+n > remaining {
			continue
		}
		kept = append(kept, history[i])
		keptTokens += n
	}

	for i, j := 0, len(kept)-1; i < j; i, j = i+1, j-1 {
		kept[i], kept[j] = kept[j], kept[i]
	}

	return append(system, kept...)
}
