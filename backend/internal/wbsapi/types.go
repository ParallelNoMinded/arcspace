// Package wbsapi — доменные типы и чистые функции WBS (структура работ):
// фазы, эпики, истории, задачи, риски, роли и оценки.
//
// Пакет не знает об HTTP-адаптерах и БД: сюда переезжает доменная часть
// internal/api (ADR-068, MR-4).
package wbsapi

// --- Flat WBS Types (stored in saved_projects.result.wbs*) ---

// Phase — фаза проекта.
type Phase struct {
	ID          string `json:"id"`
	ProjectID   string `json:"projectId"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	StartDate   string `json:"startDate,omitempty"`
	EndDate     string `json:"endDate,omitempty"`
	OrderIndex  int    `json:"orderIndex"`
}

// Epic — эпик фазы.
type Epic struct {
	ID            string `json:"id"`
	PhaseID       string `json:"phaseId"`
	Name          string `json:"name"`
	Description   string `json:"description,omitempty"`
	BusinessValue string `json:"businessValue,omitempty"`
	Assumptions   string `json:"assumptions,omitempty"`
	OrderIndex    int    `json:"orderIndex"`
}

// Risk — риск узла WBS (модель Доли: множитель стоимости на фазе/эпике/истории/задаче).
type Risk struct {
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

// Story — история эпика.
type Story struct {
	ID                 string `json:"id"`
	EpicID             string `json:"epicId"`
	Name               string `json:"name"`
	Description        string `json:"description,omitempty"`
	AcceptanceCriteria string `json:"acceptanceCriteria,omitempty"`
	Constraints        string `json:"constraints,omitempty"`
	ComplexityLabel    string `json:"complexityLabel,omitempty"`
	OrderIndex         int    `json:"orderIndex"`
}

// Task — задача истории.
type Task struct {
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
	// Оценка по нормированию: EstimatedHours — полная разработка, AIHours —
	// разработка через вайбкодинг, NormScale — применённый коэффициент
	// норматива, EstimateRationale — обоснование оценки, NormRisk —
	// "pending" (нет норматива, ждёт решения) | "confirmed" | "".
	AIHours           float64 `json:"aiHours,omitempty"`
	NormScale         float64 `json:"normScale,omitempty"`
	EstimateRationale string  `json:"estimateRationale,omitempty"`
	NormRisk          string  `json:"normRisk,omitempty"`
	// EstimateDetails — структурированное обоснование: декомпозиция, факторы,
	// допущения, AI-часть, уверенность.
	EstimateDetails *EstimateDetails `json:"estimateDetails,omitempty"`
	// Track — трек задачи: "" — полная разработка, "ai" — AI-разработка;
	// у треков свои наборы задач под общими историями.
	Track string `json:"track,omitempty"`
	// ArchRefs — id элементов архитектуры (контейнеры, таблицы, пути API,
	// внешние системы), которые задача создаёт или меняет (ADR-040).
	ArchRefs []string `json:"archRefs,omitempty" jsonschema:"id элементов архитектуры из задания (контейнеры, таблицы, пути API, внешние системы), которые задача создаёт или меняет"`
	// DS-задача из документов ML Delivery: MLRef — раздел документа-источника,
	// MLHash — хеш полей на момент создания (видно ручные правки), MLBasis —
	// approved|draft, MLTwin — id полной задачи у её AI-двойника.
	MLRef   string `json:"mlRef,omitempty"`
	MLHash  string `json:"mlHash,omitempty"`
	MLBasis string `json:"mlBasis,omitempty"`
	MLTwin  string `json:"mlTwin,omitempty"`
	// GenHash — хеш правимых человеком полей на момент генерации: расхождение с
	// текущими полями значит, что задачу правили вручную, и перегенерация её не трогает.
	GenHash string `json:"genHash,omitempty"`
}

// EstimateItem — одна работа в декомпозиции полной оценки.
type EstimateItem struct {
	Work  string  `json:"work"`
	Hours float64 `json:"hours"`
}

// EstimateDetails — подробное обоснование оценки задачи.
type EstimateDetails struct {
	Breakdown   []EstimateItem `json:"breakdown,omitempty"`
	Drivers     []string       `json:"drivers,omitempty"`
	Assumptions string         `json:"assumptions,omitempty"`
	AIRationale string         `json:"aiRationale,omitempty"`
	// Confidence — "high" | "medium" | "low".
	Confidence string `json:"confidence,omitempty"`
	// BreakdownAdjusted — разбивка модели не сходилась с итоговыми часами и была
	// пропорционально приведена к ним (часы задачи считает норматив, не модель).
	BreakdownAdjusted bool `json:"breakdownAdjusted,omitempty"`
}
