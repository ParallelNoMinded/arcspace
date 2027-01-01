package api

// Предложенные ревизии модели архитектуры. Когда база зафиксирована,
// перегенерация с фидбеком или «с нуля» не меняет модель сразу: изменения
// по элементам сохраняются как предложение (result.modelProposal), и
// архитектор принимает их поштучно. Изменения элементов базы по умолчанию
// не приняты — это решение архитектора вместо автоматического отката.
//
//   GET    /api/projects/{id}/model-proposal
//   POST   /api/projects/{id}/model-proposal/accept  — {changes: [id]}
//   DELETE /api/projects/{id}/model-proposal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"arcspace/backend/internal/auth"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ModelProposal — предложенная ревизия модели.
type ModelProposal struct {
	ID         string            `json:"id"`
	BaseRev    int               `json:"baseRev"`
	Model      *ArchModel        `json:"model"`
	Changes    []ModelChange     `json:"changes"`
	Summary    string            `json:"summary"`
	Feedback   string            `json:"feedback,omitempty"`
	Provenance *SchemaProvenance `json:"provenance,omitempty"`
	CreatedAt  time.Time         `json:"createdAt"`
}

// ProposalRef — ссылка на предложение в ответе генерации схемы.
type ProposalRef struct {
	ID      string `json:"id"`
	Summary string `json:"summary"`
	Changes int    `json:"changes"`
}

// errModelProposed — изменения модели сохранены как предложение.
type errModelProposed struct{ P *ModelProposal }

func (e *errModelProposed) Error() string {
	return "изменения модели архитектуры ждут решения архитектора: " + e.P.Summary
}

type proposalsKey struct{}

// withProposals — перегенерации в ctx при зафиксированной базе дают предложение.
func withProposals(ctx context.Context) context.Context {
	return context.WithValue(ctx, proposalsKey{}, true)
}

func proposalsEnabled(ctx context.Context) bool {
	v, _ := ctx.Value(proposalsKey{}).(bool)
	return v
}

// proposeModel — предложение вместо сохранения, если база зафиксирована и
// модель изменилась. nil — предлагать нечего (сохранять как обычно).
func (s *JobProcessorSet) proposeModel(ctx context.Context, projectID string, stored, next *ArchModel, feedback string) (*ModelProposal, error) {
	baseline := s.baselineElementIDs(ctx, projectID)
	if !proposalsEnabled(ctx) || len(baseline) == 0 || s.Pool == nil {
		return nil, nil
	}
	changes := diffModels(stored, next, baseline)
	if len(changes) == 0 {
		return nil, nil
	}
	p := &ModelProposal{ID: uuid.NewString(), BaseRev: stored.Rev, Model: next, Changes: changes,
		Summary: summarizeChanges(changes), Feedback: feedback, CreatedAt: time.Now().UTC()}
	if pv, ok := provenanceFrom(ctx); ok {
		p.Provenance = &pv
	}
	if err := saveProjectResultKeys(ctx, s.Pool, projectID, map[string]any{"modelProposal": p}); err != nil {
		return nil, err
	}
	slog.Info("arch model change proposed", "project", projectID, "changes", len(changes))
	return p, nil
}

// proposedTab — текущая схема вкладки и ссылка на предложение.
func (s *JobProcessorSet) proposedTab(ctx context.Context, projectID, tab string, p *ModelProposal) *C4Diagram {
	d := &C4Diagram{}
	if cur, _, err := s.loadProjectModel(ctx, projectID); err == nil {
		if r := renderModelTab(cur, tab); r != nil {
			d = r
			d.Provenance = cur.Provenance
		}
	}
	d.Proposal = &ProposalRef{ID: p.ID, Summary: p.Summary, Changes: len(p.Changes)}
	return d
}

func loadModelProposal(ctx context.Context, pool *pgxpool.Pool, projectID string) (*ModelProposal, error) {
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT result->'modelProposal' FROM saved_projects WHERE id=$1`, projectID).Scan(&raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var p ModelProposal
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// acceptProposal — принятые изменения поверх текущей модели; модель с тех пор
// менялась — ошибка (предложение устарело).
func (s *JobProcessorSet) acceptProposal(ctx context.Context, projectID, user string, ids []string) (map[string]*C4Diagram, int, error) {
	p, err := loadModelProposal(ctx, s.Pool, projectID)
	if err != nil || p == nil {
		return nil, 0, fmt.Errorf("предложения нет")
	}
	stored, _, err := s.loadProjectModel(ctx, projectID)
	if err != nil {
		return nil, 0, err
	}
	if stored.Rev != p.BaseRev {
		return nil, 0, errModelConflict
	}
	accepted := map[string]bool{}
	known := map[string]bool{}
	for _, c := range p.Changes {
		known[c.ID] = true
	}
	for _, id := range ids {
		if known[id] {
			accepted[id] = true
		}
	}
	merged := mergeModels(stored, p.Model, accepted)
	tabs := renderAllModelTabs(merged)
	pv := SchemaProvenance{Action: "proposal", By: user, At: time.Now().UTC()}
	if p.Provenance != nil {
		pv.LLM, pv.PromptVersion = p.Provenance.LLM, p.Provenance.PromptVersion
	}
	if err := saveModelPatch(withProvenance(ctx, pv), s, projectID, stored.Rev, merged, tabs); err != nil {
		return nil, 0, err
	}
	if err := saveProjectResultKeys(ctx, s.Pool, projectID, map[string]any{"modelProposal": nil}); err != nil {
		slog.Warn("arch proposal: clear proposal", "project", projectID, "error", err)
	}
	return tabs, len(accepted), nil
}

func (h *ProjectHandler) handleModelProposal(w http.ResponseWriter, r *http.Request, projectID string, parts []string) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	action := ""
	if len(parts) >= 3 {
		action = strings.Trim(parts[2], "/")
	}
	s := &JobProcessorSet{Pool: h.Pool}
	switch {
	case action == "" && r.Method == http.MethodGet:
		p, err := loadModelProposal(ctx, h.Pool, projectID)
		if err != nil {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		if p == nil {
			JSONError(w, "предложения нет", http.StatusNotFound)
			return
		}
		p.Model = nil // клиенту — только изменения
		writeJSON(w, http.StatusOK, p)
	case action == "" && r.Method == http.MethodDelete:
		if err := saveProjectResultKeys(ctx, h.Pool, projectID, map[string]any{"modelProposal": nil}); err != nil {
			JSONError(w, "project not found", http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case action == "accept" && r.Method == http.MethodPost:
		var body struct {
			Changes []string `json:"changes"`
		}
		// осознанно игнорируем: тело запроса необязательное — при ошибке остаются значения по умолчанию.
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body)
		tabs, n, err := s.acceptProposal(ctx, projectID, auth.ContextEmail(r.Context()), body.Changes)
		switch {
		case errors.Is(err, errModelConflict):
			JSONError(w, "модель изменилась после предложения — перегенерируйте схему", http.StatusConflict)
		case err != nil:
			JSONError(w, err.Error(), http.StatusBadRequest)
		default:
			writeJSON(w, http.StatusOK, map[string]any{"applied": n, "tabs": tabs})
		}
	default:
		JSONError(w, "not found", http.StatusNotFound)
	}
}
