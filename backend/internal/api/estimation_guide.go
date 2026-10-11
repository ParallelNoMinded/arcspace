package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"arcspace/backend/internal/auth"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Руководство по оценке (ADR-032). Знания, которыми Hermes пользуется при
// генерации WBS (ориентиры экспертов и уроки калибровки), хранит ArcSpace, а не
// навык Hermes: каждая версия — полный набор правил, Hermes получает текущую
// через MCP (get_wbs_task). Калибровка не меняет руководство сама — Hermes сдаёт
// предложения (добавить / изменить / удалить правило), человек принимает или
// отклоняет их в разделе «Калибровка»; принятое предложение даёт новую версию,
// откат — тоже новая версия с правилами старой.

const (
	GuideSectionBenchmarks = "benchmarks"
	GuideSectionLessons    = "lessons"

	ProposalAdd    = "add"
	ProposalUpdate = "update"
	ProposalRemove = "remove"

	ProposalPending  = "pending"
	ProposalAccepted = "accepted"
	ProposalRejected = "rejected"

	maxGuideProposals = 20
	maxGuideRuleRunes = 1500
	// guideLockKey — advisory-блокировка записи версий руководства.
	guideLockKey = 32032
)

// GuideRule — правило руководства.
type GuideRule struct {
	ID            string `json:"id"`
	Section       string `json:"section"`
	Text          string `json:"text"`
	Confirmations int    `json:"confirmations" jsonschema:"на скольких проектах подтверждено"`
	Confidence    string `json:"confidence"`
}

// EstimationGuide — содержимое версии руководства.
type EstimationGuide struct {
	Rules  []GuideRule `json:"rules"`
	NextID int         `json:"nextId"`
}

// GuideVersion — версия руководства.
type GuideVersion struct {
	Version   int         `json:"version"`
	Rules     []GuideRule `json:"rules"`
	Author    string      `json:"author"`
	Comment   string      `json:"comment"`
	RunID     string      `json:"runId,omitempty"`
	CreatedAt time.Time   `json:"createdAt"`
	guide     EstimationGuide
}

// GuideProposalArg — предложение Hermes к руководству (MCP).
type GuideProposalArg struct {
	Action     string `json:"action" jsonschema:"add — новое правило, update — изменить правило rule_id (подтверждение на ещё одном проекте увеличивает счётчик), remove — удалить правило rule_id"`
	RuleID     string `json:"rule_id,omitempty" jsonschema:"id правила руководства для update/remove, например R3"`
	Section    string `json:"section,omitempty" jsonschema:"для add: benchmarks — ориентиры экспертов (числа, дробность, роли), lessons — уроки (правила декомпозиции и оценки)"`
	Text       string `json:"text,omitempty" jsonschema:"для add/update: полный новый текст правила — обобщённо, без названий клиента"`
	Evidence   string `json:"evidence" jsonschema:"на чём основано: какие расхождения и цифры этого прогона"`
	Confidence string `json:"confidence,omitempty" jsonschema:"high | medium | low"`
}

