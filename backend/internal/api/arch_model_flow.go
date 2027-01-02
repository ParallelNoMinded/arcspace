package api

// Сценарий схем из ArchModel (ADR-041): загрузить модель проекта → втянуть
// ручные правки PlantUML → применить фидбек → дорисовать компоненты C3 →
// отрисовать все схемы и сохранить вместе с моделью.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"arcspace/backend/internal/ai"
	plantumlLib "arcspace/backend/internal/plantuml"
)

// renderPlantUML — рендер PlantUML (переменная — для тестов).
var renderPlantUML = plantumlLib.Render

var errNoArchModel = errors.New("в проекте нет модели архитектуры")

// feedbackMarker — так фронт помечает фидбек в промпте перегенерации (App.tsx, buildRegenPrompt).
const feedbackMarker = "Фидбек пользователя для исправления схемы:"

// modelFeedback — текст фидбека из промпта перегенерации; пусто — фидбека нет
// (ошибки рендера к модели не относятся: схема из модели рендерится всегда).
func modelFeedback(text string) string {
	i := strings.Index(text, feedbackMarker)
	if i < 0 {
		return ""
	}
	fb := text[i+len(feedbackMarker):]
	if j := strings.Index(fb, "\n\n=== "); j >= 0 {
		fb = fb[:j]
	}
	return strings.TrimSpace(fb)
}

// withoutFeedback — промпт перегенерации без блока фидбека и ошибок (только PRD).
func withoutFeedback(text string) string {
	for _, marker := range []string{feedbackMarker, "=== ОШИБКИ ТЕКУЩЕЙ СХЕМЫ"} {
		if i := strings.Index(text, marker); i >= 0 {
			text = text[:i]
		}
	}
	return strings.TrimSpace(text)
}

// modelResultPatch — ключи result проекта для модели и её схем. C3, которую
// модель нарисовать не может (у нового целевого контейнера нет компонентов),
// очищается: иначе устаревшая схема осталась бы на вкладке и втянулась бы
// обратно как «ручная правка». ERD без таблиц не трогается — это LLM-путь.
func modelResultPatch(m *ArchModel, tabs map[string]*C4Diagram) map[string]any {
	patch := map[string]any{"archModel": m, "archModelError": ""}
	for _, tab := range modelTabs {
		key := resultDiagramKeys[tab]
		if d := tabs[tab]; d != nil {
			patch[key] = d
		} else if tab == "c3" {
			patch[key] = nil
		}
	}
	if c2 := tabs["c2"]; c2 != nil {
		patch["pumlCode"] = c2.PumlCode
	}
	return patch
}

var errModelConflict = errors.New("модель архитектуры изменилась параллельно")

// saveModelPatch — сохранение модели и схем, только если в проекте всё ещё
// ревизия baseRev (0 — модели нет). Две задачи одного проекта (фидбек к C2
// и открытие C3, бэкенд в нескольких репликах) не затирают друг друга.
func saveModelPatch(ctx context.Context, s *JobProcessorSet, projectID string, baseRev int, m *ArchModel, tabs map[string]*C4Diagram) error {
	m.Rev = baseRev + 1
	m.Basis = modelBasis(ctx, s.Pool, projectID, m)
	stampModelProvenance(ctx, m, tabs)
	b, err := json.Marshal(modelResultPatch(m, tabs))
	if err != nil {
		return err
	}
	tag, err := s.Pool.Exec(ctx,
		`UPDATE saved_projects SET result = COALESCE(result, '{}'::jsonb) || $1::jsonb, updated_at = NOW()
		 WHERE id = $2 AND COALESCE((result->'archModel'->>'rev')::int, 0) = $3`,
		string(b), projectID, baseRev)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errModelConflict
	}
	snapshotProjectGraph(ctx, s.Pool, projectID, "", "arch model")
	return nil
}

