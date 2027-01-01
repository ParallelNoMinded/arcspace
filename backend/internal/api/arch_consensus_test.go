package api

import (
	"context"
	"testing"
)

// Консенсус прогонов (ConsensusModel) вынесен в internal/archmodel (B1 MR-14);
// здесь остаётся настройка числа прогонов.

func TestModelConsensusRuns(t *testing.T) {
	t.Setenv("ARCH_MODEL_RUNS", "")
	if modelConsensusRuns(context.Background()) != 1 {
		t.Error("default must be a single run")
	}
	if modelConsensusRuns(WithModelConsensus(context.Background(), 3)) != 3 {
		t.Error("production consensus")
	}
	t.Setenv("ARCH_MODEL_RUNS", "9")
	if modelConsensusRuns(context.Background()) != 5 {
		t.Error("runs are capped")
	}
}
