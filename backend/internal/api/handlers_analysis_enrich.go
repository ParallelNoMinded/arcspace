package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"arcspace/backend/internal/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

// techTagRe matches technology tags in PlantUML C4 code:
//   - /' technology: "TAG" '/  (PlantUML comment)
//   - [Container: Technology], [Component: Technology] (C4 markdown in label)
var techTagRe = regexp.MustCompile(`(?:technology:\s*["']([A-Za-z0-9_-]+)["']|\[(?:Container|Component):\s*([A-Za-z0-9_/-]+)\s*\])`)

// normCommentRe matches existing normative comments to avoid double-annotation.
var normCommentRe = regexp.MustCompile(`# norm: \S+`)

const enrichQuery = `
	SELECT nt.id, nt.title, c.name AS category,
	       dl.name AS difficulty_level,
	       COALESCE(
	           (SELECT array_agg(ddi.description ORDER BY ddi.item_number)
	            FROM task_dod_items ddi WHERE ddi.task_id = nt.id),
	           '{}'::text[]
	       ) AS dod_items,
	       COALESCE(
	           (SELECT array_agg(dri.description ORDER BY dri.item_number)
	            FROM task_dor_items dri WHERE dri.task_id = nt.id),
	           '{}'::text[]
	       ) AS dor_items,
	       nt.base_hours,
	       nt.base_hours * 0.125 AS vibecoding_hours,
	       COALESCE(nt.dor, '') AS dor,
	       COALESCE(nt.dod, '') AS dod,
	       COALESCE(nt.risks_blockers, '') AS risks_blockers,
	       COALESCE(nt.scale_description, '') AS scale_description,
	       COALESCE(nt.support_hours_monthly, 0) AS support_hours_monthly,
	       COALESCE(nt.sheet_name, '') AS sheet_name,
	       COALESCE(
	           (SELECT json_agg(json_build_object(
	               'multiplier', sc.multiplier,
	               'description', sc.description,
	               'sortOrder', sc.sort_order
	           ) ORDER BY sc.sort_order)
	            FROM task_scaling_coefficients sc WHERE sc.task_id = nt.id),
	           '[]'::json
	       ) AS scaling_coefficients
	FROM normative_tasks nt
	JOIN categories c ON c.id = nt.category_id
	JOIN difficulty_levels dl ON dl.id = nt.difficulty_level_id
	WHERE nt.id = ANY($1)
`

func enrichWithMatchedTasks(ctx context.Context, pool *pgxpool.Pool, analysis *AnalysisResponse) {
	if analysis.PumlCode == "" {
		return
	}

	matches := techTagRe.FindAllStringSubmatch(analysis.PumlCode, -1)
	if len(matches) == 0 {
		return
	}

	seen := make(map[string]bool)
	var techIDs []string
	for _, m := range matches {
		// Match is either in group 1 (technology: "X") or group 2 ([Container: X])
		id := m[1]
		if id == "" {
			id = m[2]
		}
		if id == "" || id == "RISK" || seen[id] {
			continue
		}
		seen[id] = true
		techIDs = append(techIDs, id)
	}

	if len(techIDs) == 0 {
		return
	}

	rows, err := pool.Query(ctx, enrichQuery, techIDs)
	if err != nil {
		slog.Warn("enrich query error", "error", err)
		return
	}
	defer rows.Close()

	foundIDs := make(map[string]bool)
	for rows.Next() {
		var t db.NormTask
		var scalingCoeffsJSON []byte
		if err := rows.Scan(
			&t.ID, &t.Title, &t.Category, &t.DifficultyLevel,
			&t.DODItems, &t.DORItems,
			&t.BaseHours, &t.VibecodingHours,
			&t.DOR, &t.DOD,
			&t.RisksBlockers, &t.ScaleDescription,
			&t.SupportHoursMonthly, &t.SheetName,
			&scalingCoeffsJSON,
		); err != nil {
			slog.Warn("enrich scan error", "error", err)
			continue
		}
		if len(scalingCoeffsJSON) > 0 {
			if err := json.Unmarshal(scalingCoeffsJSON, &t.ScalingCoefficients); err != nil {
				slog.Warn("failed to unmarshal scaling coefficients", "error", err)
			}
		}
		analysis.MatchedTasks = append(analysis.MatchedTasks, t)
		foundIDs[t.ID] = true
	}

	// Unmatched → unrecognized tech + risks
	for _, id := range techIDs {
		if !foundIDs[id] {
			analysis.UnrecognizedTech = append(analysis.UnrecognizedTech, id)
			analysis.Risks = append(analysis.Risks, RiskItem{
				ID:          fmt.Sprintf("RISK-NORM-%s", id),
				Title:       id,
				Description: fmt.Sprintf("Компонент %s не найден в каталоге нормативов — оценка трудозатрат невозможна, компонент ни разу не реализован в этом стеке.", id),
				Source:      "обогащение нормативов",
				Status:      "pending",
			})
		}
	}
}

// injectNormativeAnnotations appends PlantUML C4 comments with normative metadata
// next to matched technology tags in the diagram code.
func injectNormativeAnnotations(pumlCode string, matchedTasks []db.NormTask) string {
	if pumlCode == "" || len(matchedTasks) == 0 {
		return pumlCode
	}

	annotations := make(map[string]string)
	for _, t := range matchedTasks {
		hours := int(t.BaseHours)
		dodCount := len(t.DODItems)
		annotations[t.ID] = fmt.Sprintf(" /' norm: %s (%dh, %d DOD) '/", t.ID, hours, dodCount)
	}

	lines := strings.Split(pumlCode, "\n")
	for i, line := range lines {
		for id, anno := range annotations {
			if strings.Contains(line, fmt.Sprintf(`technology: "%s"`, id)) {
				lines[i] = line + " " + anno
				delete(annotations, id)
				break
			}
		}
	}

	return strings.Join(lines, "\n")
}