// loadProjectModel — модель проекта и его сохранённые схемы.
func (s *JobProcessorSet) loadProjectModel(ctx context.Context, projectID string) (*ArchModel, CheckInput, error) {
	if projectID == "" || s.Pool == nil {
		return nil, CheckInput{}, errNoArchModel
	}
	var resultJSON []byte
	if err := s.Pool.QueryRow(ctx,
		`SELECT COALESCE(result, '{}'::jsonb) FROM saved_projects WHERE id=$1`, projectID).Scan(&resultJSON); err != nil {
		return nil, CheckInput{}, errNoArchModel
	}
	var stored struct {
		ArchModel *ArchModel `json:"archModel"`
	}
	if json.Unmarshal(resultJSON, &stored) != nil || stored.ArchModel == nil || stored.ArchModel.Valid() != nil {
		return nil, CheckInput{}, errNoArchModel
	}
	return stored.ArchModel, consistencyInputFromResult(resultJSON), nil
}

const modelSaveAttempts = 3

// refreshProjectModel — модель проекта после ручных правок и фидбека, все
// схемы из неё; модель и схемы сохраняются в проект (с оптимистичной
// блокировкой: при параллельном изменении — повтор поверх свежей модели).
// need — что достроить в модели (C3, операции, сценарии). errNoArchModel — у проекта нет модели.
func (s *JobProcessorSet) refreshProjectModel(ctx context.Context, router *ai.Router, projectID, requirements, feedback string, need modelNeeds) (*ArchModel, map[string]*C4Diagram, error) {
	// «Сгенерировать с нуля»: новая модель по PRD (без блока фидбека — он
	// применяется следом правкой), без опоры на прежнюю. Строится один раз:
	// повтор сохранения при конфликте её не перестраивает.
	var freshModel *ArchModel
	var freshTabs map[string]*C4Diagram
	if isFreshGeneration(ctx) {
		stored, _, err := s.loadProjectModel(ctx, projectID)
		if err != nil {
			return nil, nil, err
		}
		// «С нуля» не обходит зафиксированную базу и строится столькими же
		// прогонами, как анализ проекта.
		baseline := s.baselineElementIDs(ctx, projectID)
		gm, err := generateArchModelConsensus(s.withProjectConsensus(ctx, projectID), s.Queue, router,
			withoutFeedback(requirements), baselineRegistry(stored, baseline), s.projectStories(ctx, projectID))
		if err != nil {
			return nil, nil, fmt.Errorf("модель архитектуры с нуля: %w", err)
		}
		if freshModel, freshTabs, _, err = s.applyModelChanges(ctx, router, gm, requirements, feedback, need); err != nil {
			return nil, nil, err
		}
		// С предложениями решение по базе принимает архитектор, без них — защита базы.
		if !proposalsEnabled(ctx) {
			if restored := guardBaseline(stored, freshModel, baseline, feedback); len(restored) > 0 {
				slog.Warn("arch model from scratch: baseline elements restored", "project", projectID, "elements", restored)
				freshTabs = renderAllModelTabs(freshModel)
			}
		}
	}
	for attempt := 0; ; attempt++ {
		stored, in, err := s.loadProjectModel(ctx, projectID)
		if err != nil {
			return nil, nil, err
		}
		baseRev := stored.Rev
		m, tabs := freshModel, freshTabs
		if m == nil {
			m = stored.Clone()
			m.Normalize()
			absorbDiagramEdits(m, in.Diagrams)
			// Контракт, нарисованный из модели и исправленный вручную: новые
			// операции переходят в модель (иначе перерисовка их сотрёт).
			if a, err := loadStoredArtifacts(ctx, s.Pool, projectID); err == nil && a.API != nil && a.API.Source == diagramSourceModel {
				absorbSpecEdits(m, a.API.OpenAPISpec)
			}
			before := m.Clone()
			if m, tabs, _, err = s.applyModelChanges(ctx, router, m, requirements, feedback, need); err != nil {
				return nil, nil, err
			}
			// Правка по фидбеку не меняет базу молча (arch_baseline.go).
			if feedback != "" && !proposalsEnabled(ctx) {
				s.applyBaselineGuard(ctx, projectID, before, m, feedback)
				tabs = renderAllModelTabs(m)
			}
		}
		// База зафиксирована: фидбек и «с нуля» — предложение, а не изменение.
		if feedback != "" || freshModel != nil {
			if p, perr := s.proposeModel(ctx, projectID, stored, m, feedback); perr != nil {
				return nil, nil, perr
			} else if p != nil {
				return nil, nil, &errModelProposed{P: p}
			}
		}
		err = saveModelPatch(ctx, s, projectID, baseRev, m, tabs)
		if err == nil {
			return m, tabs, nil
		}
		if !errors.Is(err, errModelConflict) || attempt+1 >= modelSaveAttempts {
			return nil, nil, fmt.Errorf("сохранение модели архитектуры: %w", err)
		}
		slog.Info("arch model changed concurrently, retrying", "project", projectID, "attempt", attempt+1)
	}
}

