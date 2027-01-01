package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"arcspace/backend/internal/db"
	"arcspace/backend/internal/jobs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// MCP-сервер ArcSpace для агента Hermes (ADR-030): POST /mcp, Bearer
// ARCSPACE_MCP_TOKEN. Инструменты работают только для job wbs_hermes в статусе
// running — агент не может читать или менять проекты вне выданного задания.

const prdPageChars = 40000

// ArcspaceMCP — зависимости MCP-сервера.
type ArcspaceMCP struct {
	Pool  *pgxpool.Pool
	Jobs  *jobs.Manager
	Token string
	// Norms — каталог нормативов (в тестах подменяется).
	Norms func(ctx context.Context) normIndex
	// drafts — последний черновик WBS, прошедший check_wbs, по job: submit_wbs
	// без wbs сдаёт его, и агенту не нужно выводить WBS второй раз.
	drafts sync.Map
}

// MCPTokenFromEnv — токен доступа Hermes к MCP-серверу ArcSpace.
func MCPTokenFromEnv() string { return strings.TrimSpace(os.Getenv("ARCSPACE_MCP_TOKEN")) }

func (m *ArcspaceMCP) norms(ctx context.Context) normIndex {
	if m.Norms != nil {
		return m.Norms(ctx)
	}
	return newNormIndex(loadNormCatalogForGeneration(ctx, nil))
}

