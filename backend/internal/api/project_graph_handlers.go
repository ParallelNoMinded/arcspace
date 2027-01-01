package api

// HTTP API графа проекта:
//   GET  /api/projects/{id}/graph            — граф по текущим артефактам, находки, дрейф к базе
//   GET  /api/projects/{id}/graph/revisions  — ревизии (без графов)
//   POST /api/projects/{id}/graph/revisions  — зафиксировать ревизию {reason}
//   POST /api/projects/{id}/graph/baseline   — сделать ревизию базой {rev}; rev 0 — последняя
//   GET  /api/projects/{id}/graph/diff?from=&to= — изменения между ревизиями (to=0 — текущий граф)

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"arcspace/backend/internal/archgraph"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/views"

	"github.com/jackc/pgx/v5/pgxpool"
)

// projectFindings — все находки проекта: граф, консистентность артефактов,
// пробелы обязательных мер, нестабильные элементы.
func projectFindings(ctx context.Context, pool *pgxpool.Pool, projectID string, g archgraph.Graph) []archgraph.Finding {
	findings := append(archgraph.Validate(g), consistencyGraphFindings(ctx, pool, projectID)...)
	findings = append(findings, controlGapFindings(g)...)
	findings = append(findings, codeDriftFindings(ctx, pool, projectID, g)...)
	findings = append(findings, mlDeliveryFindings(ctx, pool, projectID)...)
	return append(findings, instabilityFindings(g)...)
}

const maxGraphChanges = 300

type graphResponse struct {
	Graph       archgraph.Graph     `json:"graph"`
	Findings    []archgraph.Finding `json:"findings"`
	LatestRev   int                 `json:"latestRev"`
	BaselineRev int                 `json:"baselineRev"`
	Drift       *graphDrift         `json:"drift,omitempty"`
}

type graphDrift struct {
	FromRev int                 `json:"fromRev"`
	Summary []archgraph.Summary `json:"summary"`
	Changes []archgraph.Change  `json:"changes"`
	Total   int                 `json:"total"`
}

func newGraphDrift(fromRev int, base, next archgraph.Graph) *graphDrift {
	cs := archgraph.Diff(base, next)
	d := &graphDrift{FromRev: fromRev, Summary: archgraph.Summarize(cs), Total: len(cs)}
	if len(cs) > maxGraphChanges {
		cs = cs[:maxGraphChanges]
	}
	d.Changes = cs
	return d
}