// applyModelChanges — фидбек и компоненты C3 к модели, все схемы из неё.
// changed — модель изменилась (её нужно сохранить вместе со схемами).
func (s *JobProcessorSet) applyModelChanges(ctx context.Context, router *ai.Router, m *ArchModel, requirements, feedback string, need modelNeeds) (*ArchModel, map[string]*C4Diagram, bool, error) {
	changed := attachPlatform(m, requirements)
	if feedback != "" {
		upd, err := updateArchModel(ctx, s.Queue, router, m, feedback, requirements)
		if err != nil {
			return nil, nil, false, fmt.Errorf("правка модели архитектуры по фидбеку: %w", err)
		}
		m, changed = upd, true
	}
	more, err := completeModel(ctx, s.Queue, router, m, requirements, need)
	if err != nil {
		return nil, nil, false, err
	}
	return m, renderAllModelTabs(m), changed || more, nil
}

// batchModelTabs — схемы модели для пакетной генерации: модель проекта (после
// ручных правок и фидбека) или новая — поверх сохранённых C1/C2. Модель
// кладётся в results (сохранится вместе со схемами). nil — модель не
// построена, все вкладки идут через LLM (причина — в results.archModelError).
func (s *JobProcessorSet) batchModelTabs(ctx context.Context, router *ai.Router, req DiagramAllReq, arch CheckInput, rawRequirements string, types []string, results map[string]interface{}) map[string]*C4Diagram {
	anyModelTab := false
	for _, t := range types {
		anyModelTab = anyModelTab || isModelTab(t)
	}
	if !anyModelTab {
		return nil
	}
	need := needsFor(types...)
	feedback := modelFeedback(rawRequirements)
	// Модель и схемы сохраняются сразу под каноническими ключами (c1Context,
	// c2Containers…): итоговое сохранение пакета модельные вкладки не пишет.
	_, tabs, err := s.projectModelTabs(ctx, router, req.ProjectID, req.Requirements, feedback, need)
	if err != nil {
		slog.Warn("diagram_all: arch model unavailable, LLM diagrams", "project", req.ProjectID, "error", err)
		results["archModelError"] = err.Error()
		return nil
	}
	return tabs
}

// existingRegistry — элементы уже сохранённых C1/C2 проекта (для модели,
// которая строится поверх старых схем: id сохраняются).
func existingRegistry(in CheckInput) string {
	f := extractArchFacts(in)
	all := append(append([]archElem{}, f.C1.Elems...), f.C2.Elems...)
	var b strings.Builder
	b.WriteString(registrySection("Акторы", elemsOfKind(all, kindActor)))
	b.WriteString(registrySection("Система", elemsOfKind(all, kindSystem)))
	b.WriteString(registrySection("Внешние системы", elemsOfKind(all, kindExternal)))
	b.WriteString(registrySection("Контейнеры", elemsOfKind(all, kindContainer)))
	return strings.TrimSpace(b.String())
}

