package api

import dbLib "arcspace/backend/internal/db"

type HealthResp struct{ Status, Mode string }
type RenderReq struct{ Code string }
type RenderResp struct{ SVG, Error string }

type AnalyzeReq struct {
	Requirements string `json:"requirements"`
	Stream       bool   `json:"stream,omitempty"`
}

type ReAnalyzeReq struct {
	Requirements string            `json:"requirements"`
	TechMappings []TechMappingItem `json:"techMappings"`
}

type DiagramReq struct {
	Requirements string `json:"requirements"`
	Context      string `json:"context,omitempty"`
}

// --- C4 Diagram ---

type C4Diagram struct {
	D2Code  string `json:"d2Code"`
	Summary string `json:"summary"`
}

// --- Risk ---

type RiskItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Source      string `json:"source"`
	Status      string `json:"status"`
	Resolution  string `json:"resolution,omitempty"`
	ResolvedTo  string `json:"resolvedTo,omitempty"`
}

// --- Slide ---

type Slide struct {
	Title  string   `json:"title"`
	Points []string `json:"points"`
}

// --- Epics & Stories ---

type EpicItem struct {
	ID                 string   `json:"id"`
	Title              string   `json:"title"`
	Description        string   `json:"description"`
	AcceptanceCriteria []string `json:"acceptanceCriteria"`
	Priority           string   `json:"priority"`
}

type StoryItem struct {
	ID          string   `json:"id"`
	EpicID      string   `json:"epicId"`
	Role        string   `json:"role"`
	Goal        string   `json:"goal"`
	Benefit     string   `json:"benefit"`
	TechMapping []string `json:"techMapping"`
}

type TaskItem struct {
	Title      string   `json:"title"`
	Category   string   `json:"category"`
	Difficulty string   `json:"difficulty"`
	BaseHours  int      `json:"baseHours"`
	Normative  string   `json:"normative,omitempty"`
	StoryID    string   `json:"storyId,omitempty"`
	EpicID     string   `json:"epicId,omitempty"`
	DOR        []string `json:"dor"`
	DOD        []string `json:"dod"`
}

// --- Analysis Response ---

type AnalysisResponse struct {
	Thoughts           []string         `json:"thoughts"`
	D2Code             string           `json:"d2Code"`
	AnalysisSummary    string           `json:"analysisSummary"`
	PresentationSlides []Slide          `json:"presentationSlides"`
	Risks              []RiskItem       `json:"risks"`
	UnrecognizedTech   []string         `json:"unrecognizedTech"`
	MatchedTasks       []dbLib.NormTask `json:"matchedTasks,omitempty"`
	RecipeSteps        []string         `json:"recipeSteps,omitempty"`
	BDDScenario        string           `json:"bddScenario,omitempty"`

	// C4 диаграммы
	C1Context    *C4Diagram `json:"c1Context,omitempty"`
	C2Containers *C4Diagram `json:"c2Containers,omitempty"`

	// Декомпозиция
	Epics       []EpicItem  `json:"epics,omitempty"`
	UserStories []StoryItem `json:"userStories,omitempty"`
	Tasks       []TaskItem  `json:"tasks,omitempty"`
}

// --- Tech Mapping ---

type TechMappingItem struct {
	Tech    string         `json:"tech"`
	Action  string         `json:"action"`
	NewNorm *dbLib.NormTask `json:"newNorm,omitempty"`
}
