package api

import "time"

const (
	MaxRequirementsLength = 100000

	AnalyzeTimeout   = 1200 * time.Second
	C4Timeout        = 300 * time.Second
	ReAnalyzeTimeout = 600 * time.Second
	NormsQueryTimeout = 30 * time.Second
	NormsHTTPTimeout  = 15 * time.Second

	DefaultTemperature    = 0.3
	VibecodingCoefficient = 0.125

	DefaultMaxTokens = 16384

	healthCheckTimeout = 5 * time.Second
)
