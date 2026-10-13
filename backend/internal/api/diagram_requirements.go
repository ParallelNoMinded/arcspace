package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"arcspace/backend/internal/ai"
	plantumlLib "arcspace/backend/internal/plantuml"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Большой PRD и схемы C3+.
//
// Если включено сжатие (PRD_SUMMARY_TOKENS), C1/C2 строятся по сжатому PRD (summarizeRequirements, порог
// summaryThreshold), а C3/Deploy/Sequence/ER/API генерировались по клику по
// полному тексту. На PRD в ~75 000 символов одна схема шла 7–10 минут и часто
// упиралась в C4Timeout. Теперь сжатие сохраняется в проект
// (result.requirementsDigest) и переиспользуется генерацией схем.

// requirementsDigest — сжатый PRD и хэш исходного текста (для инвалидации
// после замены требований проекта).
type requirementsDigest struct {
	Hash string `json:"hash"`
	Text string `json:"text"`
}

// digestTimeout — бюджет на сжатие PRD внутри задачи схемы (отдельно от C4Timeout).
const digestTimeout = 10 * time.Minute

func requirementsHash(s string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(s)))
	return hex.EncodeToString(sum[:])
}

func newRequirementsDigest(prd, summary string) *requirementsDigest {
	return &requirementsDigest{Hash: requirementsHash(prd), Text: summary}
}

// digestLocks — по одному сжатию на проект: пять вкладок, открытых подряд,
// не должны сжимать один PRD пять раз.
var digestLocks sync.Map

// loadProjectPRD читает требования проекта и сохранённое сжатие.
func loadProjectPRD(ctx context.Context, pool *pgxpool.Pool, projectID string) (string, *requirementsDigest, error) {
	var prd string
	var raw []byte
	err := pool.QueryRow(ctx,
		`SELECT COALESCE(requirements, ''), result->'requirementsDigest' FROM saved_projects WHERE id=$1`,
		projectID).Scan(&prd, &raw)
	if err != nil {
		return "", nil, err
	}
	var d *requirementsDigest
	if len(raw) > 0 && string(raw) != "null" {
		d = &requirementsDigest{}
		if err := json.Unmarshal(raw, d); err != nil {
			d = nil
		}
	}
	return strings.TrimSpace(prd), d, nil
}

// findDigestByHash — сохранённое сжатие того же PRD из любого проекта
// (самое свежее); nil — нет.
func findDigestByHash(ctx context.Context, pool *pgxpool.Pool, prd string) *requirementsDigest {
	if pool == nil || CountTokens(prd) <= summaryThreshold() {
		return nil
	}
	qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var raw []byte
	if err := pool.QueryRow(qctx,
		`SELECT result->'requirementsDigest' FROM saved_projects
		 WHERE result->'requirementsDigest'->>'hash' = $1 ORDER BY updated_at DESC LIMIT 1`,
		requirementsHash(prd)).Scan(&raw); err != nil {
		return nil
	}
	d := &requirementsDigest{}
	if json.Unmarshal(raw, d) != nil || digestFor(d, prd) == "" {
		return nil
	}
	return d
}

// saveProjectResultKeys атомарно дописывает ключи в result проекта (JSONB ||),
// без чтения: параллельные задачи схем не затирают друг друга.
func saveProjectResultKeys(ctx context.Context, pool *pgxpool.Pool, projectID string, patch map[string]any) error {
	b, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	tag, err := pool.Exec(ctx,
		`UPDATE saved_projects SET result = COALESCE(result, '{}'::jsonb) || $1::jsonb, updated_at = NOW() WHERE id = $2`,
		string(b), projectID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("project %s not found", projectID)
	}
	return nil
}

func digestFor(d *requirementsDigest, prd string) string {
	if d == nil || strings.TrimSpace(d.Text) == "" || d.Hash != requirementsHash(prd) {
		return ""
	}
	return d.Text
}

