package gpucalc

import (
	"math"
	"strings"
	"testing"
)

// qwenHybrid27B — гибридная модель уровня Qwen3-Next: 64 слоя, из них 16 с
// полным вниманием и 48 линейных (GatedDeltaNet), sliding_window отсутствует.
// Прежняя формула считала KV по всем 64 слоям (завышение ×4).
func qwenHybrid27B() LLMModel {
	return LLMModel{
		ID: "qwen-hybrid-27b", Name: "qwen3-hybrid-27b",
		Params: 27_000_000_000, Layers: 64, KVHeads: 4, HeadDim: 256,
		FullAttnLayers: 16, DefaultRPS: 5, DefaultCtxLen: 8192,
	}
}

func rtx3090() GpuHardware {
	return GpuHardware{
		ID: "rtx3090", Name: "RTX 3090 (24GB)",
		VRAMGB: 24, BandwidthGBs: 936, TFlopsFP16: 142,
	}
}

// TestAttentionLayerSplit — классификация слоёв: гибрид без окна отдаёт KV только
// full-attention слоям, SWA ограничивает окном, dense использует все слои.
func TestAttentionLayerSplit(t *testing.T) {
	hybrid := qwenHybrid27B()
	if attn, windowed := attentionLayerSplit(hybrid); attn != 16 || windowed != 0 {
		t.Errorf("гибрид: attn=%d windowed=%d, ожидалось 16/0", attn, windowed)
	}
	if !hasHybridLinearAttention(hybrid) {
		t.Error("гибрид не распознан как линейное внимание")
	}

	swa := hybrid
	swa.SlidingWindow = 4096
	if attn, windowed := attentionLayerSplit(swa); attn != 16 || windowed != 48 {
		t.Errorf("SWA: attn=%d windowed=%d, ожидалось 16/48", attn, windowed)
	}
	if hasHybridLinearAttention(swa) {
		t.Error("SWA ошибочно распознан как гибрид с линейными слоями")
	}

	for _, m := range []LLMModel{
		{Layers: 32, SlidingWindow: 4096}, // окно без layer_types
		{Layers: 32, FullAttnLayers: 32},  // layer_types = все full
		{Layers: 32, FullAttnLayers: 0},   // архитектура не заполнена
	} {
		if attn, windowed := attentionLayerSplit(m); attn != 32 || windowed != 0 {
			t.Errorf("dense-фолбэк: attn=%d windowed=%d, ожидалось 32/0", attn, windowed)
		}
	}
}

// TestKVPerSeqBytesHybridVsDense — KV гибрида равен вкладу full-attention слоёв,
// dense-модель того же размера даёт ровно вчетверо больше.
func TestKVPerSeqBytesHybridVsDense(t *testing.T) {
	m := qwenHybrid27B()
	const seq = 2176.0
	const bpe = 2.0

	want := 2.0 * float64(m.KVHeads) * float64(m.HeadDim) * 16.0 * seq * bpe
	if got := kvPerSeqBytes(m, seq, bpe); math.Abs(got-want) > 1 {
		t.Errorf("гибридный KV: got %.0f B, want %.0f B", got, want)
	}

	dense := m
	dense.FullAttnLayers = 0
	if got := kvPerSeqBytes(dense, seq, bpe); math.Abs(got-want*4) > 1 {
		t.Errorf("dense KV: got %.0f B, want %.0f B (вчетверо больше гибрида)", got, want*4)
	}
}

// TestKVPerSeqBytesSWAWindow — оконные слои хранят min(window, seq), полные — всю
// последовательность; регресс прежнего поведения не должен ломаться.
func TestKVPerSeqBytesSWAWindow(t *testing.T) {
	m := qwenHybrid27B()
	m.SlidingWindow = 4096
	perLayer := 2.0 * float64(m.KVHeads) * float64(m.HeadDim) * 2.0

	short := kvPerSeqBytes(m, 1000, 2.0)
	if want := perLayer * (16*1000 + 48*1000); math.Abs(short-want) > 1 {
		t.Errorf("SWA короткий контекст: got %.0f, want %.0f", short, want)
	}
	long := kvPerSeqBytes(m, 10000, 2.0)
	if want := perLayer * (16*10000 + 48*4096); math.Abs(long-want) > 1 {
		t.Errorf("SWA длинный контекст: got %.0f, want %.0f", long, want)
	}
}

