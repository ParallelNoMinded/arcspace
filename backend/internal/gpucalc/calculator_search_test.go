package gpucalc

import "testing"

// Synthetic dense model, not an identification of the user's model:
// FP16 weights = 51.75 GiB; KV = 2.125 GiB at 8192+512 tokens.
func sizingSearchModel() LLMModel {
	return LLMModel{ID: "search-regression", Name: "synthetic-51.75GiB",
		Params: 27783069696, Layers: 64, KVHeads: 8, HeadDim: 128,
		DefaultRPS: 5, DefaultCtxLen: 8192}
}

// TestSearchAvoids21SingleGPUReplicas — регресс: старая модель требовала
// 21x A100 (первый влезший TP=1); v4.2 нашла 10 GPU. v5: десятичная BW
// (×10⁹ вместо ×1024³, −7.4% decode) и guardrail 20 c профиля throughput —
// честный минимум стал 12 GPU (TP=4, B=22), ёмкость по-прежнему ≥5 RPS.
func TestSearchAvoids21SingleGPUReplicas(t *testing.T) {
	r := CalculateSizing(v41Req("throughput"), []LLMModel{sizingSearchModel()}, testGPUs())[0]
	t.Logf("TP=%d batch=%d replicas=%d GPUs=%d latency=%.2f RPS=%.2f", r.TensorParallel, r.WorkingBatch, r.Replicas, r.TotalGPUs, r.AvgLatencySec, r.RPSCapacity)
	if r.TotalGPUs > 12 || r.RPSCapacity < 5 {
		t.Fatalf("missed a <=12 GPU configuration covering 5 RPS: %+v", r)
	}
}

func TestSearchBudgetEight(t *testing.T) {
	req := v41Req("throughput")
	req.MaxGPUs = 8
	r := CalculateSizing(req, []LLMModel{sizingSearchModel()}, testGPUs())[0]
	t.Logf("budget=8: TP=%d batch=%d GPUs=%d RPS=%.2f", r.TensorParallel, r.WorkingBatch, r.TotalGPUs, r.RPSCapacity)
	// v5: при бюджете 8 лучший вариант (TP=4, 2 реплики) покрывает 4.08 из
	// 5 RPS (было 4.72 на двоичной BW) — разрыв честно показывается.
	if r.TotalGPUs > 8 || r.RPSCapacity < 4.0 || r.RPSCapacity >= 5 {
		t.Fatalf("must select better topology within budget and report shortfall: %+v", r)
	}
}