// diagramRequirements возвращает текст требований для промпта схемы. Короткий
// PRD — как есть. Длинный — сжатый: из проекта, если сжатие актуально, иначе
// сжимается один раз и сохраняется. Если текст начинается с PRD проекта
// (перегенерация с фидбеком), заменяется только PRD, хвост с фидбеком остаётся.
// Любая ошибка — полный текст, как раньше.
func (s *JobProcessorSet) diagramRequirements(ctx context.Context, router *ai.Router, projectID, reqText string) string {
	if CountTokens(reqText) <= summaryThreshold() {
		return reqText
	}
	prd, tail := reqText, ""
	canStore := false
	if projectID != "" && s.Pool != nil {
		stored, d, err := loadProjectPRD(ctx, s.Pool, projectID)
		if err == nil && stored != "" && strings.HasPrefix(reqText, stored) {
			prd, tail, canStore = stored, reqText[len(stored):], true
			if text := digestFor(d, prd); text != "" {
				return text + tail
			}
		}
	}
	if canStore {
		mu, _ := digestLocks.LoadOrStore(projectID, &sync.Mutex{})
		mu.(*sync.Mutex).Lock()
		defer mu.(*sync.Mutex).Unlock()
		// Пока ждали блокировку, соседняя задача могла уже сжать PRD.
		if _, d, err := loadProjectPRD(ctx, s.Pool, projectID); err == nil {
			if text := digestFor(d, prd); text != "" {
				return text + tail
			}
		}
	}

	sctx, cancel := context.WithTimeout(ctx, digestTimeout)
	defer cancel()
	summary, err := summarizeRequirements(sctx, s.Queue, router, prd)
	summary = strings.TrimSpace(summary)
	if err != nil || summary == "" {
		slog.Warn("diagram: PRD summarization failed, using full requirements", "project", projectID, "error", err)
		return reqText
	}
	slog.Info("diagram: PRD summarized", "project", projectID,
		"original_tokens", CountTokens(prd), "summary_tokens", CountTokens(summary))
	if canStore {
		if err := saveProjectResultKeys(ctx, s.Pool, projectID, map[string]any{
			"requirementsDigest": newRequirementsDigest(prd, summary),
		}); err != nil {
			slog.Warn("diagram: save requirements digest failed", "project", projectID, "error", err)
		}
	}
	return summary + tail
}

// diagramUsable — результат можно сохранять в проект: PlantUML рендерится,
// для API — это OpenAPI YAML. Битый результат не сохраняем: фронт починит его
// или покажет ошибку, а вкладка останется «несгенерированной».
func diagramUsable(ctx context.Context, diagramType string, d *C4Diagram) bool {
	if d == nil {
		return false
	}
	if diagramType == "api" {
		return looksLikeOpenAPIYAML(d.OpenAPISpec)
	}
	if strings.TrimSpace(d.PumlCode) == "" {
		return false
	}
	_, err := plantumlLib.Render(ctx, d.PumlCode)
	return err == nil
}

// saveDiagramToProject сохраняет готовую схему в проект на сервере: генерация
// идёт минутами, и раньше результат терялся, если пользователь ушёл со страницы
// (сохранял только браузер).
func (s *JobProcessorSet) saveDiagramToProject(ctx context.Context, projectID, diagramType string, d *C4Diagram) {
	key, ok := resultDiagramKeys[diagramType]
	if projectID == "" || s.Pool == nil || !ok {
		return
	}
	if !diagramUsable(ctx, diagramType, d) {
		slog.Info("diagram not saved to project: does not render", "project", projectID, "type", diagramType)
		return
	}
	if err := saveProjectResultKeys(ctx, s.Pool, projectID, map[string]any{key: d}); err != nil {
		slog.Warn("diagram save to project failed", "project", projectID, "type", diagramType, "error", err)
		return
	}
	slog.Info("diagram saved to project", "project", projectID, "type", diagramType)
	snapshotProjectGraph(ctx, s.Pool, projectID, "", "diagram "+diagramType)
}
