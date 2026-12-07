package api

import (
	"encoding/json"
	"fmt"
	"time"

	"arcspace/backend/internal/db"
)

type FlexStrings []string

func (fs *FlexStrings) UnmarshalJSON(data []byte) error {
	var arr []string
	if err := json.Unmarshal(data, &arr); err == nil {
		*fs = arr
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*fs = []string{s}
		return nil
	}
	return fmt.Errorf("FlexStrings: cannot unmarshal %s", string(data))
}

type HealthResp struct {
	Status string `json:"status"`
	Mode   string `json:"mode"`
	DB     string `json:"db,omitempty"`
}
type RenderReq struct{ Code string }
type RenderResp struct {
	SVG   string `json:"svg"`
	Error string `json:"error"`
}

type AnalyzeReq struct {
	Requirements string `json:"requirements"`
	ProjectID    string `json:"projectId,omitempty"`
	Stream       bool   `json:"stream,omitempty"`
	Provider     string `json:"provider,omitempty"`
}

type ReAnalyzeReq struct {
	Requirements string            `json:"requirements"`
	TechMappings []TechMappingItem `json:"techMappings"`
}

type DiagramReq struct {
	Requirements string `json:"requirements"`
	Context      string `json:"context,omitempty"`
	// Repair-режим: чинить существующий код, а не генерировать заново.
	// Mode: "" (как раньше) или "repair".
	Mode             string `json:"mode,omitempty"`
	CurrentCode      string `json:"currentCode,omitempty"`
	RenderError      string `json:"renderError,omitempty"`
	CurrentSpec      string `json:"currentSpec,omitempty"`
	ValidationErrors string `json:"validationErrors,omitempty"`
}

type C4Diagram struct {
	PumlCode    string `json:"pumlCode"`
	OpenAPISpec string `json:"openapiSpec,omitempty"`
	Summary     string `json:"summary"`
	// Source — "model": схема нарисована из ArchModel (ADR-041), иначе пусто.
	Source string `json:"source,omitempty"`
	// Basis — отпечатки входов, из которых построена схема (internal/artifacts):
	// по ним видно, что схема устарела.
	Basis map[string]string `json:"basis,omitempty"`
	// Provenance — какой моделью, промптом, действием и кем сделана схема.
	Provenance *SchemaProvenance `json:"provenance,omitempty"`
	// Proposal — изменения модели ждут решения архитектора (arch_proposal.go);
	// схема при этом прежняя. Только в ответе генерации, не в проекте.
	Proposal    *ProposalRef      `json:"proposal,omitempty"`
	DeployViews map[string]string `json:"deployViews,omitempty"`
}

type RiskItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Source      string `json:"source"`
	Status      string `json:"status"`
	Resolution  string `json:"resolution,omitempty"`
	ResolvedTo  string `json:"resolvedTo,omitempty"`
}

type Slide struct {
	Title  string   `json:"title"`
	Points []string `json:"points"`
}

// --- AI Pipeline Types ---

type AIGeneratedEpic struct {
	ID                 string      `json:"id"`
	Name               string      `json:"name"`
	Objective          string      `json:"objective"`
	OrderIndex         int         `json:"orderIndex"`
	BusinessValue      int         `json:"businessValue"`
	Assumptions        string      `json:"assumptions,omitempty"`
	AcceptanceCriteria FlexStrings `json:"acceptanceCriteria"`
	Priority           string      `json:"priority"`
}

type AIGeneratedStory struct {
	ID                 string      `json:"id"`
	EpicID             string      `json:"epicId"`
	Role               string      `json:"role"`
	Goal               string      `json:"goal"`
	Benefit            string      `json:"benefit"`
	OrderIndex         int         `json:"orderIndex"`
	AcceptanceCriteria FlexStrings `json:"acceptanceCriteria,omitempty"`
	ComplexityLabel    string      `json:"complexityLabel,omitempty"`
	TechMapping        []string    `json:"techMapping"`
	Constraints        string      `json:"constraints,omitempty"`
}