// Handler — HTTP-обработчик MCP (streamable HTTP без сессий, JSON-ответы).
// Без токена в окружении сервер выключен (404).
func (m *ArcspaceMCP) Handler() http.Handler {
	if m.Token == "" {
		return http.NotFoundHandler()
	}
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return m.server() },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(m.Token)) != 1 {
			JSONError(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func (m *ArcspaceMCP) server() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "arcspace", Version: "1.0.0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "get_wbs_task", Description: "Задание на генерацию WBS: проект, PRD (первая страница), роли, правила сдачи. Вызывай первым."}, m.getWBSTask)
	mcp.AddTool(s, &mcp.Tool{Name: "get_prd", Description: "Страница PRD проекта задания (для длинных PRD): offset — смещение в символах."}, m.getPRD)
	mcp.AddTool(s, &mcp.Tool{Name: "list_norm_categories", Description: "Категории каталога нормативов с числом нормативов."}, m.listNormCategories)
	mcp.AddTool(s, &mcp.Tool{Name: "search_norms", Description: "Поиск нормативов по словам задачи и/или категории: id, название, часы полной (baseHours) и AI-разработки (aiHours), допустимые коэффициенты."}, m.searchNorms)
	mcp.AddTool(s, &mcp.Tool{Name: "calc_norm_hours", Description: "Часы задачи по нормативу и коэффициенту — ровно так ArcSpace посчитает при сдаче: коэффициент приводится к допустимому."}, m.calcNormHours)
	mcp.AddTool(s, &mcp.Tool{Name: "report_progress", Description: "Сообщить о ходе работы — пользователь видит это в очереди задач ArcSpace."}, m.reportProgress)
	m.addCalibrationTools(s)
	mcp.AddTool(s, &mcp.Tool{Name: "check_wbs", Description: "Проверить черновик WBS без сохранения: ошибки приёмки (как у submit_wbs) и проверка консистентности ArcSpace вместе со схемами проекта — скор, замечания к WBS (формулировка, часы, покрытие архитектуры). Принятый черновик запоминается: если исправлять нечего, вызови submit_wbs без wbs."}, m.checkWBS)
	mcp.AddTool(s, &mcp.Tool{Name: "submit_wbs", Description: "Сдать WBS целиком. ArcSpace проверит структуру, роли и нормативы, пересчитает часы по нормативам и сохранит. При ошибках вернёт их список с путями — исправь и сдай снова."}, m.submitWBS)
	return s
}

// activeJob — задача Hermes в работе (одного из types) и id её проекта.
func (m *ArcspaceMCP) activeJob(ctx context.Context, jobID string, types ...jobs.JobType) (*jobs.Job, string, error) {
	if m.Jobs == nil {
		return nil, "", fmt.Errorf("очередь задач недоступна")
	}
	job, err := m.Jobs.Get(ctx, strings.TrimSpace(jobID))
	if err != nil || job == nil {
		return nil, "", fmt.Errorf("задание %q не найдено", jobID)
	}
	allowed := false
	for _, t := range types {
		allowed = allowed || job.Type == t
	}
	if !allowed {
		return nil, "", fmt.Errorf("задание %q — другого типа (%s)", jobID, job.Type)
	}
	if job.Status != jobs.StatusRunning {
		return nil, "", fmt.Errorf("задание %q не выполняется (статус %s)", jobID, job.Status)
	}
	var payload struct {
		ProjectID string `json:"projectId"`
	}
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(job.Payload, &payload)
	if payload.ProjectID == "" {
		return nil, "", fmt.Errorf("у задания нет проекта")
	}
	return job, payload.ProjectID, nil
}

type jobArg struct {
	JobID string `json:"job_id" jsonschema:"job_id из задания"`
}

type wbsTaskInfo struct {
	JobID           string       `json:"job_id"`
	ProjectID       string       `json:"project_id"`
	ProjectName     string       `json:"project_name"`
	PRDChars        int          `json:"prd_chars"`
	PRD             string       `json:"prd" jsonschema:"первая страница PRD; остальное — get_prd(offset)"`
	PRDTruncated    bool         `json:"prd_truncated"`
	AnalysisSummary string       `json:"analysis_summary,omitempty" jsonschema:"сводка архитектурного анализа (C1/C2)"`
	Roles           []string     `json:"roles" jsonschema:"допустимые роли исполнителей"`
	NormCatalogSize int          `json:"norm_catalog_size"`
	Rules           []string     `json:"rules"`
	GuideVersion    int          `json:"guide_version" jsonschema:"версия руководства по оценке — передай её в submit_wbs"`
	Architecture    *ArchContext `json:"architecture,omitempty" jsonschema:"архитектура проекта по схемам и спеке: называй задачи этими терминами (контейнеры, пути API, таблицы)"`
	EstimationGuide string       `json:"estimation_guide" jsonschema:"руководство по оценке (утверждённые ориентиры экспертов и уроки калибровки) — следуй ему"`
	Constraints     string       `json:"constraints,omitempty" jsonschema:"зафиксированные факты и решения паспорта PRD, включая факты из ML Delivery (DS-часть) — обязательны для задач"`
	MLDelivery      string       `json:"ml_delivery,omitempty" jsonschema:"статус документов ML Delivery у проекта с DS-частью"`
}

func (m *ArcspaceMCP) getWBSTask(ctx context.Context, _ *mcp.CallToolRequest, in jobArg) (*mcp.CallToolResult, wbsTaskInfo, error) {
	job, projectID, err := m.activeJob(ctx, in.JobID, jobs.JobWBSHermes)
	if err != nil {
		return nil, wbsTaskInfo{}, err
	}
	var title, prd string
	var summary *string
	var result []byte
	if err := m.Pool.QueryRow(ctx,
		`SELECT COALESCE(title, ''), COALESCE(requirements, ''), result->>'analysisSummary', COALESCE(result, '{}'::jsonb) FROM saved_projects WHERE id=$1`,
		projectID).Scan(&title, &prd, &summary, &result); err != nil {
		return nil, wbsTaskInfo{}, fmt.Errorf("проект не найден")
	}
	page, truncated := runePage(prd, 0, prdPageChars)
	info := wbsTaskInfo{
		JobID:           job.ID,
		ProjectID:       projectID,
		ProjectName:     title,
		PRDChars:        utf8.RuneCountInString(prd),
		PRD:             page,
		PRDTruncated:    truncated,
		Roles:           canonicalRoleNames,
		NormCatalogSize: len(m.norms(ctx)),
		Rules: []string{
			"У каждой истории — задачи обоих наборов: track=full (полная разработка) и track=ai (AI-разработка).",
			"Норматив — только id из search_norms; часы при нормативе ArcSpace считает как норматив × коэффициент (calc_norm_hours).",
			"Без норматива — оставь normId пустым и дай экспертные часы: задача уйдёт в риски на подтверждение.",
			"У каждой задачи — обоснование часов по конкретике задачи (сущности, экраны, интеграции), а не общие слова.",
			"Следуй руководству по оценке (estimation_guide): при противоречии с общими правилами навыка оно важнее.",
			"Если есть architecture — называй задачи её терминами (контейнер, путь API, таблица) и покрой задачами все ресурсы API и таблицы.",
			"Перед сдачей проверь черновик check_wbs и исправь замечания к WBS (wbsFindings).",
			"Сдача — submit_wbs с guide_version (после check_wbs без изменений — без wbs, сдаётся проверенный черновик); при ошибках исправь их и сдай снова.",
		},
	}
	guide, err := currentGuide(ctx, m.Pool)
	if err != nil {
		slog.Error("hermes estimation guide", "job", job.ID, "error", err)
		return nil, wbsTaskInfo{}, fmt.Errorf("руководство по оценке недоступно, повтори позже")
	}
	info.GuideVersion, info.EstimationGuide = guide.Version, renderGuideMarkdown(guide.Version, guide.Guide)
	if arch := archContextFrom(consistencyInputFromResult(result)); !arch.empty() {
		info.Architecture = &arch
	}
	if summary != nil {
		info.AnalysisSummary = *summary
	}
	info.Constraints = wbsConstraints(ctx, m.Pool, projectID)
	info.MLDelivery = mlDeliveryNote(ctx, m.Pool, projectID)
	return nil, info, nil
}

type prdPageArg struct {
	JobID  string `json:"job_id"`
	Offset int    `json:"offset" jsonschema:"смещение в символах"`
}

type prdPage struct {
	Offset    int    `json:"offset"`
	Text      string `json:"text"`
	Total     int    `json:"total"`
	Truncated bool   `json:"truncated" jsonschema:"есть продолжение"`
}

func (m *ArcspaceMCP) getPRD(ctx context.Context, _ *mcp.CallToolRequest, in prdPageArg) (*mcp.CallToolResult, prdPage, error) {
	_, projectID, err := m.activeJob(ctx, in.JobID, jobs.JobWBSHermes, jobs.JobHermesCalibrate)
	if err != nil {
		return nil, prdPage{}, err
	}
	var prd string
	if err := m.Pool.QueryRow(ctx, `SELECT COALESCE(requirements, '') FROM saved_projects WHERE id=$1`, projectID).Scan(&prd); err != nil {
		return nil, prdPage{}, fmt.Errorf("проект не найден")
	}
	if in.Offset < 0 {
		in.Offset = 0
	}
	text, more := runePage(prd, in.Offset, prdPageChars)
	return nil, prdPage{Offset: in.Offset, Text: text, Total: utf8.RuneCountInString(prd), Truncated: more}, nil
}

// runePage — срез строки по символам (не байтам): кириллица не рвётся.
func runePage(s string, offset, size int) (string, bool) {
	r := []rune(s)
	if offset >= len(r) {
		return "", false
	}
	end := offset + size
	if end >= len(r) {
		return string(r[offset:]), false
	}
	return string(r[offset:end]), true
}

type normCategory struct {
	Category string `json:"category"`
	Count    int    `json:"count"`
}

type normCategories struct {
	Categories []normCategory `json:"categories"`
}

func (m *ArcspaceMCP) listNormCategories(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, normCategories, error) {
	counts := map[string]int{}
	for _, n := range m.norms(ctx) {
		counts[n.Category]++
	}
	out := normCategories{}
	for c, n := range counts {
		out.Categories = append(out.Categories, normCategory{Category: c, Count: n})
	}
	sort.Slice(out.Categories, func(i, j int) bool { return out.Categories[i].Category < out.Categories[j].Category })
	return nil, out, nil
}

type searchNormsArg struct {
	Query string `json:"query,omitempty" jsonschema:"слова задачи (что делается), например «REST API заявки» или «интеграция 1С справочники»"`
	// Queries — несколько поисков одним вызовом (экономит ходы агента, ADR-037).
	Queries  []string `json:"queries,omitempty" jsonschema:"несколько запросов сразу (до 20) — предпочтительно: один вызов вместо многих"`
	Category string   `json:"category,omitempty" jsonschema:"необязательно: категория из list_norm_categories"`
	Limit    int      `json:"limit,omitempty" jsonschema:"сколько вернуть на запрос (по умолчанию 8, максимум 30)"`
	Details  bool     `json:"details,omitempty" jsonschema:"true — добавить DoD и полные описания масштаба (длиннее; нужно редко)"`
}

type normInfo struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Category   string      `json:"category,omitempty"`
	BaseHours  float64     `json:"baseHours" jsonschema:"часы полной разработки при k=1"`
	AIHours    float64     `json:"aiHours" jsonschema:"часы AI-разработки при k=1"`
	Scale      string      `json:"scale,omitempty" jsonschema:"описание базового объёма"`
	Scales     []normScale `json:"scales,omitempty" jsonschema:"допустимые коэффициенты k; нет — любой от 0.25 до 4"`
	DoD        string      `json:"dod,omitempty"`
	MatchScore int         `json:"matchScore,omitempty"`
}