// CalibrationProposal — предложение калибровки и решение по нему.
type CalibrationProposal struct {
	ID             string     `json:"id"`
	RunID          string     `json:"runId"`
	Action         string     `json:"action"`
	RuleID         string     `json:"ruleId,omitempty"`
	Section        string     `json:"section"`
	Text           string     `json:"text"`
	Evidence       string     `json:"evidence"`
	Confidence     string     `json:"confidence"`
	BaseText       string     `json:"baseText,omitempty"`
	BaseVersion    int        `json:"baseVersion"`
	Status         string     `json:"status"`
	DecidedBy      string     `json:"decidedBy,omitempty"`
	DecidedAt      *time.Time `json:"decidedAt,omitempty"`
	DecisionNote   string     `json:"decisionNote,omitempty"`
	AppliedVersion int        `json:"appliedVersion,omitempty"`
	AppliedText    string     `json:"appliedText,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// seedGuide — версия 1: ориентиры первой сверки с «Долей» (раньше были в навыке).
func seedGuide() EstimationGuide {
	texts := []string{
		"Эксперты дробят мельче: типичная задача 1–4 ч, медиана 2 ч; задачи крупнее 8 ч — редкость.",
		"Около 2–3 задач полной разработки на историю.",
		"QA — отдельные задачи проверки в историях с логикой.",
		"ML Engineer — для задач, связанных с ИИ-функциями продукта (интенты, ответы, модели).",
		"DevOps — несколько задач на весь проект, а не в каждой истории.",
	}
	g := EstimationGuide{NextID: 1}
	for _, t := range texts {
		g.Rules = append(g.Rules, GuideRule{ID: g.newID(), Section: GuideSectionBenchmarks, Text: t, Confirmations: 1, Confidence: "low"})
	}
	return g
}

func (g *EstimationGuide) newID() string {
	if g.NextID < 1 {
		g.NextID = 1
	}
	id := "R" + strconv.Itoa(g.NextID)
	g.NextID++
	return id
}

func (g EstimationGuide) rule(id string) (int, *GuideRule) {
	for i := range g.Rules {
		if strings.EqualFold(g.Rules[i].ID, strings.TrimSpace(id)) {
			return i, &g.Rules[i]
		}
	}
	return -1, nil
}

func normConfidence(c string) string {
	switch c = strings.ToLower(strings.TrimSpace(c)); c {
	case "high", "medium", "low":
		return c
	}
	return "low"
}

func validSection(s string) bool { return s == GuideSectionBenchmarks || s == GuideSectionLessons }

// validateProposals — ошибки предложений Hermes относительно текущего руководства.
func validateProposals(g EstimationGuide, props []GuideProposalArg) []string {
	var errs []string
	if len(props) > maxGuideProposals {
		errs = append(errs, fmt.Sprintf("предложений %d — не больше %d, оставь самые важные", len(props), maxGuideProposals))
	}
	touched := map[string]bool{}
	for i, p := range props {
		at := fmt.Sprintf("proposals[%d]", i)
		text := strings.TrimSpace(p.Text)
		if strings.TrimSpace(p.Evidence) == "" {
			errs = append(errs, at+".evidence: нужно обоснование с цифрами прогона")
		}
		if len([]rune(text)) > maxGuideRuleRunes {
			errs = append(errs, fmt.Sprintf("%s.text: длиннее %d символов — сформулируй короче", at, maxGuideRuleRunes))
		}
		switch strings.TrimSpace(p.Action) {
		case ProposalAdd:
			if !validSection(strings.TrimSpace(p.Section)) {
				errs = append(errs, at+".section: benchmarks или lessons")
			}
			if text == "" {
				errs = append(errs, at+".text: пустой текст правила")
			}
		case ProposalUpdate, ProposalRemove:
			_, r := g.rule(p.RuleID)
			if r == nil {
				errs = append(errs, fmt.Sprintf("%s.rule_id: правила %q нет в текущем руководстве", at, p.RuleID))
				continue
			}
			if touched[r.ID] {
				errs = append(errs, fmt.Sprintf("%s.rule_id: правило %s уже затронуто другим предложением — объедини их", at, r.ID))
			}
			touched[r.ID] = true
			if p.Action == ProposalUpdate && text == "" {
				errs = append(errs, at+".text: для update нужен полный новый текст правила")
			}
		default:
			errs = append(errs, at+".action: add, update или remove")
		}
	}
	return errs
}

var errRuleGone = errors.New("правила уже нет в руководстве — его изменили или удалили после предложения")

// applyProposal — руководство после принятия предложения; text — итоговая
// формулировка (может быть исправлена человеком перед принятием).
func applyProposal(g EstimationGuide, p CalibrationProposal, text string) (EstimationGuide, error) {
	out := EstimationGuide{NextID: g.NextID, Rules: append([]GuideRule(nil), g.Rules...)}
	text = strings.TrimSpace(text)
	switch p.Action {
	case ProposalAdd:
		if text == "" {
			return g, fmt.Errorf("пустой текст правила")
		}
		section := p.Section
		if !validSection(section) {
			section = GuideSectionLessons
		}
		out.Rules = append(out.Rules, GuideRule{ID: out.newID(), Section: section, Text: text, Confirmations: 1, Confidence: normConfidence(p.Confidence)})
	case ProposalUpdate:
		i, r := out.rule(p.RuleID)
		if r == nil {
			return g, errRuleGone
		}
		if text == "" {
			return g, fmt.Errorf("пустой текст правила")
		}
		upd := *r
		upd.Text, upd.Confidence = text, normConfidence(p.Confidence)
		upd.Confirmations++
		out.Rules[i] = upd
	case ProposalRemove:
		i, r := out.rule(p.RuleID)
		if r == nil {
			return g, errRuleGone
		}
		out.Rules = append(out.Rules[:i:i], out.Rules[i+1:]...)
	default:
		return g, fmt.Errorf("неизвестное действие %q", p.Action)
	}
	return out, nil
}

func pluralProjects(n int) string {
	switch {
	case n%10 == 1 && n%100 != 11:
		return "проект"
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 10 || n%100 >= 20):
		return "проекта"
	}
	return "проектов"
}

// renderGuideMarkdown — руководство для Hermes.
func renderGuideMarkdown(version int, g EstimationGuide) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Руководство по оценке ArcSpace (версия %d)\n\n", version)
	b.WriteString("Правила утверждены людьми по итогам сверки с экспертными оценками «Доли». " +
		"При противоречии с общими правилами навыка следуй руководству. " +
		"Правила с низкой уверенностью — ориентир, а не жёсткое требование.\n")
	for _, sec := range []struct{ key, title string }{
		{GuideSectionBenchmarks, "Ориентиры экспертов"},
		{GuideSectionLessons, "Уроки"},
	} {
		fmt.Fprintf(&b, "\n## %s\n\n", sec.title)
		n := 0
		for _, r := range g.Rules {
			if r.Section != sec.key {
				continue
			}
			n++
			fmt.Fprintf(&b, "- [%s] %s _(подтверждено: %d %s; уверенность: %s)_\n", r.ID, r.Text, r.Confirmations, pluralProjects(r.Confirmations), r.Confidence)
		}
		if n == 0 {
			b.WriteString("_(пока нет)_\n")
		}
	}
	return b.String()
}

// ─── Хранение ────────────────────────────────────────────────────────────────

func scanGuideVersion(row pgx.Row) (*GuideVersion, error) {
	var v GuideVersion
	var raw []byte
	if err := row.Scan(&v.Version, &raw, &v.Author, &v.Comment, &v.RunID, &v.CreatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &v.guide); err != nil {
		return nil, err
	}
	v.Rules = v.guide.Rules
	if v.Rules == nil {
		v.Rules = []GuideRule{}
	}
	return &v, nil
}

const guideVersionCols = `version, guide, author, comment, run_id, created_at`

// currentGuide — последняя версия руководства; пустую таблицу засевает версией 1.
func currentGuide(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}) (*GuideVersion, error) {
	v, err := scanGuideVersion(q.QueryRow(ctx, `SELECT `+guideVersionCols+` FROM estimation_guide_versions ORDER BY version DESC LIMIT 1`))
	if !errors.Is(err, pgx.ErrNoRows) {
		return v, err
	}
	seed, _ := json.Marshal(seedGuide())
	return scanGuideVersion(q.QueryRow(ctx,
		`INSERT INTO estimation_guide_versions (version, guide, author, comment) VALUES (1, $1, 'system', $2)
		 ON CONFLICT (version) DO UPDATE SET version = estimation_guide_versions.version
		 RETURNING `+guideVersionCols,
		string(seed), "Начальная версия: ориентиры первой сверки с «Долей»"))
}

func guideVersion(ctx context.Context, pool *pgxpool.Pool, version int) (*GuideVersion, error) {
	return scanGuideVersion(pool.QueryRow(ctx, `SELECT `+guideVersionCols+` FROM estimation_guide_versions WHERE version=$1`, version))
}

// withGuideLock — транзакция с эксклюзивной записью версий руководства.
func withGuideLock(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx, cur *GuideVersion) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, guideLockKey); err != nil {
		return err
	}
	cur, err := currentGuide(ctx, tx)
	if err != nil {
		return err
	}
	if err := fn(tx, cur); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func insertGuideVersion(ctx context.Context, tx pgx.Tx, prev int, g EstimationGuide, author, comment, runID string) (*GuideVersion, error) {
	raw, _ := json.Marshal(g)
	return scanGuideVersion(tx.QueryRow(ctx,
		`INSERT INTO estimation_guide_versions (version, guide, author, comment, run_id) VALUES ($1, $2, $3, $4, $5)
		 RETURNING `+guideVersionCols,
		prev+1, string(raw), author, truncate(comment, 500), runID))
}

const proposalCols = `id, run_id, action, rule_id, section, text, evidence, confidence, base_text, base_version,
	status, decided_by, decided_at, decision_note, applied_version, applied_text, created_at`

func scanProposal(row pgx.Row) (*CalibrationProposal, error) {
	var p CalibrationProposal
	err := row.Scan(&p.ID, &p.RunID, &p.Action, &p.RuleID, &p.Section, &p.Text, &p.Evidence, &p.Confidence, &p.BaseText, &p.BaseVersion,
		&p.Status, &p.DecidedBy, &p.DecidedAt, &p.DecisionNote, &p.AppliedVersion, &p.AppliedText, &p.CreatedAt)
	return &p, err
}

func runProposals(ctx context.Context, pool *pgxpool.Pool, runID string) ([]CalibrationProposal, error) {
	rows, err := pool.Query(ctx, `SELECT `+proposalCols+` FROM calibration_proposals WHERE run_id=$1 ORDER BY seq, created_at`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CalibrationProposal{}
	for rows.Next() {
		p, err := scanProposal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// replaceRunProposals — новые предложения прогона вместо нерешённых прошлых
// (повторный анализ); принятые и отклонённые остаются в истории.
func replaceRunProposals(ctx context.Context, tx pgx.Tx, runID string, g *GuideVersion, props []GuideProposalArg) error {
	if _, err := tx.Exec(ctx, `DELETE FROM calibration_proposals WHERE run_id=$1 AND status=$2`, runID, ProposalPending); err != nil {
		return err
	}
	for i, p := range props {
		action := strings.TrimSpace(p.Action)
		section := strings.TrimSpace(p.Section)
		var base string
		ruleID := ""
		if action != ProposalAdd {
			_, r := g.guide.rule(p.RuleID)
			base, section, ruleID = r.Text, r.Section, r.ID
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO calibration_proposals (run_id, seq, action, rule_id, section, text, evidence, confidence, base_text, base_version)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			runID, i, action, ruleID, section, strings.TrimSpace(p.Text), truncate(strings.TrimSpace(p.Evidence), 4000),
			normConfidence(p.Confidence), base, g.Version); err != nil {
			return err
		}
	}
	return nil
}

// ─── HTTP ────────────────────────────────────────────────────────────────────

// EstimationGuideHandler — /api/estimation-guide[/versions/{n}|/rollback].
type EstimationGuideHandler struct {
	Pool *pgxpool.Pool
}

type guideVersionInfo struct {
	Version   int       `json:"version"`
	Author    string    `json:"author"`
	Comment   string    `json:"comment"`
	RunID     string    `json:"runId,omitempty"`
	RuleCount int       `json:"ruleCount"`
	CreatedAt time.Time `json:"createdAt"`
}

func (h *EstimationGuideHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/estimation-guide"), "/")
	parts := strings.Split(path, "/")
	switch {
	case path == "" && r.Method == http.MethodGet:
		h.get(w, r)
	case len(parts) == 2 && parts[0] == "versions" && r.Method == http.MethodGet:
		n, err := strconv.Atoi(parts[1])
		if err != nil {
			JSONError(w, "bad version", http.StatusBadRequest)
			return
		}
		v, err := guideVersion(r.Context(), h.Pool, n)
		if err != nil {
			JSONError(w, "version not found", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, v)
	case path == "rollback" && r.Method == http.MethodPost:
		h.rollback(w, r)
	default:
		JSONError(w, "not found", http.StatusNotFound)
	}
}

func (h *EstimationGuideHandler) get(w http.ResponseWriter, r *http.Request) {
	cur, err := currentGuide(r.Context(), h.Pool)
	if err != nil {
		slog.Error("estimation guide", "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	rows, err := h.Pool.Query(r.Context(),
		`SELECT version, author, comment, run_id, jsonb_array_length(COALESCE(guide->'rules', '[]'::jsonb)), created_at
		 FROM estimation_guide_versions ORDER BY version DESC LIMIT 200`)
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	versions := []guideVersionInfo{}
	for rows.Next() {
		var v guideVersionInfo
		if rows.Scan(&v.Version, &v.Author, &v.Comment, &v.RunID, &v.RuleCount, &v.CreatedAt) == nil {
			versions = append(versions, v)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"current": cur, "versions": versions})
}

func (h *EstimationGuideHandler) rollback(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version int `json:"version"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil || body.Version < 1 {
		JSONError(w, "version required", http.StatusBadRequest)
		return
	}
	target, err := guideVersion(r.Context(), h.Pool, body.Version)
	if err != nil {
		JSONError(w, "version not found", http.StatusNotFound)
		return
	}
	var out *GuideVersion
	err = withGuideLock(r.Context(), h.Pool, func(tx pgx.Tx, cur *GuideVersion) error {
		if cur.Version == target.Version {
			return errSameVersion
		}
		g := target.guide
		// Новые правила после отката не должны получить id удалённых.
		if cur.guide.NextID > g.NextID {
			g.NextID = cur.guide.NextID
		}
		out, err = insertGuideVersion(r.Context(), tx, cur.Version, g, auth.ContextEmail(r.Context()),
			fmt.Sprintf("Откат к версии %d", target.Version), "")
		return err
	})
	if errors.Is(err, errSameVersion) {
		JSONError(w, "это и есть текущая версия", http.StatusConflict)
		return
	}
	if err != nil {
		slog.Error("estimation guide rollback", "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

var errSameVersion = errors.New("same version")

// decideProposal — POST /api/calibration/proposals/{id}/accept|reject.
func (h *CalibrationHandler) decideProposal(w http.ResponseWriter, r *http.Request, id, decision string) {
	var body struct {
		Text string `json:"text"` // accept: исправленная формулировка (пусто — как предложено)
		Note string `json:"note"` // reject: причина
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&body); err != nil {
			JSONError(w, "bad json", http.StatusBadRequest)
			return
		}
	}
	ctx := r.Context()
	who := auth.ContextEmail(ctx)
	var guide *GuideVersion
	var conflict string
	err := withGuideLock(ctx, h.Pool, func(tx pgx.Tx, cur *GuideVersion) error {
		p, err := scanProposal(tx.QueryRow(ctx, `SELECT `+proposalCols+` FROM calibration_proposals WHERE id=$1 FOR UPDATE`, id))
		if err != nil {
			return err
		}
		if p.Status != ProposalPending {
			conflict = "по предложению уже принято решение"
			return errSameVersion
		}
		if decision == "reject" {
			_, err = tx.Exec(ctx,
				`UPDATE calibration_proposals SET status=$1, decided_by=$2, decided_at=NOW(), decision_note=$3 WHERE id=$4`,
				ProposalRejected, who, truncate(strings.TrimSpace(body.Note), 1000), id)
			guide = cur
			return err
		}
		text := strings.TrimSpace(body.Text)
		if text == "" {
			text = p.Text
		}
		if len([]rune(text)) > maxGuideRuleRunes {
			conflict = fmt.Sprintf("текст правила длиннее %d символов", maxGuideRuleRunes)
			return errSameVersion
		}
		next, err := applyProposal(cur.guide, *p, text)
		if err != nil {
			conflict = err.Error()
			return errSameVersion
		}
		guide, err = insertGuideVersion(ctx, tx, cur.Version, next, who, proposalComment(*p, cur.guide, text), p.RunID)
		if err != nil {
			return err
		}
		applied := ""
		if p.Action != ProposalRemove {
			applied = text
		}
		_, err = tx.Exec(ctx,
			`UPDATE calibration_proposals SET status=$1, decided_by=$2, decided_at=NOW(), applied_version=$3, applied_text=$4 WHERE id=$5`,
			ProposalAccepted, who, guide.Version, applied, id)
		return err
	})
	switch {
	case conflict != "":
		JSONError(w, conflict, http.StatusConflict)
		return
	case errors.Is(err, pgx.ErrNoRows):
		JSONError(w, "proposal not found", http.StatusNotFound)
		return
	case err != nil:
		slog.Error("calibration proposal decide", "proposal", id, "error", err)
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	p, err := scanProposal(h.Pool.QueryRow(ctx, `SELECT `+proposalCols+` FROM calibration_proposals WHERE id=$1`, id))
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"proposal": p, "guide": guide})
}

func proposalComment(p CalibrationProposal, g EstimationGuide, text string) string {
	switch p.Action {
	case ProposalAdd:
		return "Добавлено правило: " + truncate(text, 200)
	case ProposalUpdate:
		return "Изменено правило " + p.RuleID + ": " + truncate(text, 200)
	default:
		_, r := g.rule(p.RuleID)
		if r != nil {
			return "Удалено правило " + p.RuleID + ": " + truncate(r.Text, 200)
		}
		return "Удалено правило " + p.RuleID
	}
}
