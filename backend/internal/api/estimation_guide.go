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

// ─── Хранение ────────────────────────────────────────────────────────────────

func scanGuideVersion(row pgx.Row) (*GuideVersion, error) {
	var v GuideVersion
	var raw []byte
	if err := row.Scan(&v.Version, &raw, &v.Author, &v.Comment, &v.RunID, &v.CreatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &v.Guide); err != nil {
		return nil, err
	}
	v.Rules = v.Guide.Rules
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
			_, r := g.Guide.Rule(p.RuleID)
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
		g := target.Guide
		// Новые правила после отката не должны получить id удалённых.
		if cur.Guide.NextID > g.NextID {
			g.NextID = cur.Guide.NextID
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
		next, err := applyProposal(cur.Guide, *p, text)
		if err != nil {
			conflict = err.Error()
			return errSameVersion
		}
		guide, err = insertGuideVersion(ctx, tx, cur.Version, next, who, proposalComment(*p, cur.Guide, text), p.RunID)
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
		_, r := g.Rule(p.RuleID)
		if r != nil {
			return "Удалено правило " + p.RuleID + ": " + truncate(r.Text, 200)
		}
		return "Удалено правило " + p.RuleID
	}
}
