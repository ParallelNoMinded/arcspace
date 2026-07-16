package ai

import "time"

const (
	DefaultMaxTokens    = 4096
	HTTPClientTimeout   = 120 * time.Second
	MaxToolCallRounds   = 3
	TimeoutPerProvider  = 120

	HealthCheckQuickTimeout = 10 * time.Second
	HealthCheckSlowTimeout  = 30 * time.Second
	HealthCheckMaxTokens    = 10
	HealthCheckTemperature  = 0.1
)

// SlowHealthProviders are providers that need extra time for health checks.
var SlowHealthProviders = map[string]bool{
	"ollama": true,
	"fcc":    true,
	"nvidia": true,
}