type normScale struct {
	K           float64 `json:"k"`
	Description string  `json:"description,omitempty"`
}

type normsFound struct {
	Norms []normInfo `json:"norms"`
	Total int        `json:"total" jsonschema:"всего нормативов в каталоге"`
	// Results — по запросу из queries.
	Results []normQueryResult `json:"results,omitempty"`
}

type normQueryResult struct {
	Query string     `json:"query"`
	Norms []normInfo `json:"norms"`
}

// compactNorm — без DoD и с короткими описаниями масштаба: результаты поиска
// остаются в контексте агента до конца задачи и оплачиваются на каждом ходе.
func compactNorm(n normInfo) normInfo {
	n.DoD = ""
	n.Scale = truncate(n.Scale, 160)
	scales := make([]normScale, len(n.Scales))
	for i, sc := range n.Scales {
		scales[i] = normScale{K: sc.K, Description: truncate(sc.Description, 80)}
	}
	n.Scales = scales
	return n
}

func toNormInfo(n db.NormTask) normInfo {
	info := normInfo{ID: n.ID, Title: n.Title, Category: n.Category, BaseHours: n.BaseHours,
		AIHours: roundHours(normAIHours(n.VibecodingHours, n.BaseHours)), Scale: n.ScaleDescription, DoD: truncate(n.DOD, 300)}
	for _, c := range n.ScalingCoefficients {
		info.Scales = append(info.Scales, normScale{K: c.Multiplier, Description: c.Description})
	}
	return info
}

