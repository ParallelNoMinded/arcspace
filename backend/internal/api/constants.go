package api

import "time"

const (
	MaxRequirementsLength = 200000

	AnalyzeTimeout   = 1200 * time.Second
	// C4Timeout и ReAnalyzeTimeout должны превышать TimeoutPerProvider (360s),
	// иначе медленный, но рабочий провайдер не успевает ответить.
	C4Timeout        = 480 * time.Second
	ReAnalyzeTimeout = 900 * time.Second
	NormsQueryTimeout = 30 * time.Second
	NormsHTTPTimeout  = 15 * time.Second

	DefaultTemperature    = 0.3
	VibecodingCoefficient = 0.125

	DefaultMaxTokens = 16384

	healthCheckTimeout = 5 * time.Second
)
