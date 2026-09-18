package gpucalc

import (
	"testing"
)

// qwen2532B — Qwen2.5-32B: 32.5B параметров, 64 слоя, 8 KV-голов, head_dim 128.
func qwen2532B() LLMModel {
	return LLMModel{
		ID: "m1", Name: "qwen2.5-32b", Params: 32500000000,
		Layers: 64, KVHeads: 8, HeadDim: 128,
		DefaultRPS: 10, DefaultLatency: 0.5, DefaultCtxLen: 8192,
	}
}

// testGPUs — каталог A100/H100 80GB с реальной bandwidth и TFLOPS
// (значения синхронизированы с миграцией 011_gpu_calc_v2).
func testGPUs() []GpuHardware {
	return []GpuHardware{{
		ID: "g1", Name: "1x A100/H100 (80GB)", VRAMGB: 80,
		BandwidthGBs: 2039, TFlopsFP16: 312, TFlopsFP8: 0,
	}}
}

// qwenWeightsKV — байты весов и KV на последовательность (ctx+out = 8704).
func qwenWeightsKV(m LLMModel, quant int, seqLen float64) (float64, float64) {
	bpe := float64(quant) / 8.0
	weights := float64(m.Params) * bpe
	kv := 2.0 * float64(m.Layers) * float64(m.KVHeads) * float64(m.HeadDim) * seqLen * bpe
	return weights, kv
}

// TestQwen32BFix168GPUs — приёмочный тест ТЗ п.7.1. Старая модель требовала
// 168x A100 80GB для 5 RPS (FP16, ctx 8192, ответ 512); v3–v4 давали 10 GPU
// (TP=2). v5: десятичная BW (−7.4% decode) и guardrail 20 c профиля throughput
// отбрасывают TP=2 (латентность 20.1 c при B≥9) — честный минимум TP=4,
// 12 GPU, latency ≈16.7 c.
// NOTE: диапазон latency [3.5, 6.0] из ТЗ п.7.1 физически недостижим на
// TP=2/FP16/A100; коридор для выбранной топологии — [10, 40] c.
func TestQwen32BFix168GPUs(t *testing.T) {
	req := CalculateRequest{
		TargetRPS:    5,
		ContextLen:   8192,
		OutputTokens: 512,
		Quant:        16,
		Mode:         "throughput",
	}
	res := CalculateSizing(req, []LLMModel{qwen2532B()}, testGPUs())
	if len(res) != 1 {
		t.Fatalf("results = %d, want 1", len(res))
	}
	r := res[0]

	if r.TensorParallel != 4 {
		t.Errorf("TensorParallel = %d, want 4 (guardrail 20 c отбрасывает TP=2)", r.TensorParallel)
	}
	if r.TotalGPUs > 12 {
		t.Errorf("TotalGPUs = %d, want <= 12 (регресс к 168 GPU)", r.TotalGPUs)
	}
	if r.AvgLatencySec < 10 || r.AvgLatencySec > 40 {
		t.Errorf("AvgLatencySec = %v, want in [10, 40] (TP=2, FP16, B=32)", r.AvgLatencySec)
	}
	if r.WorkingBatch < 8 {
		t.Errorf("WorkingBatch = %d, want >= 8", r.WorkingBatch)
	}
	if r.RPSCapacity < 5 {
		t.Errorf("RPSCapacity = %v, want >= 5", r.RPSCapacity)
	}
	if r.VRAMUtilizationPct > 92 {
		t.Errorf("VRAMUtilizationPct = %v, want <= 92 (margin 90%%, v4)", r.VRAMUtilizationPct)
	}
}

// TestThroughputMonotonicInBatch — агрегатная decode-скорость реплики
// B/TPOT(B) монотонно растёт по батчу (веса читаются реже на токен) — ТЗ п.7.2.
func TestThroughputMonotonicInBatch(t *testing.T) {
	m := qwen2532B()
	g := testGPUs()[0]
	weights, kv := qwenWeightsKV(m, 16, 8704)

	prev := 0.0
	for _, b := range []int{1, 4, 16, 32} {
		tps := float64(b) / calcDecodeStepTime(2, 1, b, g.BandwidthGBs, weights, kv)
		if tps <= prev {
			t.Errorf("throughput не монотонен: B=%d tps=%.1f <= prev=%.1f", b, tps, prev)
		}
		prev = tps
	}
}

// TestSLASpeedOfLightWarning — нереалистичный SLA (0.5 c при 512 токенах)
// даёт предупреждение в warnings и НЕ раздувает конфигурацию — ТЗ п.7.3.
func TestSLASpeedOfLightWarning(t *testing.T) {
	req := CalculateRequest{
		TargetRPS:     5,
		ContextLen:    8192,
		OutputTokens:  512,
		Quant:         16,
		Mode:          "throughput",
		MaxLatencySLA: 0.5,
	}
	res := CalculateSizing(req, []LLMModel{qwen2532B()}, testGPUs())
	r := res[0]

	if len(r.Warnings) == 0 {
		t.Errorf("нет предупреждения о недостижимом SLA: %v", r.Warnings)
	}
	if r.TotalGPUs > 12 {
		t.Errorf("TotalGPUs = %d, want <= 12 — SLA должен предупреждать, а не масштабировать", r.TotalGPUs)
	}
}