func (m *ArcspaceMCP) searchNorms(ctx context.Context, _ *mcp.CallToolRequest, in searchNormsArg) (*mcp.CallToolResult, normsFound, error) {
	idx := m.norms(ctx)
	limit := in.Limit
	if limit <= 0 {
		limit = 8
	}
	if limit > 30 {
		limit = 30
	}
	search := func(q string) []normInfo {
		found := searchNormIndex(idx, q, in.Category, limit)
		if !in.Details {
			for i := range found {
				found[i] = compactNorm(found[i])
			}
		}
		return found
	}
	out := normsFound{Norms: []normInfo{}, Total: len(idx)}
	queries := capList(in.Queries, 20)
	if len(queries) == 0 || strings.TrimSpace(in.Query) != "" {
		out.Norms = search(in.Query)
	}
	for _, q := range queries {
		if q = strings.TrimSpace(q); q != "" {
			out.Results = append(out.Results, normQueryResult{Query: q, Norms: search(q)})
		}
	}
	return nil, out, nil
}

// searchNormIndex — простой поиск: совпадение основ слов запроса с названием
// (вес 2), категорией и описанием масштаба (вес 1); фильтр по категории.
func searchNormIndex(idx normIndex, query, category string, limit int) []normInfo {
	want := normStems(query)
	cat := lowerNoYo(category)
	found := []normInfo{}
	for _, n := range idx {
		if cat != "" && lowerNoYo(n.Category) != cat {
			continue
		}
		score := 0
		if len(want) > 0 {
			title := map[string]bool{}
			for _, s := range normStems(n.Title + " " + n.ID) {
				title[s] = true
			}
			extra := map[string]bool{}
			for _, s := range normStems(n.Category + " " + n.ScaleDescription) {
				extra[s] = true
			}
			for _, s := range want {
				if title[s] {
					score += 2
				} else if extra[s] {
					score++
				}
			}
			if score == 0 {
				continue
			}
		}
		info := toNormInfo(n)
		info.MatchScore = score
		found = append(found, info)
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].MatchScore != found[j].MatchScore {
			return found[i].MatchScore > found[j].MatchScore
		}
		return found[i].ID < found[j].ID
	})
	if len(found) > limit {
		found = found[:limit]
	}
	return found
}

