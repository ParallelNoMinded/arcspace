package api

import "time"

const (
	MaxRequirementsLength = 200000

	AnalyzeTimeout   = 1800 * time.Second
	C4Timeout        = 900 * time.Second
	ReAnalyzeTimeout = 1200 * time.Second
	GenerateTasksTimeout = 1800 * time.Second
	NormsQueryTimeout = 30 * time.Second
	NormsHTTPTimeout  = 15 * time.Second

	DefaultTemperature = 0.3
	// GenerationTemperature — генерация схем, WBS и задач: жадное декодирование
	// ради повторяемости (ADR-040); уходит провайдеру с ai.Deterministic.
	GenerationTemperature = 0
	VibecodingCoefficient = 0.125

	DefaultMaxTokens = 16384

	healthCheckTimeout = 5 * time.Second
)