// repairModelTab — «починка» схемы, которую рисует модель архитектуры.
// handled=false — схема правлена вручную (код не совпадает с отрисовкой
// модели) или модели нет: чинит LLM, как раньше. Иначе схема перерисовывается
// из модели; если не рендерится и она — это ошибка отрисовки кода, о ней
// сообщается, а модель не трогается.
func (s *JobProcessorSet) repairModelTab(ctx context.Context, req EnqueueAnalysisReq) (*C4Diagram, bool, error) {
	m, _, err := s.loadProjectModel(ctx, req.ProjectID)
	if err != nil {
		return nil, false, nil
	}
	current := req.CurrentCode
	if req.Type == "api" {
		current = req.CurrentSpec
	}
	d, handled, err := modelTabRepair(ctx, m, req.Type, current)
	if err != nil {
		slog.Error("model tab does not render", "project", req.ProjectID, "tab", req.Type, "error", err)
	}
	if handled && err == nil {
		d.Provenance = m.Provenance // перерисовка той же модели
		s.saveDiagramToProject(ctx, req.ProjectID, req.Type, d)
	}
	return d, handled, err
}

// modelTabRepair — решение по починке схемы модели (без БД).
func modelTabRepair(ctx context.Context, m *ArchModel, tab, current string) (*C4Diagram, bool, error) {
	d := renderModelTab(m, tab)
	if d == nil {
		return nil, false, nil
	}
	drawn := d.PumlCode
	if tab == "api" {
		drawn = d.OpenAPISpec
	}
	if cur := strings.TrimSpace(current); cur != "" && cur != strings.TrimSpace(drawn) {
		return nil, false, nil
	}
	if tab == "api" { // контракт из модели — YAML кода, рендер PlantUML не нужен
		return d, true, nil
	}
	if _, rerr := renderPlantUML(ctx, d.PumlCode); rerr != nil {
		return nil, true, fmt.Errorf("схема %s нарисована из модели архитектуры и не рендерится — это ошибка отрисовки, а не модели; "+
			"LLM-починка отключена, чтобы не испортить модель (%v)", strings.ToUpper(tab), rerr)
	}
	return d, true, nil
}

// projectModelTabs — модель проекта и все её схемы после фидбека. Модели нет —
// она строится (поверх сохранённых C1/C2: их id сохраняются) и сохраняется.
// Схемы модели (C1, C2, C3, Deploy, ER) LLM не рисует ни в каком случае: иначе
// у проекта появились бы схемы, не связанные с моделью.
func (s *JobProcessorSet) projectModelTabs(ctx context.Context, router *ai.Router, projectID, requirements, feedback string, need modelNeeds) (*ArchModel, map[string]*C4Diagram, error) {
	need = s.withStories(ctx, projectID, need)
	m, tabs, err := s.refreshProjectModel(ctx, router, projectID, requirements, feedback, need)
	if !errors.Is(err, errNoArchModel) {
		return m, tabs, err
	}
	arch, _, _ := s.projectArtifacts(ctx, projectID)
	m, err = generateArchModelConsensus(s.withProjectConsensus(ctx, projectID), s.Queue, router, withoutFeedback(requirements), existingRegistry(arch), s.projectStories(ctx, projectID))
	if err != nil {
		return nil, nil, fmt.Errorf("модель архитектуры: %w", err)
	}
	if m, tabs, _, err = s.applyModelChanges(ctx, router, m, requirements, feedback, need); err != nil {
		return nil, nil, err
	}
	if projectID != "" && s.Pool != nil {
		if serr := saveModelPatch(ctx, s, projectID, 0, m, tabs); errors.Is(serr, errModelConflict) {
			// Модель успела появиться (параллельная задача) — берём её.
			return s.refreshProjectModel(ctx, router, projectID, requirements, feedback, need)
		} else if serr != nil {
			slog.Warn("arch model save failed", "project", projectID, "error", serr)
		}
	}
	return m, tabs, nil
}

// modelTabMissing — почему модель не дала схему вкладки.
func modelTabMissing(tab string) error {
	switch tab {
	case "er":
		return fmt.Errorf("в модели архитектуры нет таблиц: опишите сущности фидбеком к C2 или ER — ERD рисуется только из модели")
	case "c3":
		return fmt.Errorf("в модели архитектуры нет сервиса для C3")
	}
	return fmt.Errorf("модель архитектуры не дала схему %s", tab)
}