type AIGeneratedTask struct {
	ID                 string       `json:"id"`
	StoryID            string       `json:"storyId,omitempty"`
	EpicID             string       `json:"epicId"`
	Name               string       `json:"name"`
	Description        string       `json:"description,omitempty"`
	EstimatedHours     float64      `json:"estimatedHours"`
	RoleName           string       `json:"roleName,omitempty"`
	RiskMultiplier     float64      `json:"riskMultiplier,omitempty"`
	DailyHours         float64      `json:"dailyHours,omitempty"`
	CustomRate         *float64     `json:"customRate,omitempty"`
	AcceptanceCriteria string       `json:"acceptanceCriteria,omitempty"`
	Constraints        string       `json:"constraints,omitempty"`
	OrderIndex         int          `json:"orderIndex"`
	NormID             string       `json:"normId,omitempty"`
	NormScale          aiNumber     `json:"normScale,omitempty"`
	ArchRefs           aiStringList `json:"archRefs,omitempty"`
	EstimateRationale  aiText       `json:"estimateRationale,omitempty"`
	// Структурированное обоснование (см. EstimateDetails).
	EstimateBreakdown   []aiEstimateItem `json:"estimateBreakdown,omitempty"`
	EstimateDrivers     aiStringList     `json:"estimateDrivers,omitempty"`
	EstimateAssumptions aiText           `json:"estimateAssumptions,omitempty"`
	AIRationale         aiText           `json:"aiRationale,omitempty"`
	EstimateConfidence  aiText           `json:"estimateConfidence,omitempty"`
}

type AnalysisResponse struct {
	Thoughts        []string `json:"thoughts"`
	PumlCode        string   `json:"pumlCode"`
	AnalysisSummary string   `json:"analysisSummary"`
	// Сжатый PRD (если включено сжатие и исходный длиннее summaryThreshold) — его же берут схемы C3+.
	RequirementsDigest *requirementsDigest `json:"requirementsDigest,omitempty"`
	// Источник PRD: имя загруженного файла и время загрузки (текст — в requirements проекта).
	PrdSource *PrdSource `json:"prdSource,omitempty"`
	// Откуда WBS: генерация Hermes — модель, время, итоги, заметки агента (ADR-030).
	WBSGeneration      *WBSGeneration `json:"wbsGeneration,omitempty"`
	PresentationSlides []Slide        `json:"presentationSlides"`
	Risks              []RiskItem     `json:"risks"`
	UnrecognizedTech   []string       `json:"unrecognizedTech"`
	MatchedTasks       []db.NormTask  `json:"matchedTasks,omitempty"`
	RecipeSteps        []string       `json:"recipeSteps,omitempty"`
	BDDScenario        string         `json:"bddScenario,omitempty"`

	// ArchModel — единая модель архитектуры, из неё рисуются C1/C2/C3/Deploy/ER
	// (ADR-041); ArchModelError — почему модель не построена (схемы — LLM).
	ArchModel      *ArchModel `json:"archModel,omitempty"`
	ArchModelError string     `json:"archModelError,omitempty"`
	// PrdPatch — анализ новой версии PRD от базового проекта (ADR-043).
	PrdPatch *PrdPatch `json:"prdPatch,omitempty"`
	// Preset — плашка запуска анализа (rnd|mvp|prod): уровень пакета документов,
	// доступного для скачивания без полного набора артефактов.
	Preset string `json:"preset,omitempty"`

	C1Context    *C4Diagram `json:"c1Context,omitempty"`
	C2Containers *C4Diagram `json:"c2Containers,omitempty"`

	C3       *C4Diagram `json:"_c3,omitempty"`
	Deploy   *C4Diagram `json:"_deploy,omitempty"`
	Sequence *C4Diagram `json:"_sequence,omitempty"`
	ER       *C4Diagram `json:"_er,omitempty"`
	API      *C4Diagram `json:"_api,omitempty"`

	Epics       []AIGeneratedEpic  `json:"epics,omitempty"`
	UserStories []AIGeneratedStory `json:"userStories,omitempty"`
	Tasks       []AIGeneratedTask  `json:"tasks,omitempty"`

	WBSPhases  []WBSPhase `json:"wbsPhases,omitempty"`
	WBSEpics   []WBSEpic  `json:"wbsEpics,omitempty"`
	WBSStories []WBSStory `json:"wbsStories,omitempty"`
	WBSTasks   []WBSTask  `json:"wbsTasks,omitempty"`
	WBSRisks   []WBSRisk  `json:"wbsRisks,omitempty"`

	EstimatorProjectID string            `json:"estimatorProjectId,omitempty"`
	EstimatorMapping   *EstimatorMapping `json:"estimatorMapping,omitempty"`

	GitLabProjectID  string `json:"gitlabProjectId,omitempty"`
	GitLabProjectURL string `json:"gitlabProjectUrl,omitempty"`

	OpenAPISpec string `json:"openapiSpec,omitempty"`
}

