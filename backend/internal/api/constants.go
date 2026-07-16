package api

import "time"

const (
	MaxRequirementsLength = 30000

	AnalyzeTimeout   = 300 * time.Second
	C4Timeout        = 120 * time.Second
	ReAnalyzeTimeout = 90 * time.Second
	NormsQueryTimeout = 30 * time.Second
	NormsHTTPTimeout  = 15 * time.Second

	DefaultTemperature    = 0.3
	VibecodingCoefficient = 0.125

	DefaultMaxTokens = 4000
)
