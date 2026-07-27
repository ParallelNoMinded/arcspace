package db

type ScalingCoefficient struct {
	ID          string  `json:"id,omitempty"`
	TaskID      string  `json:"taskId,omitempty"`
	Multiplier  float64 `json:"multiplier"`
	Description string  `json:"description"`
	SortOrder   int     `json:"sortOrder"`
}

type NormTask struct {
	ID                  string               `json:"id,omitempty"`
	Title               string               `json:"title"`
	Category            string               `json:"category"`
	CategoryID          string               `json:"categoryId,omitempty"`
	DifficultyLevel     string               `json:"difficultyLevel"`
	DifficultyLevelID   string               `json:"difficultyLevelId,omitempty"`
	BaseHours           float64              `json:"baseHours"`
	VibecodingHours     float64              `json:"vibecodingHours"`
	DOR                 string               `json:"dor"`
	DOD                 string               `json:"dod"`
	RisksBlockers       string               `json:"risksBlockers"`
	ScaleDescription    string               `json:"scaleDescription"`
	SupportHoursMonthly float64              `json:"supportHoursMonthly"`
	SheetName           string               `json:"sheetName"`
	DODItems            []string             `json:"dodItems"`
	DORItems            []string             `json:"dorItems"`
	ScalingCoefficients []ScalingCoefficient `json:"scalingCoefficients,omitempty"`
}
