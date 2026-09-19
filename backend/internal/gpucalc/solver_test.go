package gpucalc

import (
	"math"
	"strings"
	"testing"
)

// minimaxM3 — сверхбольшая модель уровня MiniMax-M3: 427B, FP16-веса
// 795 GiB не помещаются в одну ноду 8×A100 (795·1.1/8 = 109 GiB > 72 GiB).
func minimaxM3() LLMModel {
	return LLMModel{
		ID: "minimax-m3", Name: "MiniMax-M3-427B",
		Params: 427_000_000_000, Layers: 48, KVHeads: 8, HeadDim: 128,
		DefaultRPS: 5, DefaultCtxLen: 8192,
	}
}

// ═══════════ DoD-4: graceful auto-remediation вместо нулей ═══════════

// Test_MiniMax_M3_Oversized_AutoRemediation — 427B FP16 при бюджете 8×A100:
// Feasible=false с физической причиной, но солвер прикладывает готовую
// альтернативу FP8, где модель помещается в те же 8 GPU.
func Test_MiniMax_M3_Oversized_AutoRemediation(t *testing.T) {
	req := CalculateRequest{
		TargetRPS: 1, ContextLen: 8192, OutputTokens: 512,
		Quant: 16, KVQuant: 16, Mode: "throughput", MaxGPUs: 8,
	}
	r := CalculateSizing(req, []LLMModel{minimaxM3()}, testGPUs())[0]
	if r.Feasible {
		t.Fatal("427B FP16 в бюджет 8×A100 не помещается — Feasible должен быть false")
	}
	if !strings.Contains(r.Reason, "Не помещается") {
		t.Errorf("причина не описывает физику: %q", r.Reason)
	}
	if r.TotalGPUs != 0 || r.KVCacheGB != 0 {
		t.Errorf("числовые поля должны остаться нулевыми: GPUs=%d KV=%v", r.TotalGPUs, r.KVCacheGB)
	}
	if r.Remediation == nil {
		t.Fatal("ожидался RemediationAdvice для недопустимой конфигурации")
	}
	rem := r.Remediation
	if rem.QuantizationAlternative != "FP8" {
		t.Errorf("квант альтернативы = %q, want FP8", rem.QuantizationAlternative)
	}
	if rem.MinGPUsNeeded != 8 {
		t.Errorf("MinGPUsNeeded = %d, want 8 (FP8: 397 GiB влезают в TP=8)", rem.MinGPUsNeeded)
	}
	if !strings.Contains(rem.SuggestedTopology, "TP=8") {
		t.Errorf("топология без TP: %q", rem.SuggestedTopology)
	}
	foundFP8 := false
	for _, a := range r.QuantAlternatives {
		if a.Quant == 8 && a.FitsBudget && a.TotalGPUs <= 8 {
			foundFP8 = true
		}
	}
	if !foundFP8 {
		t.Errorf("в QuantAlternatives нет реализуемой FP8-альтернативы: %+v", r.QuantAlternatives)
	}
}

// ═══════════ Pipeline Parallelism ═══════════

// Test_PipelineParallel_EnablesOversizedModel — без бюджета солвер включает
// PP: (TP=8, PP=2) раскладывает 795 GiB весов по 54.7 GiB на GPU — модель
// становится допустимой на мультиноде.
func Test_PipelineParallel_EnablesOversizedModel(t *testing.T) {
	req := CalculateRequest{TargetRPS: 1, ContextLen: 8192, OutputTokens: 512, Quant: 16, Mode: "throughput"}
	r := CalculateSizing(req, []LLMModel{minimaxM3()}, testGPUs())[0]
	if !r.Feasible {
		t.Fatalf("PP должен сделать модель допустимой: %s", r.Reason)
	}
	if r.PipelineParallel < 2 {
		t.Errorf("PipelineParallel = %d, want >= 2 (в одной ноде не помещается)", r.PipelineParallel)
	}
	if r.TensorParallel != 8 {
		t.Errorf("TensorParallel = %d, want 8 (PP включается только после TP=8)", r.TensorParallel)
	}
	ppWarning := false
	for _, w := range r.Warnings {
		if strings.Contains(w, "мультинода") {
			ppWarning = true
		}
	}
	if !ppWarning {
		t.Errorf("нет предупреждения о мультиноде: %v", r.Warnings)
	}
}

// ═══════════ Guardrails задержки ═══════════

// Test_LatencyGuardrailCapsBatch — без пользовательского SLA батч не
// раздувается за пределы guardrail профиля: чат (latency) ≤10 c,
// RAG (throughput) ≤20 c.
func Test_LatencyGuardrailCapsBatch(t *testing.T) {
	lat := CalculateSizing(v41Req("latency"), []LLMModel{qwen36A3B}, []GpuHardware{a100GPU})[0]
	if lat.AvgLatencySec > 10.0 {
		t.Errorf("latency-профиль: latency = %.2f c, want <= 10 (guardrail)", lat.AvgLatencySec)
	}
	thr := CalculateSizing(v41Req("throughput"), []LLMModel{qwen36A3B}, []GpuHardware{a100GPU})[0]
	if thr.AvgLatencySec > 20.0 {
		t.Errorf("throughput-профиль: latency = %.2f c, want <= 20 (guardrail)", thr.AvgLatencySec)
	}
	// Пользовательский SLA — мягкий критерий: кап не применяется (0).
	if got := latencyGuardrailSec("throughput", 2.0); got != 0 {
		t.Errorf("latencyGuardrailSec с пользовательским SLA = %.1f, want 0", got)
	}
}

// ═══════════ Константный стейт линейных слоёв ═══════════

// Test_LinearHybridStateIsConstant — рекуррентное состояние линейных слоёв
// добавляет к KV фиксированную добавку (не растёт с контекстом) и масштабируется
// битностью KV.
func Test_LinearHybridStateIsConstant(t *testing.T) {
	const statePerLayer = 32 * 128 * 128 // v_heads·d_v·d_k (GatedDeltaNet)
	m := qwenHybrid27B()
	m.LinearStatePerLayer = statePerLayer
	base := qwenHybrid27B() // LinearStatePerLayer = 0

	const kvBpe = 2.0
	wantState := float64(48*statePerLayer) * kvBpe // 48 линейных слоёв
	for _, seq := range []float64{1000, 8192, 100000} {
		got := kvPerSeqBytes(m, seq, kvBpe) - kvPerSeqBytes(base, seq, kvBpe)
		if math.Abs(got-wantState) > 1 {
			t.Errorf("seq=%.0f: добавка стейта = %.0f B, want %.0f B", seq, got, wantState)
		}
	}
}