type EstimatorMapping struct {
	ProjectID string            `json:"projectId"`
	Phases    map[string]string `json:"phases"`
	Epics     map[string]string `json:"epics"`
	Stories   map[string]string `json:"stories"`
	Tasks     map[string]string `json:"tasks"`
	Risks     map[string]string `json:"risks,omitempty"`
}

// --- Flat WBS Types (stored in saved_projects.result.wbs*) ---

type WBSPhase struct {
	ID          string `json:"id"`
	ProjectID   string `json:"projectId"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	StartDate   string `json:"startDate,omitempty"`
	EndDate     string `json:"endDate,omitempty"`
	OrderIndex  int    `json:"orderIndex"`
}

type WBSEpic struct {
	ID            string `json:"id"`
	PhaseID       string `json:"phaseId"`
	Name          string `json:"name"`
	Description   string `json:"description,omitempty"`
	BusinessValue string `json:"businessValue,omitempty"`
	Assumptions   string `json:"assumptions,omitempty"`
	OrderIndex    int    `json:"orderIndex"`
}

// WBSRisk — риск узла WBS (модель Доли: множитель стоимости на фазе/эпике/истории/задаче).
type WBSRisk struct {
	ID             string  `json:"id"`
	ScopeLevel     string  `json:"scopeLevel"`
	PhaseID        string  `json:"phaseId,omitempty"`
	EpicID         string  `json:"epicId,omitempty"`
	StoryID        string  `json:"storyId,omitempty"`
	TaskID         string  `json:"taskId,omitempty"`
	Type           string  `json:"type"`
	Title          string  `json:"title"`
	Description    string  `json:"description,omitempty"`
	Probability    float64 `json:"probability"`
	Impact         string  `json:"impact"`
	Multiplier     float64 `json:"multiplier"`
	MitigationPlan string  `json:"mitigationPlan,omitempty"`
	CreatedAt      string  `json:"createdAt,omitempty"`
	UpdatedAt      string  `json:"updatedAt,omitempty"`
}

type WBSStory struct {
	ID                 string `json:"id"`
	EpicID             string `json:"epicId"`
	Name               string `json:"name"`
	Description        string `json:"description,omitempty"`
	AcceptanceCriteria string `json:"acceptanceCriteria,omitempty"`
	Constraints        string `json:"constraints,omitempty"`
	ComplexityLabel    string `json:"complexityLabel,omitempty"`
	OrderIndex         int    `json:"orderIndex"`
}

type WBSTask struct {
	ID                 string   `json:"id"`
	StoryID            string   `json:"storyId"`
	Name               string   `json:"name"`
	Description        string   `json:"description,omitempty"`
	EstimatedHours     float64  `json:"estimatedHours"`
	RoleID             string   `json:"roleId,omitempty"`
	RoleName           string   `json:"roleName,omitempty"`
	DailyHours         *float64 `json:"dailyHours,omitempty"`
	CustomRate         *float64 `json:"customRate,omitempty"`
	RiskMultiplier     *float64 `json:"riskMultiplier,omitempty"`
	AcceptanceCriteria string   `json:"acceptanceCriteria,omitempty"`
	Constraints        string   `json:"constraints,omitempty"`
	StartDate          string   `json:"startDate,omitempty"`
	EndDate            string   `json:"endDate,omitempty"`
	PredecessorTaskID  string   `json:"predecessorTaskId,omitempty"`
	OrderIndex         int      `json:"orderIndex"`
	NormID             string   `json:"normId,omitempty"`
	NormTitle          string   `json:"normTitle,omitempty"`
	// Оценка по нормированию (wbs_estimates.go): EstimatedHours — полная
	// разработка, AIHours — разработка через вайбкодинг, NormScale — применённый
	// коэффициент норматива, EstimateRationale — обоснование оценки,
	// NormRisk — "pending" (нет норматива, ждёт решения) | "confirmed" | "".
	AIHours           float64 `json:"aiHours,omitempty"`
	NormScale         float64 `json:"normScale,omitempty"`
	EstimateRationale string  `json:"estimateRationale,omitempty"`
	NormRisk          string  `json:"normRisk,omitempty"`
	// EstimateDetails — структурированное обоснование: декомпозиция, факторы,
	// допущения, AI-часть, уверенность (wbs_estimate_details.go).
	EstimateDetails *EstimateDetails `json:"estimateDetails,omitempty"`
	// Track — трек задачи (wbs_tracks.go): "" — полная разработка, "ai" —
	// AI-разработка; у треков свои наборы задач под общими историями.
	Track string `json:"track,omitempty"`
	// ArchRefs — id элементов архитектуры (контейнеры, таблицы, пути API,
	// внешние системы), которые задача создаёт или меняет (ADR-040).
	ArchRefs []string `json:"archRefs,omitempty" jsonschema:"id элементов архитектуры из задания (контейнеры, таблицы, пути API, внешние системы), которые задача создаёт или меняет"`
	// DS-задача из документов ML Delivery (ml_delivery_tasks.go): MLRef — раздел документа-источника,
	// MLHash — хеш полей на момент создания (видно ручные правки), MLBasis — approved|draft:
	// на утверждённых или непроверенных документах основана задача, MLTwin — id полной задачи у её AI-двойника.
	MLRef   string `json:"mlRef,omitempty"`
	MLHash  string `json:"mlHash,omitempty"`
	MLBasis string `json:"mlBasis,omitempty"`
	MLTwin  string `json:"mlTwin,omitempty"`
	// GenHash — хеш правимых человеком полей на момент генерации (taskContentHash): расхождение с
	// текущими полями значит, что задачу правили вручную, и перегенерация её не трогает.
	GenHash string `json:"genHash,omitempty"`
}

type TechMappingItem struct {
	Tech    string       `json:"tech"`
	Action  string       `json:"action"`
	NewNorm *db.NormTask `json:"newNorm,omitempty"`
}

// PrdSource — откуда пришёл PRD проекта: файл или документ Сирин (SalesWiki,
// ADR-035) с зафиксированной ревизией.
type PrdSource struct {
	FileName   string    `json:"fileName,omitempty"`
	UploadedAt time.Time `json:"uploadedAt"`
	System     string    `json:"system,omitempty"` // "sirin"
	DocumentID string    `json:"documentId,omitempty"`
	Title      string    `json:"title,omitempty"`
	URL        string    `json:"url,omitempty"`
	Revision   int       `json:"revision,omitempty"`
	RevisionID string    `json:"revisionId,omitempty"`
	DocUpdated time.Time `json:"docUpdatedAt,omitempty"`
}
