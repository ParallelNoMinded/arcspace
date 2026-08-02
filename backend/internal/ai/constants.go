package ai

import "time"

const (
	DefaultMaxTokens    = 4096
	HTTPClientTimeout   = 1200 * time.Second
	MaxToolCallRounds   = 12
	TimeoutPerProvider  = 900

	HealthCheckQuickTimeout = 15 * time.Second
	HealthCheckSlowTimeout  = 300 * time.Second
	HealthCheckMaxTokens    = 10
	HealthCheckTemperature  = 0.1
)

// SlowHealthProviders are providers that need extra time for health checks.
var SlowHealthProviders = map[string]bool{
	"nvidia": true,
	"ollama": true,
	"fcc":    true,
}