func (h *ProjectHandler) handleGraph(w http.ResponseWriter, r *http.Request, projectID string, parts []string) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	action := ""
	if len(parts) >= 3 {
		action = parts[2]
	}
	store := newGraphStore(h.Pool)
	switch {
	case action == "" && r.Method == http.MethodGet:
		g, err := loadProjectGraph(ctx, h.Pool, projectID)
		if err != nil {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		resp := graphResponse{Graph: g, Findings: projectFindings(ctx, h.Pool, projectID, g)}
		if latest, err := store.Get(ctx, projectID, 0); err == nil {
			resp.LatestRev = latest.Rev
		}
		if base, err := store.Baseline(ctx, projectID); err == nil {
			resp.BaselineRev = base.Rev
			resp.Drift = newGraphDrift(base.Rev, base.Graph, g)
		}
		writeJSON(w, http.StatusOK, resp)
	case action == "revisions" && r.Method == http.MethodGet:
		list, err := store.List(ctx, projectID, 50)
		if err != nil {
			slog.Error("graph revisions", "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, list)
	case action == "revisions" && r.Method == http.MethodPost:
		var body struct {
			Reason string `json:"reason"`
		}
		// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
		_ = json.NewDecoder(r.Body).Decode(&body)
		g, err := loadProjectGraph(ctx, h.Pool, projectID)
		if err != nil {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		rev, err := store.Save(ctx, projectID, g, auth.ContextEmail(r.Context()), firstNonEmpty(body.Reason, "manual"))
		if err != nil {
			slog.Error("graph save", "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"rev": rev})
	case action == "baseline" && r.Method == http.MethodPost:
		var body struct {
			Rev int `json:"rev"`
		}
		// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Rev == 0 {
			latest, err := store.Get(ctx, projectID, 0)
			if err != nil {
				JSONError(w, "нет сохранённых ревизий графа", http.StatusNotFound)
				return
			}
			body.Rev = latest.Rev
		}
		if err := store.SetBaseline(ctx, projectID, body.Rev); err != nil {
			if errors.Is(err, archgraph.ErrNotFound) {
				JSONError(w, "ревизия не найдена", http.StatusNotFound)
				return
			}
			slog.Error("graph baseline", "error", err)
			JSONError(w, "database error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]int{"baselineRev": body.Rev})
	case action == "diff" && r.Method == http.MethodGet:
		from, _ := strconv.Atoi(r.URL.Query().Get("from"))
		to, _ := strconv.Atoi(r.URL.Query().Get("to"))
		base, err := store.Get(ctx, projectID, from)
		if err != nil || from == 0 {
			JSONError(w, "ревизия from не найдена", http.StatusNotFound)
			return
		}
		var next archgraph.Graph
		if to == 0 {
			if next, err = loadProjectGraph(ctx, h.Pool, projectID); err != nil {
				JSONError(w, "project not found", http.StatusNotFound)
				return
			}
		} else {
			rv, err := store.Get(ctx, projectID, to)
			if err != nil {
				JSONError(w, "ревизия to не найдена", http.StatusNotFound)
				return
			}
			next = rv.Graph
		}
		writeJSON(w, http.StatusOK, newGraphDrift(base.Rev, base.Graph, next))
	default:
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// consistencyGraphFindings — находки проверки консистентности (схемы против
// PRD и друг друга) в классах матрицы дрейфа.
func consistencyGraphFindings(ctx context.Context, pool *pgxpool.Pool, projectID string) []archgraph.Finding {
	var prd string
	var resultJSON []byte
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE(requirements, ''), COALESCE(result, '{}'::jsonb) FROM saved_projects WHERE id=$1`, projectID).
		Scan(&prd, &resultJSON); err != nil {
		return nil
	}
	in := consistencyInputFromResult(resultJSON)
	in.PRD = withoutFeedback(prd)
	var out []archgraph.Finding
	for _, f := range CheckConsistency(in).Findings {
		out = append(out, consistencyAsGraphFinding(f))
	}
	return out
}

var consistencySeverity = map[string]string{string(SevBlocker): "critical", string(SevMajor): "high", string(SevMinor): "medium"}

func consistencyAsGraphFinding(f ConsistencyFinding) archgraph.Finding {
	class := archgraph.ClassCrossView
	if strings.Contains(f.Message, "PRD") {
		class = archgraph.ClassPRD
	}
	tab := findingTab(f.Location)
	low := strings.ToLower(f.Message + " " + f.Location)
	dim := "Контейнеры"
	switch {
	case f.Category == "estimate":
		class, dim = archgraph.ClassWBSGap, "WBS"
	case strings.Contains(low, "облак") || strings.Contains(low, "регион"):
		dim = "Платформа"
	case strings.Contains(low, "сред"):
		dim = "Среды"
	case strings.Contains(low, "изолирован") || strings.Contains(low, "песочниц"):
		dim = "Контуры"
	case f.Category == "security":
		dim = "Безопасность"
	case f.Category == "stack":
		dim = "Стек"
	case strings.Contains(low, "истори"):
		class, dim = archgraph.ClassBusinessGap, "Операции API"
	case tab == "api" || f.Category == "api":
		dim = "Операции API"
	case tab == "er" || f.Category == "data":
		dim = "Сущности"
	case tab == "sequence":
		dim = "Сценарии"
	}
	msg := f.Message
	if f.Location != "" {
		msg += " — " + f.Location
	}
	return archgraph.Finding{Class: class, Severity: consistencySeverity[f.Severity], Dim: dim, Message: msg, Tab: tab}
}

// controlGapFindings — пробелы обязательных мер из схем контроля (views).
func controlGapFindings(g archgraph.Graph) []archgraph.Finding {
	dims := map[string]string{"security": "Безопасность", "observability": "Наблюдаемость", "pipelines": "Пайплайны"}
	var out []archgraph.Finding
	for _, k := range views.Kinds {
		v, err := views.Render(k, g)
		if err != nil {
			continue
		}
		sev := "medium"
		if k == "security" {
			sev = "high"
		}
		for _, c := range v.Gaps() {
			out = append(out, archgraph.Finding{Class: archgraph.ClassControlGap, Severity: sev, Dim: dims[k],
				Message: c.Name + ": не задано ни в PRD, ни решением"})
		}
	}
	return out
}

// instabilityFindings — элементы, которые построило меньшинство прогонов.
func instabilityFindings(g archgraph.Graph) []archgraph.Finding {
	var out []archgraph.Finding
	for _, n := range g.OfKind(archgraph.KindRisk) {
		if n.Props["kind"] != "unstable" {
			continue
		}
		dim := "Контейнеры"
		if strings.Contains(n.Label, "таблица") {
			dim = "Сущности"
		}
		out = append(out, archgraph.Finding{Class: archgraph.ClassInstability, Severity: "medium", Dim: dim,
			Message: n.Label + " — построено меньшинством прогонов, в схемы не включено; решите, нужен ли элемент", Nodes: []string{n.ID}})
	}
	return out
}

// handleViews — GET /api/projects/{id}/views/{security|observability|pipelines}.
func (h *ProjectHandler) handleViews(w http.ResponseWriter, r *http.Request, projectID string, parts []string) {
	if r.Method != http.MethodGet || len(parts) < 3 {
		JSONError(w, "not found", http.StatusNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	g, err := loadProjectGraph(ctx, h.Pool, projectID)
	if err != nil {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	v, err := views.Render(strings.Trim(parts[2], "/"), g)
	if err != nil {
		JSONError(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, v)
}
