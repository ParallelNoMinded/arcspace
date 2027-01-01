package api

// Контекст проекта для документов ML Delivery: схемы на вход генерации, источники для сверки
// и решения паспорта, закрывающие вопросы TBD.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"arcspace/backend/internal/mldelivery"
	"arcspace/backend/internal/passport"

	"github.com/jackc/pgx/v5/pgxpool"
)

const maxSchemeRunes = 5000 // на одну схему

// mlSchemes — построенные схемы проекта одним текстом; пусто, если схем нет.
func mlSchemes(resultJSON []byte) string {
	in := consistencyInputFromResult(resultJSON)
	// Старые проекты хранят единственную схему в pumlCode.
	var legacy struct {
		PumlCode string `json:"pumlCode"`
	}
	// осознанно игнорируем: битый JSON — пустое значение, дальше работает фолбэк.
	_ = json.Unmarshal(resultJSON, &legacy)
	if in.Diagrams["c1"] == "" && in.Diagrams["c2"] == "" {
		in.Diagrams["c4"] = legacy.PumlCode
	}
	var b strings.Builder
	add := func(title, text string) {
		if text = strings.TrimSpace(text); text == "" {
			return
		}
		if r := []rune(text); len(r) > maxSchemeRunes {
			text = string(r[:maxSchemeRunes]) + "\n[… схема обрезана …]"
		}
		b.WriteString("### " + title + "\n" + text + "\n")
	}
	for _, d := range [][2]string{{"c4", "Схема C4"}, {"c1", "C1 — контекст"}, {"c2", "C2 — контейнеры"}, {"c3", "C3 — компоненты"},
		{"deploy", "Развёртывание"}, {"sequence", "Последовательности"}, {"er", "Модель данных"}} {
		add(d[1], in.Diagrams[d[0]])
	}
	add("OpenAPI", in.Spec)
	return b.String()
}

func loadProjectInputs(ctx context.Context, pool *pgxpool.Pool, projectID string) (prd string, resultJSON []byte, err error) {
	err = pool.QueryRow(ctx, `SELECT COALESCE(requirements, ''), COALESCE(result, '{}'::jsonb) FROM saved_projects WHERE id=$1`, projectID).
		Scan(&prd, &resultJSON)
	return prd, resultJSON, err
}

// mlAuditRefs — с чем сверять документы помимо них самих. WBS подключается только по запросу:
// сразу после генерации документов DS-задач по ним ещё нет.
func mlAuditRefs(ctx context.Context, pool *pgxpool.Pool, projectID string, withWBS bool) ([]mldelivery.Reference, error) {
	prd, resultJSON, err := loadProjectInputs(ctx, pool, projectID)
	if err != nil {
		return nil, err
	}
	source := ""
	if p := strings.TrimSpace(withoutFeedback(prd)); p != "" {
		source = "PRD:\n" + p
	}
	if c := projectConstraints(ctx, pool, projectID); c != "" {
		source = c + "\n" + source // паспорт первым: при обрезке теряется конец PRD
	}
	refs := []mldelivery.Reference{
		{Check: "prd-passport", Title: "PRD и паспорт", Text: source, Docs: []string{"01", "02", "04", "05", "07"}},
		{Check: "schemes", Title: "схемы проекта", Text: mlSchemes(resultJSON), Docs: []string{"02", "03", "04", "07"}},
	}
	if withWBS {
		var resp AnalysisResponse
		if err := json.Unmarshal(resultJSON, &resp); err != nil {
			return nil, fmt.Errorf("wbs: %w", err)
		}
		refs = append(refs, mldelivery.Reference{Check: "wbs", Title: "задачи WBS", Text: mlWBSText(resp), Docs: []string{"02", "04", "05", "06"}})
	}
	return refs, nil
}

// mlWBSText — задачи полной разработки: DS-задачи первыми, чтобы обрезка их не задела.
func mlWBSText(resp AnalysisResponse) string {
	var ds, rest strings.Builder
	for _, t := range resp.WBSTasks {
		if taskTrack(t) == TrackAI {
			continue
		}
		if t.MLRef != "" {
			fmt.Fprintf(&ds, "- %s | %.1f ч | DS, раздел %s\n", t.Name, t.EstimatedHours, t.MLRef)
		} else {
			fmt.Fprintf(&rest, "- %s | %.1f ч\n", t.Name, t.EstimatedHours)
		}
	}
	return ds.String() + rest.String()
}

// mlDecisions — действующие решения по вопросам ML Delivery: ключ пробела → строка вместо TBD.
func mlDecisions(p *passport.Passport) map[string]string {
	out := map[string]string{}
	if p == nil {
		return out
	}
	for _, d := range p.ActiveDecisions() {
		if strings.HasPrefix(d.GapID, "MLG-") {
			out[d.GapID] = fmt.Sprintf("Решение: %s (%s)", d.Choice, d.ID)
		}
	}
	return out
}

// applyMLDecisions подставляет решения паспорта вместо TBD в выбранные документы без вызова модели.
// Возвращает номера документов без решённых вопросов (их пересоздаёт модель) и число замен.
func applyMLDecisions(ctx context.Context, pool *pgxpool.Pool, projectID, user string, selected []string) ([]string, int, error) {
	p, _, err := loadPassport(ctx, pool, projectID)
	if err != nil {
		return nil, 0, err
	}
	docs, err := loadMLDocs(ctx, pool, projectID)
	if err != nil {
		return nil, 0, err
	}
	byNum := map[string]mldelivery.Doc{}
	for _, d := range docs {
		byNum[d.Num] = d
	}
	decisions := mlDecisions(p)
	var rest []string
	total := 0
	for _, num := range selected {
		text, n := mldelivery.ResolveTBD(byNum[num].Markdown, decisions)
		if n == 0 {
			rest = append(rest, num)
			continue
		}
		if _, err := editMLDoc(ctx, pool, projectID, num, text, user); err != nil {
			return nil, total, err
		}
		total += n
	}
	return rest, total, nil
}
