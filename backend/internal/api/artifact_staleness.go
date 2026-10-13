package api

// Устаревшие схемы (internal/artifacts): каждая схема хранит отпечатки
// входов, из которых построена; изменился вход — схема и всё, что от неё
// зависит, устарели. Адаптер — единственное место, где api знает об artifacts.
//
//   GET /api/projects/{id}/staleness — {stale: {вкладка: [изменившиеся входы]}}

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"time"

	"arcspace/backend/internal/artifacts"
	"arcspace/backend/internal/passport"

	"github.com/jackc/pgx/v5/pgxpool"
)

// storedArtifacts — то, что нужно для отпечатков, из result проекта.
type storedArtifacts struct {
	ArchModel *ArchModel         `json:"archModel"`
	Passport  *passport.Passport `json:"passport"`
	Stories   []WBSStory         `json:"wbsStories"`
	API       *C4Diagram         `json:"_api"`
	Sequence  *C4Diagram         `json:"_sequence"`
}

// fingerprints — текущее состояние входов проекта.
func (a storedArtifacts) fingerprints() artifacts.Fingerprints {
	fp := artifacts.Fingerprints{}
	if a.ArchModel != nil {
		fp[artifacts.Model] = strconv.Itoa(a.ArchModel.Rev)
	}
	if a.Passport != nil {
		fp[artifacts.Passport] = artifacts.Hash(a.Passport.Constraints())
	}
	keys := make([]string, 0, len(a.Stories))
	for _, s := range a.Stories {
		keys = append(keys, s.ID+" "+s.Name)
	}
	sort.Strings(keys)
	fp[artifacts.Stories] = artifacts.Hash(keys...)
	if a.API != nil {
		fp[artifacts.API] = artifacts.Hash(a.API.OpenAPISpec)
	}
	return fp
}

func loadStoredArtifacts(ctx context.Context, pool *pgxpool.Pool, projectID string) (storedArtifacts, error) {
	var a storedArtifacts
	if pool == nil || projectID == "" {
		return a, errNoArchModel
	}
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT COALESCE(result, '{}'::jsonb) FROM saved_projects WHERE id=$1`, projectID).Scan(&raw); err != nil {
		return a, err
	}
	err := json.Unmarshal(raw, &a)
	return a, err
}

// projectStaleness — устаревшие вкладки и причины.
func projectStaleness(a storedArtifacts) map[string][]string {
	bases := map[string]map[string]string{}
	if a.ArchModel != nil && a.ArchModel.Basis != nil {
		bases[artifacts.Model] = a.ArchModel.Basis
	}
	// API и Sequence, нарисованные из модели, устаревают вместе с ней.
	fromModel := map[string]bool{}
	for tab, d := range map[string]*C4Diagram{artifacts.API: a.API, artifacts.Sequence: a.Sequence} {
		switch {
		case d == nil:
		case d.Source == diagramSourceModel:
			fromModel[tab] = true
		case d.Basis != nil:
			bases[tab] = d.Basis
		}
	}
	out := artifacts.Stale(a.fingerprints(), bases)
	if why, ok := out[artifacts.Model]; ok {
		for tab := range fromModel {
			out[tab] = why
		}
	}
	delete(out, artifacts.Model) // не вкладка: устаревание модели видно на её схемах
	return out
}

// stampBasis — основание LLM-схемы (API, Sequence) перед сохранением.
// Починка не меняет входов: у починенной схемы остаётся прежнее основание.
func (s *JobProcessorSet) stampBasis(ctx context.Context, projectID, tab string, d *C4Diagram, repair bool) {
	if d == nil || (tab != artifacts.API && tab != artifacts.Sequence) {
		return
	}
	a, err := loadStoredArtifacts(ctx, s.Pool, projectID)
	if err != nil {
		return
	}
	if repair {
		if prev := map[string]*C4Diagram{artifacts.API: a.API, artifacts.Sequence: a.Sequence}[tab]; prev != nil {
			d.Basis = prev.Basis
		}
		return
	}
	d.Basis = artifacts.BasisFor(tab, a.fingerprints())
}

// modelBasis — отпечатки входов сохраняемой модели: паспорт, а если в модели
// есть операции — и истории WBS, по которым они построены.
func modelBasis(ctx context.Context, pool *pgxpool.Pool, projectID string, m *ArchModel) map[string]string {
	b := map[string]string{artifacts.Passport: artifacts.Hash(projectConstraints(ctx, pool, projectID))}
	if m != nil && len(m.Operations) > 0 {
		if a, err := loadStoredArtifacts(ctx, pool, projectID); err == nil {
			b[artifacts.Stories] = storiesFingerprint(a.Stories)
		}
	}
	return b
}

func (h *ProjectHandler) handleStaleness(w http.ResponseWriter, r *http.Request, projectID string) {
	if r.Method != http.MethodGet {
		JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	a, err := loadStoredArtifacts(ctx, h.Pool, projectID)
	if err != nil {
		JSONError(w, "project not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"stale": projectStaleness(a)})
}