var normStopWords = map[string]bool{"для": true, "или": true, "что": true, "как": true, "при": true, "без": true, "это": true, "the": true, "and": true, "for": true, "with": true}

// normStems — основы слов: нижний регистр, ё→е, первые 4 буквы (форма/формы,
// заявка/заявки дают одну основу; лишние совпадения отсекает ранжирование).
func normStems(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(lowerNoYo(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'а' && r <= 'я' || r >= '0' && r <= '9')
	}) {
		if utf8.RuneCountInString(w) < 2 || normStopWords[w] {
			continue
		}
		if r := []rune(w); len(r) > 4 {
			w = string(r[:4])
		}
		out = append(out, w)
	}
	return out
}

type calcNormArg struct {
	NormID string  `json:"norm_id,omitempty"`
	Scale  float64 `json:"scale,omitempty" jsonschema:"желаемый коэффициент масштаба (1 — базовый объём)"`
	// Items — часы для многих задач одним вызовом (ADR-037).
	Items []calcNormItem `json:"items,omitempty" jsonschema:"несколько расчётов сразу (до 100) — предпочтительно"`
}

type calcNormItem struct {
	NormID string  `json:"norm_id"`
	Scale  float64 `json:"scale"`
}

type calcNormResult struct {
	NormID        string    `json:"normId"`
	Title         string    `json:"title"`
	AppliedScale  float64   `json:"appliedScale" jsonschema:"коэффициент, который применит ArcSpace"`
	AllowedScales []float64 `json:"allowedScales,omitempty"`
	FullHours     float64   `json:"fullHours" jsonschema:"часы задачи полной разработки"`
	AIHours       float64   `json:"aiHours" jsonschema:"часы задачи AI-разработки"`
	Error         string    `json:"error,omitempty"`
}

// calcNormResponse — ответ calc_norm_hours: один расчёт или Items по items.
type calcNormResponse struct {
	calcNormResult
	Items []calcNormResult `json:"items,omitempty"`
}

func (m *ArcspaceMCP) calcNormHours(ctx context.Context, _ *mcp.CallToolRequest, in calcNormArg) (*mcp.CallToolResult, calcNormResponse, error) {
	idx := m.norms(ctx)
	if len(in.Items) > 0 {
		out := calcNormResponse{}
		for _, it := range capList(in.Items, 100) {
			r, err := calcNorm(idx, it.NormID, it.Scale)
			if err != nil {
				r = calcNormResult{NormID: it.NormID, Error: err.Error()}
			}
			out.Items = append(out.Items, r)
		}
		return nil, out, nil
	}
	res, err := calcNorm(idx, in.NormID, in.Scale)
	if err != nil {
		return nil, calcNormResponse{}, err
	}
	return nil, calcNormResponse{calcNormResult: res}, nil
}