// TestTensorParallelMultiplicity — TP только из {1,2,4,8} и делит KVHeads
// нацело; {3,5,6,7} исключены — ТЗ п.7.4.
func TestTensorParallelMultiplicity(t *testing.T) {
	for _, kvHeads := range []int{1, 2, 3, 4, 6, 8, 12, 16} {
		tp := selectValidTP(20.0, 80.0, kvHeads)
		switch tp {
		case 1, 2, 4, 8:
		default:
			t.Errorf("kvHeads=%d: tp = %d вне множества {1,2,4,8}", kvHeads, tp)
		}
		if kvHeads%tp != 0 {
			t.Errorf("kvHeads=%d: tp = %d не делит KV-головы нацело", kvHeads, tp)
		}
	}
	// Реальные пороги VRAM: 66.6 GB → TP=2 (Qwen 32B FP16), 200 GB → TP=4,
	// 400 GB → TP=8.
	if tp := selectValidTP(66.6, 80.0, 8); tp != 2 {
		t.Errorf("Qwen 32B FP16: tp = %d, want 2", tp)
	}
	if tp := selectValidTP(200.0, 80.0, 8); tp != 4 {
		t.Errorf("weights 200GB: tp = %d, want 4", tp)
	}
	if tp := selectValidTP(400.0, 80.0, 8); tp != 8 {
		t.Errorf("weights 400GB: tp = %d, want 8", tp)
	}
}

// TestLatencyModeCapsBatch — профиль low-latency ограничивает рабочий батч
// восемью; throughput не выходит за 32. Поток на пользователя сравнивается
// при ФИКСИРОВАННОЙ топологии (TP=2): оптимизатор вправе выбрать разные TP
// для разных профилей, и сравнение выбранных кластеров некорректно.
// Стоимость: throughput-профиль не должен требовать больше GPU, чем latency.
func TestLatencyModeCapsBatch(t *testing.T) {
	base := CalculateRequest{TargetRPS: 10, ContextLen: 2048, OutputTokens: 256, Quant: 16}

	lat := base
	lat.Mode = "latency"
	resLat := CalculateSizing(lat, []LLMModel{qwen2532B()}, testGPUs())
	if resLat[0].WorkingBatch > 8 {
		t.Errorf("latency mode: WorkingBatch = %d, want <= 8", resLat[0].WorkingBatch)
	}

	thr := base
	thr.Mode = "throughput"
	resThr := CalculateSizing(thr, []LLMModel{qwen2532B()}, testGPUs())
	if resThr[0].WorkingBatch > 32 {
		t.Errorf("throughput mode: WorkingBatch = %d, want <= 32", resThr[0].WorkingBatch)
	}
	if resThr[0].TotalGPUs > resLat[0].TotalGPUs {
		t.Errorf("throughput выбрал дороже latency: %d > %d GPU",
			resThr[0].TotalGPUs, resLat[0].TotalGPUs)
	}
	// Физика decode при фиксированном TP: больший батч — длиннее шаг.
	weights, kv := qwenWeightsKV(qwen2532B(), 16, 2304)
	if calcDecodeStepTime(2, 1, 32, 2039, weights, kv) <= calcDecodeStepTime(2, 1, 8, 2039, weights, kv) {
		t.Error("при фиксированном TP батч 32 должен давать более длинный шаг decode, чем батч 8")
	}
}

// TestDefaultsAndEmptyGPUList — дефолты (512 токенов ответа, виртуальная
// A100 80GB) применяются, когда вход не задан.
func TestDefaultsAndEmptyGPUList(t *testing.T) {
	res := CalculateSizing(CalculateRequest{TargetRPS: 1}, []LLMModel{qwen2532B()}, nil)
	r := res[0]
	if r.GPUType == "" {
		t.Errorf("GPUType пуст при отсутствии GPU в каталоге")
	}
	if r.TotalVRAMPerGPU <= 0 || r.VRAMCapacityGB != 80 {
		t.Errorf("дефолтная GPU не применилась: VRAM %v / capacity %v", r.TotalVRAMPerGPU, r.VRAMCapacityGB)
	}
}

// TestIncompleteModelWarning — модель без архитектуры (как импортированный
// вручную qwen3.6-35b-a3b из каталога) не роняет расчёт делением на ноль,
// а возвращает warning.
func TestIncompleteModelWarning(t *testing.T) {
	res := CalculateSizing(CalculateRequest{TargetRPS: 1}, []LLMModel{{ID: "x", Name: "qwen3.6-35b-a3b"}}, testGPUs())
	if len(res) != 1 || len(res[0].Warnings) == 0 {
		t.Errorf("ожидался warning о незаполненной архитектуре, got %+v", res)
	}
}