// TestKVQuantIndependentOfWeights — KV-квант влияет только на KV-байты:
// INT8-KV вдвое легче, веса при этом считаются по своему кванту.
func TestKVQuantIndependentOfWeights(t *testing.T) {
	m, gpu := qwenHybrid27B(), rtx3090()
	const seq = 2176.0
	if kv8, kv16 := kvPerSeqBytes(m, seq, 1.0), kvPerSeqBytes(m, seq, 2.0); kv8 != kv16/2 {
		t.Errorf("INT8 KV (%v) не вдвое легче FP16 KV (%v)", kv8, kv16)
	}

	fp16KV := sizeModelCandidate(m, gpu, 16, 16, 1, 2048, 128, 4, 1, 1)
	fp8KV := sizeModelCandidate(m, gpu, 16, 8, 1, 2048, 128, 4, 1, 1)
	if fp16KV.tp == 0 || fp8KV.tp == 0 {
		t.Fatal("ожидалась допустимая топология TP=4 на RTX 3090")
	}
	if math.Abs(fp16KV.perGpuWeights-fp8KV.perGpuWeights) > 1e-9 {
		t.Errorf("KV-квант изменил веса: %v против %v", fp16KV.perGpuWeights, fp8KV.perGpuWeights)
	}
	if !(fp8KV.perGpuKV < fp16KV.perGpuKV) {
		t.Errorf("INT8-KV (%v) не легче FP16-KV (%v)", fp8KV.perGpuKV, fp16KV.perGpuKV)
	}
}

// TestHybridPerGpuKVFixedTopology — закреплённая топология (TP=4, batch=1):
// KV на GPU равен вкладу 16 full-attention слоёв, а не 64.
func TestHybridPerGpuKVFixedTopology(t *testing.T) {
	m, gpu := qwenHybrid27B(), rtx3090()
	s := sizeModelCandidate(m, gpu, 16, 16, 1, 2048, 128, 4, 1, 1)
	if s.tp == 0 {
		t.Fatal("TP=4 должен быть допустим для 27B FP16 на 4×24GiB")
	}
	wantKV := 2.0 * 4 * 256 * 16 * (2048 + 128) * 2.0 / GiB / 4
	if math.Abs(s.perGpuKV-wantKV) > 0.01 {
		t.Errorf("KV на GPU: got %.3f GiB, want %.3f GiB", s.perGpuKV, wantKV)
	}
}

// TestHybridIsReportedInWarnings — гибрид без модели рекуррентного состояния
// обязан предупреждать, а не выдавать молчаливое число.
func TestHybridIsReportedInWarnings(t *testing.T) {
	m, gpu := qwenHybrid27B(), rtx3090()
	req := CalculateRequest{
		ModelIDs: []string{m.ID}, GPUHardwareID: gpu.ID, Quant: 16, KVQuant: 16,
		ContextLen: 2048, OutputTokens: 128, TargetRPS: 1, Mode: "latency",
	}
	results := CalculateSizing(req, []LLMModel{m}, []GpuHardware{gpu})
	if len(results) != 1 {
		t.Fatalf("ожидался один результат, получено %d", len(results))
	}
	r := results[0]
	if !r.Feasible {
		t.Fatalf("конфигурация должна быть допустимой: %s", r.Reason)
	}
	if !strings.Contains(strings.Join(r.Warnings, " "), "Гибридное внимание") {
		t.Errorf("нет предупреждения о гибридном внимании: %v", r.Warnings)
	}
	if r.EstimateSource != estimateSourceAnalytical {
		t.Errorf("источник оценки: got %q, want %q", r.EstimateSource, estimateSourceAnalytical)
	}
	if r.KVQuant != 16 {
		t.Errorf("KVQuant результата: got %d, want 16", r.KVQuant)
	}
	if !strings.Contains(strings.Join(r.Limitations, " "), "Рекуррентное состояние") {
		t.Errorf("ограничения не упоминают рекуррентное состояние: %v", r.Limitations)
	}
}

// TestInfeasibleConfigurationReportsReason — недопустимая конфигурация отдаётся
// как Feasible=false с физической причиной, а не как «0 GPU / 0 ms».
func TestInfeasibleConfigurationReportsReason(t *testing.T) {
	huge := LLMModel{
		ID: "huge-500b", Name: "huge-500b",
		Params: 500_000_000_000, Layers: 80, KVHeads: 8, HeadDim: 128,
	}
	gpu := rtx3090()
	req := CalculateRequest{
		ModelIDs: []string{huge.ID}, GPUHardwareID: gpu.ID,
		Quant: 16, KVQuant: 16, ContextLen: 2048, OutputTokens: 128,
		TargetRPS: 1, Mode: "latency",
	}
	results := CalculateSizing(req, []LLMModel{huge}, []GpuHardware{gpu})
	if len(results) != 1 {
		t.Fatalf("ожидался один результат, получено %d", len(results))
	}
	r := results[0]
	if r.Feasible {
		t.Fatal("500B на одной 3090 не может быть допустимой конфигурацией")
	}
	if !strings.Contains(r.Reason, "Не помещается") {
		t.Errorf("причина не описывает физику: %q", r.Reason)
	}
	if r.TotalGPUs != 0 || r.KVCacheGB != 0 {
		t.Errorf("числовые поля должны оставаться нулевыми: GPUs=%d KV=%v", r.TotalGPUs, r.KVCacheGB)
	}
}