// calcNorm — часы задачи по нормативу и коэффициенту (как при сдаче WBS).
func calcNorm(idx normIndex, normID string, scale float64) (calcNormResult, error) {
	n, ok := idx[strings.TrimSpace(normID)]
	if !ok {
		return calcNormResult{}, fmt.Errorf("норматив %q не найден — используй search_norms", normID)
	}
	k := snapNormScale(scale, n)
	res := calcNormResult{NormID: n.ID, Title: n.Title, AppliedScale: k,
		FullHours: roundHours(n.BaseHours * k), AIHours: roundHours(normAIHours(n.VibecodingHours, n.BaseHours) * k)}
	if len(n.ScalingCoefficients) > 0 {
		res.AllowedScales = append(res.AllowedScales, 1)
		for _, c := range n.ScalingCoefficients {
			res.AllowedScales = append(res.AllowedScales, c.Multiplier)
		}
		sort.Float64s(res.AllowedScales)
	}
	return res, nil
}

type progressArg struct {
	JobID   string `json:"job_id"`
	Message string `json:"message" jsonschema:"что сделано / что делается сейчас (коротко, по-русски)"`
}

type okResult struct {
	OK bool `json:"ok"`
}

func (m *ArcspaceMCP) reportProgress(ctx context.Context, _ *mcp.CallToolRequest, in progressArg) (*mcp.CallToolResult, okResult, error) {
	job, _, err := m.activeJob(ctx, in.JobID, jobs.JobWBSHermes, jobs.JobHermesCalibrate)
	if err != nil {
		return nil, okResult{}, err
	}
	msg := truncate(strings.TrimSpace(in.Message), 500)
	if msg == "" {
		return nil, okResult{}, fmt.Errorf("пустое сообщение")
	}
	if err := m.Jobs.Publish(ctx, job.ID, "progress", map[string]any{"message": msg, "source": "hermes"}); err != nil {
		return nil, okResult{}, fmt.Errorf("не удалось сохранить прогресс: %v", err)
	}
	return nil, okResult{OK: true}, nil
}

type submitArg struct {
	JobID        string        `json:"job_id"`
	GuideVersion int           `json:"guide_version,omitempty" jsonschema:"версия руководства по оценке из get_wbs_task"`
	WBS          WBSSubmission `json:"wbs,omitempty" jsonschema:"WBS целиком; в submit_wbs можно не передавать — тогда сдаётся последний черновик, принятый check_wbs"`
}

func (m *ArcspaceMCP) submitWBS(ctx context.Context, _ *mcp.CallToolRequest, in submitArg) (*mcp.CallToolResult, SubmissionSummary, error) {
	job, projectID, err := m.activeJob(ctx, in.JobID, jobs.JobWBSHermes)
	if err != nil {
		return nil, SubmissionSummary{}, err
	}
	if len(in.WBS.Phases) == 0 {
		draft, ok := m.drafts.Load(job.ID)
		if !ok {
			return nil, SubmissionSummary{}, fmt.Errorf("нет wbs: передай WBS целиком или сначала проверь её через check_wbs")
		}
		in.WBS = draft.(WBSSubmission)
	}
	idx := m.norms(ctx)
	if errs := validateSubmission(&in.WBS, idx); len(errs) > 0 {
		slog.Info("hermes submit_wbs rejected", "job", job.ID, "errors", len(errs))
		return nil, SubmissionSummary{}, fmt.Errorf("WBS не принята, исправь и сдай снова (%d):\n- %s", len(errs), strings.Join(errs, "\n- "))
	}
	wbs, summary := buildSubmissionWBS(&in.WBS, projectID, idx)
	rep, consErr := m.consistencyOf(ctx, projectID, wbs)
	model := hermesModel(ctx)
	if rt, _ := loadRuntime(ctx, m.Pool, job.Author); rt != nil {
		model = rt.Model
	}
	gen := WBSGeneration{Source: "hermes", JobID: job.ID, Model: model, SubmittedAt: time.Now().UTC(),
		Notes: truncate(strings.TrimSpace(in.WBS.Notes), 4000), Summary: summary, GuideVersion: in.GuideVersion}
	if consErr == nil {
		gen.Consistency = summarizeConsistency(rep)
	}
	if gen.GuideVersion <= 0 {
		if g, err := currentGuide(ctx, m.Pool); err == nil {
			gen.GuideVersion = g.Version
		}
	}
	if err := saveSubmittedWBS(ctx, m.Pool, projectID, wbs, gen); err != nil {
		slog.Error("hermes submit_wbs save", "job", job.ID, "error", err)
		return nil, SubmissionSummary{}, fmt.Errorf("не удалось сохранить WBS: %v", err)
	}
	if consErr == nil {
		if err := saveConsistencyReport(ctx, m.Pool, projectID, rep); err != nil {
			slog.Warn("hermes consistency history save", "job", job.ID, "error", err)
		}
		summary.Consistency = gen.Consistency
	}
	m.drafts.Delete(job.ID)
	slog.Info("hermes submit_wbs accepted", "job", job.ID, "project", projectID,
		"full_tasks", summary.FullTasks, "ai_tasks", summary.AITasks, "pending", summary.PendingTasks)
	if err := m.Jobs.Publish(ctx, job.ID, "progress", map[string]any{
		"message": fmt.Sprintf("WBS принята: %d историй, задач — полная %d (%.1f ч), AI %d (%.1f ч), без норматива %d",
			summary.Stories, summary.FullTasks, summary.FullHours, summary.AITasks, summary.AIHours, summary.PendingTasks),
		"source": "arcspace",
	}); err != nil {
		slog.Warn("hermes submit_wbs: publish progress", "job", job.ID, "error", err)
	}
	return nil, summary, nil
}

