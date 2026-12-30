package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"arcspace/backend/internal/plantuml"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// --- Запрос/ответ ---

type GitLabExportReq struct {
	// ProjectName — имя для path/названия нового GitLab-проекта (slug).
	ProjectName string `json:"projectName"`
	// DisplayName — человекочитаемое имя для документов (ADR, отчёт, README).
	DisplayName string `json:"displayName,omitempty"`
	// Namespace — группа/неймспейс GitLab (пусто — личный неймспейс токена).
	Namespace string `json:"namespace,omitempty"`
}

type GitLabExportResp struct {
	Status           string   `json:"status"`
	GitLabProjectID  int      `json:"gitlabProjectId"`
	GitLabProjectURL string   `json:"gitlabProjectUrl"`
	FilesCount       int      `json:"filesCount"`
	Warnings         []string `json:"warnings,omitempty"`
}

// --- Основной хендлер ---

func ExportToGitLab(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, projectID, gitlabURL, gitlabToken string) {
	if gitlabToken == "" {
		JSONError(w, "GITLAB_TOKEN not configured", http.StatusBadGateway)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancel()

	var reqBody GitLabExportReq
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		JSONError(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(reqBody.ProjectName) == "" {
		JSONError(w, "projectName is required", http.StatusBadRequest)
		return
	}

	var requirements string
	var resultJSON []byte
	err := pool.QueryRow(ctx,
		`SELECT requirements, result FROM saved_projects WHERE id=$1`, projectID).Scan(&requirements, &resultJSON)
	if err == pgx.ErrNoRows {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	if err != nil {
		slog.Error("get project", "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}

	var resp AnalysisResponse
	if len(resultJSON) > 0 {
		_ = json.Unmarshal(resultJSON, &resp)
	}

	displayName := reqBody.DisplayName
	if strings.TrimSpace(displayName) == "" {
		displayName = reqBody.ProjectName
	}
	slug := slugify(reqBody.ProjectName)
	if slug == "" {
		slug = "arcspace-project"
	}
	projectName := slug + "-architecture"

	client := &http.Client{Timeout: 60 * time.Second}

	namespaceID := 0
	if strings.TrimSpace(reqBody.Namespace) != "" {
		ns, err := gitlabResolveNamespace(ctx, client, gitlabURL, gitlabToken, strings.TrimSpace(reqBody.Namespace))
		if err != nil {
			slog.Error("resolve gitlab namespace", "error", err, "namespace", reqBody.Namespace)
			JSONError(w, "gitlab error (namespace): "+err.Error(), http.StatusBadGateway)
			return
		}
		namespaceID = ns
	}

	proj, err := gitlabCreateProject(ctx, client, gitlabURL, gitlabToken, projectName, slug, namespaceID)
	if err != nil {
		slog.Error("create gitlab project", "error", err)
		JSONError(w, "gitlab error (create project): "+err.Error(), http.StatusBadGateway)
		return
	}

	files, warnings := buildArchitectureFiles(&resp, requirements, slug, displayName, ctx)

	filesCount, err := gitlabCommitFiles(ctx, client, gitlabURL, gitlabToken, proj.ID, displayName, files)
	if err != nil {
		slog.Error("gitlab commit", "error", err)
		JSONError(w, "gitlab error (commit): "+err.Error(), http.StatusBadGateway)
		return
	}

	resp.GitLabProjectID = strconv.Itoa(proj.ID)
	resp.GitLabProjectURL = proj.WebURL
	if updatedJSON, err := json.Marshal(resp); err == nil {
		_, _ = pool.Exec(ctx,
			`UPDATE saved_projects SET result=$1, updated_at=NOW() WHERE id=$2`,
			string(updatedJSON), projectID)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(GitLabExportResp{
		Status:           "pushed",
		GitLabProjectID:  proj.ID,
		GitLabProjectURL: proj.WebURL,
		FilesCount:       filesCount,
		Warnings:         warnings,
	})
}

// --- Сборка файлов architecture/ ---

type gitlabFile struct {
	Path    string
	Content string
	Binary  bool
}

func buildArchitectureFiles(resp *AnalysisResponse, requirements, slug, displayName string, ctx context.Context) ([]gitlabFile, []string) {
	var files []gitlabFile
	var warnings []string
	date := time.Now().Format("02.01.2006")

	files = append(files, gitlabFile{Path: "architecture/.gitlab-ci.yml", Content: architectureCITemplate})
	files = append(files, gitlabFile{Path: "architecture/README.md", Content: buildGitLabReadme(displayName, date, slug)})
	files = append(files, gitlabFile{Path: fmt.Sprintf("architecture/adr/adr-000-%s.md", slug), Content: buildADR000(resp, requirements, displayName, date)})

	diagrams := []struct {
		name string
		puml string
	}{
		{"c1_context", diagramPuml(resp.C1Context)},
		{"c2_container", diagramPuml(resp.C2Containers)},
		{"deployment", diagramPuml(resp.Deploy)},
		{"sequence_unified", diagramPuml(resp.Sequence)},
		{"er_diagram", diagramPuml(resp.ER)},
		{"api", diagramPuml(resp.API)},
	}
	for _, d := range diagrams {
		if d.puml == "" {
			continue
		}
		files = append(files, gitlabFile{Path: "architecture/docs/diagrams/" + d.name + ".puml", Content: d.puml})
		png, err := plantuml.RenderPNG(ctx, d.puml)
		if err != nil {
			warnings = append(warnings, "render "+d.name+".png skipped: "+err.Error())
			continue
		}
		files = append(files, gitlabFile{
			Path:    "architecture/docs/images/" + d.name + ".png",
			Content: base64.StdEncoding.EncodeToString(png),
			Binary:  true,
		})
	}

	files = append(files, gitlabFile{Path: "architecture/report/report.md", Content: buildGitLabReport(resp, requirements, displayName, date)})

	spec := strings.TrimSpace(resp.OpenAPISpec)
	if spec == "" && resp.API != nil {
		spec = strings.TrimSpace(resp.API.OpenAPISpec)
	}
	if spec != "" {
		files = append(files, gitlabFile{Path: "architecture/api/openapi.yaml", Content: spec})
	}

	return files, warnings
}

func diagramPuml(d *C4Diagram) string {
	if d == nil {
		return ""
	}
	return strings.TrimSpace(d.PumlCode)
}

// --- Документы ---

func buildGitLabReadme(projectName, date, slug string) string {
	return fmt.Sprintf(`# %s — Architecture Documentation

Проектная документация %s. Сформирована автоматически из ArcSpace (экспорт WBS).

**Дата:** %s

## Содержание документации
- `+"`adr/`"+` — Architectural Decision Records (нулевой ADR-000 с оценкой проекта)
- `+"`docs/`"+` — диаграммы и схемы (C4, deployment, sequence, ER) — исходники .puml и рендеры .png
- `+"`report/report.md`"+` — архитектурный отчёт с WBS-расчётом
- `+"`api/openapi.yaml`"+` — OpenAPI-спецификация (если сгенерирована)

## Architectural Decision Records

| ADR | Название | Статус |
|-----|----------|--------|
| 000 | [%s — контекст и оценка проекта (WBS)](adr/adr-000-%s.md) | Принято |
`, projectName, projectName, date, projectName, slug)
}

func buildADR000(resp *AnalysisResponse, requirements, projectName, date string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# ADR-000: %s — контекст и оценка проекта (WBS)\n\n", projectName))
	b.WriteString("**Статус:** Принято\n")
	b.WriteString("**Дата:** " + date + "\n")
	b.WriteString("**Автор:** ArcSpace (автоматический экспорт из WBS)\n\n")

	b.WriteString("## 1. Контекст\n\n")
	prd := strings.TrimSpace(requirements)
	if prd != "" {
		if len(prd) > 1200 {
			prd = prd[:1200] + "\n…"
		}
		b.WriteString("**PRD (фрагмент):**\n\n> " + strings.ReplaceAll(prd, "\n", "\n> ") + "\n\n")
	} else {
		b.WriteString("Требования не заданы.\n\n")
	}
	if s := strings.TrimSpace(resp.AnalysisSummary); s != "" {
		b.WriteString("**Анализ:**\n\n" + s + "\n\n")
	}

	b.WriteString("## 2. Решение\n\n")
	b.WriteString("Принята оценка трудозатрат и структура проекта на основе WBS-расчёта:\n\n")

	stats := computePhaseStats(resp)
	totalTasks, totalHours, totalCost := 0, 0.0, 0.0
	for _, st := range stats {
		totalTasks += st.tasks
		totalHours += st.hours
		totalCost += st.cost
	}

	b.WriteString(fmt.Sprintf("- Фаз: **%d**\n", len(stats)))
	b.WriteString(fmt.Sprintf("- Эпиков: **%d**\n", len(resp.WBSEpics)))
	b.WriteString(fmt.Sprintf("- Историй: **%d**\n", len(resp.WBSStories)))
	b.WriteString(fmt.Sprintf("- Задач: **%d**\n", totalTasks))
	b.WriteString(fmt.Sprintf("- Суммарные трудозатраты: **%.1f ч**\n", math.Round(totalHours*10)/10))
	if showFinancials() {
		b.WriteString(fmt.Sprintf("- Оценка бюджета: **%s руб** (предварительно, по ставкам ролей WBS)\n", formatMoney(totalCost)))
	}
	b.WriteString("\n")

	if len(stats) > 0 {
		b.WriteString("Распределение по фазам:\n\n")
		writePhaseStatsTable(&b, stats, false)
	} else {
		b.WriteString("WBS не сформирован (нет фаз/задач).\n\n")
	}

	b.WriteString("## 3. Последствия\n\n")
	if len(resp.Risks) > 0 {
		b.WriteString("Ключевые риски:\n\n")
		for _, rk := range resp.Risks {
			title := rk.Title
			if title == "" {
				title = rk.Description
			}
			b.WriteString(fmt.Sprintf("- %s\n", title))
		}
		b.WriteString("\n")
	} else {
		b.WriteString("Риски не выявлены.\n\n")
	}
	b.WriteString("Полный отчёт: `report/report.md`\n")
	return b.String()
}

func buildGitLabReport(resp *AnalysisResponse, requirements, projectName, date string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# Технический отчёт: %s\n\n", projectName))
	b.WriteString("**Дата:** " + date + "\n")
	b.WriteString("**Источник:** ArcSpace (автоматический экспорт)\n\n")

	b.WriteString("## 1. Введение\n\n")
	prd := strings.TrimSpace(requirements)
	if prd != "" {
		if len(prd) > 800 {
			prd = prd[:800] + "…"
		}
		b.WriteString(prd + "\n\n")
	}
	if s := strings.TrimSpace(resp.AnalysisSummary); s != "" {
		b.WriteString("**Резюме анализа:** " + s + "\n\n")
	}

	if d := resp.C1Context; d != nil && strings.TrimSpace(d.Summary) != "" {
		b.WriteString("## 2. System Context (C1)\n\n" + strings.TrimSpace(d.Summary) + "\n\n")
	}
	if d := resp.C2Containers; d != nil && strings.TrimSpace(d.Summary) != "" {
		b.WriteString("## 3. Containers (C2)\n\n" + strings.TrimSpace(d.Summary) + "\n\n")
	}

	b.WriteString("## 4. WBS-расчёт\n\n")
	stats := computePhaseStats(resp)
	if len(stats) == 0 {
		b.WriteString("WBS не сформирован.\n\n")
	} else {
		writePhaseStatsTable(&b, stats, true)
	}

	if len(resp.Risks) > 0 {
		b.WriteString("## 5. Риски\n\n")
		for _, rk := range resp.Risks {
			b.WriteString(fmt.Sprintf("- **%s** — %s\n", rk.Title, rk.Description))
		}
		b.WriteString("\n")
	}

	b.WriteString("## 6. Architectural Decision Records\n\n")
	b.WriteString("| ADR | Название | Статус |\n")
	b.WriteString("|-----|----------|--------|\n")
	b.WriteString(fmt.Sprintf("| 000 | %s — контекст и оценка проекта (WBS) | Принято |\n", projectName))
	return b.String()
}

// --- WBS-расчёт ---

var defaultRoleRates = map[string]float64{
	"Продакт-менеджер":     6600,
	"Аналитик":             5300,
	"Архитектор":           7300,
	"Тим лид":              6600,
	"Бэкенд-разработчик":   5300,
	"Фронтенд-разработчик": 5300,
	"ML-инженер":           5300,
	"Дизайнер":             5300,
	"DevOps-инженер":       5300,
	"QA-инженер":           4000,
	// Роли Доли (project-estimator, prisma/seed.ts) со ставками Доли.
	"Старший архитектор":           9000,
	"Старший бэкенд-разработчик":   7000,
	"Старший фронтенд-разработчик": 6500,
	"Head of PMs":       8000,
	"CEO":               0,
	"Head of Division":  0,
	"Head of Delivery":  0,
	"Head of Architect": 0,
	"Head of BDMs":      0,
	"BDM":               0,
	"Финансы":           0,
	"Board":             0,
}

func taskRate(t WBSTask) float64 {
	if t.CustomRate != nil && *t.CustomRate > 0 {
		return *t.CustomRate
	}
	if r, ok := defaultRoleRates[t.RoleName]; ok {
		return r
	}
	return 3000
}

func taskCost(t WBSTask) float64 {
	mult := 1.0
	if t.RiskMultiplier != nil {
		mult = *t.RiskMultiplier
	}
	return math.Round(t.EstimatedHours * taskRate(t) * mult)
}

// showFinancials — показывать ли стоимость работ (бюджет, ставки) в отчётах.
// По требованию заказчика стоимость скрыта; вернуть: SHOW_FINANCIALS=true.
func showFinancials() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("SHOW_FINANCIALS")), "true")
}

// writePhaseStatsTable — таблица «Фаза | Эпиков | Историй | Задач | Часы»
// (+ «Стоимость, руб», если стоимость не скрыта) и строка «Итого».
func writePhaseStatsTable(b *strings.Builder, stats []phaseStats, withTotal bool) {
	money := showFinancials()
	if money {
		b.WriteString("| Фаза | Эпиков | Историй | Задач | Часы | Стоимость, руб |\n")
		b.WriteString("|------|--------|---------|-------|------|----------------|\n")
	} else {
		b.WriteString("| Фаза | Эпиков | Историй | Задач | Часы |\n")
		b.WriteString("|------|--------|---------|-------|------|\n")
	}
	var epics, stories, tasks int
	var hours, cost float64
	row := func(name string, e, s, t int, h, c float64) {
		line := fmt.Sprintf("| %s | %d | %d | %d | %.1f |", name, e, s, t, math.Round(h*10)/10)
		if money {
			line += " " + formatMoney(c) + " |"
		}
		b.WriteString(line + "\n")
	}
	for _, st := range stats {
		epics, stories, tasks = epics+st.epics, stories+st.stories, tasks+st.tasks
		hours, cost = hours+st.hours, cost+st.cost
		row(st.name, st.epics, st.stories, st.tasks, st.hours, st.cost)
	}
	if withTotal {
		row("**Итого**", epics, stories, tasks, hours, cost)
	}
	b.WriteString("\n")
}

func formatMoney(v float64) string {
	iv := int64(math.Round(v))
	s := strconv.FormatInt(iv, 10)
	if len(s) <= 3 {
		return s
	}
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	return strings.Join(parts, " ")
}

type phaseStats struct {
	name    string
	epics   int
	stories int
	tasks   int
	hours   float64
	cost    float64
}

func computePhaseStats(resp *AnalysisResponse) []phaseStats {
	phaseEpicIDs := map[string][]string{}
	for _, e := range resp.WBSEpics {
		phaseEpicIDs[e.PhaseID] = append(phaseEpicIDs[e.PhaseID], e.ID)
	}
	epicStoryIDs := map[string][]string{}
	for _, s := range resp.WBSStories {
		epicStoryIDs[s.EpicID] = append(epicStoryIDs[s.EpicID], s.ID)
	}
	epicByID := map[string]WBSEpic{}
	for _, e := range resp.WBSEpics {
		epicByID[e.ID] = e
	}
	storyByID := map[string]WBSStory{}
	for _, s := range resp.WBSStories {
		storyByID[s.ID] = s
	}

	stats := make([]phaseStats, 0, len(resp.WBSPhases))
	for _, p := range resp.WBSPhases {
		st := phaseStats{name: p.Name}
		for _, eid := range phaseEpicIDs[p.ID] {
			st.epics++
			st.stories += len(epicStoryIDs[eid])
		}
		for _, t := range tasksForTotals(resp.WBSTasks) {
			story, ok := storyByID[t.StoryID]
			if !ok {
				continue
			}
			epic, ok := epicByID[story.EpicID]
			if !ok || epic.PhaseID != p.ID {
				continue
			}
			// Работа без норматива не входит в итоги, пока риск не подтверждён.
			if !countableTask(t) {
				continue
			}
			st.tasks++
			st.hours += t.EstimatedHours
			st.cost += taskCost(t)
		}
		stats = append(stats, st)
	}
	sort.SliceStable(stats, func(i, j int) bool { return stats[i].name < stats[j].name })
	return stats
}

// --- Slug / транслит ---

var translitMap = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh",
	'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o",
	'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "h", 'ц': "ts",
	'ч': "ch", 'ш': "sh", 'щ': "shch", 'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu",
	'я': "ya",
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	dash := false
	for _, ch := range s {
		if unicode.Is(unicode.Cyrillic, ch) {
			b.WriteString(translitMap[ch])
			dash = false
			continue
		}
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') {
			b.WriteRune(ch)
			dash = false
			continue
		}
		if !dash {
			b.WriteRune('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 63 {
		out = strings.Trim(out[:63], "-")
	}
	return out
}

// --- GitLab API v4 ---

func gitlabDo(ctx context.Context, client *http.Client, method, gitlabURL, token, path string, body any) ([]byte, error) {
	base := strings.TrimRight(gitlabURL, "/")
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+"/api/v4"+path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("PRIVATE-TOKEN", token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, &gitlabHTTPError{Method: method, Path: path, StatusCode: resp.StatusCode, Body: truncateStr(string(b), 300)}
	}
	return b, nil
}

// gitlabHTTPError сохраняет статус ответа: создание разрешено только когда
// поиск вернул точный 404, а не при ошибке прав, лимита или сети.
type gitlabHTTPError struct {
	Method     string
	Path       string
	StatusCode int
	Body       string
}

func (e *gitlabHTTPError) Error() string {
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.Path, e.StatusCode, e.Body)
}

func gitlabNotFound(err error) bool {
	var httpErr *gitlabHTTPError
	return errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound
}

func truncateStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

type gitlabNamespace struct {
	ID       int    `json:"id"`
	Path     string `json:"path"`
	FullPath string `json:"full_path"`
	Kind     string `json:"kind"`
}

func gitlabResolveNamespace(ctx context.Context, client *http.Client, gitlabURL, token, name string) (int, error) {
	b, err := gitlabDo(ctx, client, http.MethodGet, gitlabURL, token,
		"/namespaces?search="+url.QueryEscape(name), nil)
	if err != nil {
		return 0, err
	}
	var list []gitlabNamespace
	if err := json.Unmarshal(b, &list); err != nil {
		return 0, fmt.Errorf("unexpected namespaces response: %w", err)
	}
	for _, ns := range list {
		if ns.FullPath == name || ns.Path == name {
			return ns.ID, nil
		}
	}
	if len(list) > 0 {
		return list[0].ID, nil
	}
	return 0, fmt.Errorf("namespace %q not found", name)
}

type gitlabNewProject struct {
	Name          string `json:"name"`
	Path          string `json:"path"`
	NamespaceID   int    `json:"namespace_id,omitempty"`
	Visibility    string `json:"visibility"`
	DefaultBranch string `json:"default_branch"`
}

type gitlabProjectInfo struct {
	ID     int    `json:"id"`
	WebURL string `json:"web_url"`
}

func gitlabCreateProject(ctx context.Context, client *http.Client, gitlabURL, token, name, path string, namespaceID int) (*gitlabProjectInfo, error) {
	b, err := gitlabDo(ctx, client, http.MethodPost, gitlabURL, token, "/projects", gitlabNewProject{
		Name:          name,
		Path:          path,
		NamespaceID:   namespaceID,
		Visibility:    "internal",
		DefaultBranch: "main",
	})
	if err != nil {
		return nil, err
	}
	var p gitlabProjectInfo
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, fmt.Errorf("unexpected create response: %w", err)
	}
	if p.ID == 0 {
		return nil, fmt.Errorf("unexpected create response: %s", truncateStr(string(b), 200))
	}
	return &p, nil
}

type gitlabCommitAction struct {
	Action   string `json:"action"`
	FilePath string `json:"file_path"`
	Content  string `json:"content"`
	Encoding string `json:"encoding,omitempty"`
}

type gitlabCommitReq struct {
	Branch        string               `json:"branch"`
	CommitMessage string               `json:"commit_message"`
	Actions       []gitlabCommitAction `json:"actions"`
}

func gitlabCommitFiles(ctx context.Context, client *http.Client, gitlabURL, token string, projectID int, commitMsg string, files []gitlabFile) (int, error) {
	if len(files) == 0 {
		return 0, fmt.Errorf("no files to commit")
	}
	actions := make([]gitlabCommitAction, 0, len(files))
	for _, f := range files {
		a := gitlabCommitAction{Action: "create", FilePath: f.Path, Content: f.Content}
		if f.Binary {
			a.Encoding = "base64"
		}
		actions = append(actions, a)
	}
	_, err := gitlabDo(ctx, client, http.MethodPost, gitlabURL, token,
		fmt.Sprintf("/projects/%d/repository/commits", projectID),
		gitlabCommitReq{
			Branch:        "main",
			CommitMessage: "Architecture export from ArcSpace: " + commitMsg,
			Actions:       actions,
		})
	if err != nil {
		return 0, err
	}
	return len(actions), nil
}

// architectureCITemplate — копия шаблона architecture/.gitlab-ci.yml (рендер схем, отчёт, Pages).
const architectureCITemplate = `stages:
  - test
  - build-backend
  - build-diagrams
  - build-report
  - deploy

# 1. Go тесты и линтинг
lint-and-test:
  stage: test
  image: golang:1.25-alpine
  script:
    - cd backend
    - go vet ./...
    - go test ./...

# 2. Сборка Go-бэкенда
build-go:
  stage: build-backend
  image: golang:1.25-alpine
  script:
    - cd backend && go build -o arcspace-server ./cmd/server
  artifacts:
    paths:
      - backend/arcspace-server
    expire_in: 1 week

# 3. Рендеринг PlantUML-диаграмм в SVG
render-diagrams:
  stage: build-diagrams
  image:
    name: plantuml/plantuml-server:jetty
    entrypoint: [""]
  script:
    - mkdir -p architecture/docs/images
    - |
      for file in architecture/docs/diagrams/*.puml; do
        filename=$(basename "$file" .puml)
        echo "Rendering $file..."
        java -jar /plantuml.jar -tsvg "$file" -o "../images/"
      done
  artifacts:
    paths:
      - architecture/docs/images/
    expire_in: 1 week

# 4. Сборка отчётов
build-report:
  stage: build-report
  image:
    name: pandoc/extra:latest
    entrypoint: [""]
  dependencies:
    - render-diagrams
  before_script:
    - apk update && apk add font-dejavu make chromium
  script:
    - cd architecture/report && make pdf html
  artifacts:
    paths:
      - architecture/report/report.pdf
      - architecture/report/report.html
    expire_in: 4 weeks

# 5. Публикация GitLab Pages
pages:
  stage: deploy
  image:
    name: redocly/cli:latest
    entrypoint: [""]
  dependencies:
    - render-diagrams
    - build-report
  script:
    - mkdir -p public
    - cp architecture/report/report.pdf public/architecture_report.pdf
    - cp architecture/report/report.html public/report.html
    - redocly build-docs architecture/api/openapi.yaml -o public/api.html
    - |
      echo '<html>
      <head>
        <meta charset="utf-8">
        <title>Архитектурный портал</title>
        <style>
          body { font-family: sans-serif; margin: 40px; line-height: 1.6; }
          a { color: #1e3a8a; text-decoration: none; }
          a:hover { text-decoration: underline; }
          li { margin-bottom: 10px; }
        </style>
      </head>
      <body>
        <h1>Архитектурный портал</h1>
        <ul>
          <li><strong><a href="report.html" target="_blank">Веб-версия архитектурного отчёта</a></strong></li>
          <li><strong><a href="architecture_report.pdf" target="_blank">PDF-отчёт по архитектуре</a></strong></li>
          <li><strong><a href="api.html" target="_blank">OpenAPI контракт (ReDoc)</a></strong></li>
        </ul>
      </body>
      </html>' > public/index.html
  artifacts:
    paths:
      - public
  only:
    - main
`