// consistencyOf — проверка консистентности проекта с этой WBS (без сохранения).
func (m *ArcspaceMCP) consistencyOf(ctx context.Context, projectID string, wbs WBSFlatPayload) (ConsistencyReport, error) {
	var result []byte
	var prd string
	if err := m.Pool.QueryRow(ctx, `SELECT COALESCE(result, '{}'::jsonb), COALESCE(requirements, '') FROM saved_projects WHERE id=$1`, projectID).Scan(&result, &prd); err != nil {
		return ConsistencyReport{}, err
	}
	in := consistencyWithWBS(result, wbs)
	in.PRD, in.Norms = prd, qualityNorms(ctx)
	return CheckConsistency(in), nil
}

type checkWBSResult struct {
	Accepted    bool                 `json:"accepted" jsonschema:"submit_wbs примет эту WBS"`
	Errors      []string             `json:"errors,omitempty" jsonschema:"ошибки приёмки — исправь до сдачи"`
	Score       int                  `json:"score,omitempty" jsonschema:"скор консистентности 0–100 (порог 85 без блокеров)"`
	Verdict     string               `json:"verdict,omitempty"`
	WBSFindings []ConsistencyFinding `json:"wbs_findings,omitempty" jsonschema:"замечания к WBS — исправь, где это улучшает оценку"`
	OtherCount  int                  `json:"other_findings,omitempty" jsonschema:"замечания к схемам и спеке — не зона WBS"`
}

func (m *ArcspaceMCP) checkWBS(ctx context.Context, _ *mcp.CallToolRequest, in submitArg) (*mcp.CallToolResult, checkWBSResult, error) {
	job, projectID, err := m.activeJob(ctx, in.JobID, jobs.JobWBSHermes)
	if err != nil {
		return nil, checkWBSResult{}, err
	}
	idx := m.norms(ctx)
	if errs := validateSubmission(&in.WBS, idx); len(errs) > 0 {
		return nil, checkWBSResult{Errors: errs}, nil
	}
	m.drafts.Store(job.ID, in.WBS)
	wbs, _ := buildSubmissionWBS(&in.WBS, projectID, idx)
	rep, err := m.consistencyOf(ctx, projectID, wbs)
	if err != nil {
		return nil, checkWBSResult{}, fmt.Errorf("проект не найден")
	}
	c := summarizeConsistency(rep)
	slog.Info("hermes check_wbs", "job", job.ID, "score", c.Score, "wbs_findings", len(c.WBSFindings))
	return nil, checkWBSResult{Accepted: true, Score: c.Score, Verdict: c.Verdict, WBSFindings: c.WBSFindings, OtherCount: c.OtherCount}, nil
}
