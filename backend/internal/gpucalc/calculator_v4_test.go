package gpucalc

import (
	"strings"
	"testing"
)

// gemma31B — Gemma-подобная модель: 60 слоёв, из них 10 full-attention,
// окно SWA 1024 (живой случай google/gemma-*: окно в 50 из 60 слоёв).
func gemma31B() LLMModel {
	return LLMModel{
		ID: "g", Name: "gemma-31b-it", Params: 31300000000,
		Layers: 60, KVHeads: 16, HeadDim: 256,
		DefaultRPS: 5, DefaultCtxLen: 8192,
		SlidingWindow: 1024, FullAttnLayers: 10,
	}
}

// gemmaNaive — та же модель БЕЗ учёта sliding window (как считал v3).
func gemmaNaive() LLMModel {
	m := gemma31B()
	m.SlidingWindow = 0
	m.FullAttnLayers = 0
	return m
}

// TestSlidingWindowKVFraction — оконная формула: слой-токены
// 10·8704 + 50·1024 = 138240 против классических 60·8704 = 522240 (в 3.78× меньше).
func TestSlidingWindowKVFraction(t *testing.T) {
	const seq, bpe = 8704.0, 2.0
	swa := kvPerSeqBytes(gemma31B(), seq, bpe)
	naive := kvPerSeqBytes(gemmaNaive(), seq, bpe)
	want := 2.0 * 16 * 256 * (10*8704 + 50*1024) * 2
	if swa != want {
		t.Errorf("kvPerSeqBytes SWA = %v, want %v", swa, want)
	}
	ratio := naive / swa
	if ratio < 3.5 || ratio > 4.0 {
		t.Errorf("выигрыш SWA = %.2f×, ожидался ≈3.78×", ratio)
	}
}

// TestGemmaSWAFix28GPUs — приёмочный тест регресса пользователя (28× A100,
// latency 31.8 c при KV без SWA). С оконной формулой maxBatch ≥ 3× наивного,
// ёмкость покрывает 5 RPS. v5: guardrail 20 c профиля throughput удерживает
// латентность в пределах, а оптимизатор берёт минимальную латентность при
// минимуме GPU — warning о высокой latency больше не гарантирован.
func TestGemmaSWAFix28GPUs(t *testing.T) {
	req := CalculateRequest{TargetRPS: 5, ContextLen: 8192, OutputTokens: 512, Quant: 16, Mode: "throughput"}
	swa := CalculateSizing(req, []LLMModel{gemma31B()}, testGPUs())[0]
	naive := CalculateSizing(req, []LLMModel{gemmaNaive()}, testGPUs())[0]

	// Capacity ratio must use the same TP; the optimizer may choose different TP.
	weights := float64(gemma31B().Params) * 2 / GiB
	swaMax := maxBatchForVRAM(testGPUs()[0], 2, 1, weights, weights*overheadRatio, kvPerSeqBytes(gemma31B(), 8704, 2)/GiB)
	naiveMax := maxBatchForVRAM(testGPUs()[0], 2, 1, weights, weights*overheadRatio, kvPerSeqBytes(gemmaNaive(), 8704, 2)/GiB)
	if swaMax < naiveMax*3 {
		t.Errorf("SWA maxBatch = %d, naive = %d at TP=2", swaMax, naiveMax)
	}
	if swa.TotalGPUs >= naive.TotalGPUs {
		t.Errorf("SWA TotalGPUs = %d должен быть меньше наивного %d", swa.TotalGPUs, naive.TotalGPUs)
	}
	if swa.TotalGPUs > 14 {
		t.Errorf("TotalGPUs = %d, want <= 14 (регресс 28 GPU)", swa.TotalGPUs)
	}
	if swa.RPSCapacity < 5 {
		t.Errorf("RPSCapacity = %v, want >= 5", swa.RPSCapacity)
	}
	if swa.VRAMUtilizationPct > 92 {
		t.Errorf("VRAMUtilizationPct = %v, want <= 92 (margin 90%%)", swa.VRAMUtilizationPct)
	}
	// Guardrail профиля throughput: латентность не должна выходить за 20 c.
	if swa.AvgLatencySec > 20 {
		t.Errorf("AvgLatencySec = %v, want <= 20 (guardrail профиля)", swa.AvgLatencySec)
	}
}

// TestMoEActiveParamsTTFT - MoE TTFT (active params) and MoE decode traffic
// are compared at the SAME fixed topology (TP=2, batch=8), not across
// differently optimized clusters. Fixture needs full MoE fields (like a
// catalog row after HF-import), otherwise MoE decode path stays dormant.
func TestMoEActiveParamsTTFT(t *testing.T) {
	moe := LLMModel{ID: "m", Name: "qwen3-a3b", Params: 30000000000, ActiveParams: 3300000000,
		Layers: 48, KVHeads: 4, HeadDim: 128, DefaultRPS: 5, DefaultCtxLen: 8192,
		NumExperts: 256, ExpertsPerTok: 8, SharedParams: 6000000000}
	dense := moe
	dense.ActiveParams, dense.NumExperts, dense.ExpertsPerTok, dense.SharedParams = 0, 0, 0, 0

	const tp, batch = 2, 8
	ttftMoe := calcPrefillTime(float64(moe.ActiveParams), 8192, tp, 1, testGPUs()[0].TFlopsFP16)
	ttftDense := calcPrefillTime(float64(dense.Params), 8192, tp, 1, testGPUs()[0].TFlopsFP16)
	if ttftMoe >= ttftDense/5 {
		t.Errorf("TTFT MoE %v must be < dense/5 %v", ttftMoe, ttftDense)
	}

	smMoe := sizeModelCandidate(moe, testGPUs()[0], 16, 16, 5, 8192, 512, tp, 1, batch)
	smDense := sizeModelCandidate(dense, testGPUs()[0], 16, 16, 5, 8192, 512, tp, 1, batch)
	if smMoe.tpotSec >= smDense.tpotSec {
		t.Errorf("TPOT MoE %v must be < dense %v at TP=%d/B=%d", smMoe.tpotSec, smDense.tpotSec, tp, batch)
	}
	if smMoe.vramPerGPU != smDense.vramPerGPU {
		t.Errorf("VRAM MoE %v must equal dense %v at same topology (full weights)", smMoe.vramPerGPU, smDense.vramPerGPU)
	}
}

// TestMLAKvPerSeqBytes — MLA (DeepSeek): латент 576 эл./токен/слой, без ×2:
// 61·576·8704·2 байта ≈ 0.57 ГиБ; классическая формула завышает ~57×.
func TestMLAKvPerSeqBytes(t *testing.T) {
	m := LLMModel{Layers: 61, KVHeads: 128, HeadDim: 128, MlaKvPerToken: 576}
	got := kvPerSeqBytes(m, 8704, 2.0)
	want := 61.0 * 576 * 8704 * 2
	if got != want {
		t.Errorf("MLA kvPerSeq = %v, want %v", got, want)
	}
	classic := 2.0 * 61 * 128 * 128 * 8704 * 2
	if classic/got < 50 {
		t.Errorf("MLA выигрыш = %.0f×, ожидался ~57×", classic/got)
	}
}

// TestTPEfficiencyTable — tpEff падает с ростом TP (NCCL all-reduce).
func TestTPEfficiencyTable(t *testing.T) {
	if tpEff(1) != 1.0 || tpEff(2) != 0.92 || tpEff(4) != 0.85 || tpEff(8) != 0.78 {
		t.Errorf("таблица tpEff изменилась: %v", tpEfficiency)
	}
	if !(tpEff(8) < tpEff(4) && tpEff(4) < tpEff(2) && tpEff(2) < tpEff(1)) {
		t.Error("tpEff должен монотонно падать с ростом TP")
	}
	if eff := 4 * 312 * tpEff(4); eff >= 4*312 {
		t.Error("tpEff(4) должен понижать эффективную производительность")
	}
}

// TestBudgetStrategyAndAlternatives — при бюджете меньше потребного:
// конфигурация урезана, разрыв RPS честный, стратегия непустая,
// альтернативы квантования предлагаются (INT4 < FP8 < FP16 по GPU).
func TestBudgetStrategyAndAlternatives(t *testing.T) {
	req := CalculateRequest{TargetRPS: 5, ContextLen: 8192, OutputTokens: 512, Quant: 16, Mode: "throughput", MaxGPUs: 6}
	r := CalculateSizing(req, []LLMModel{qwen2532B()}, testGPUs())[0]

	if r.TotalGPUs > 6 {
		t.Errorf("TotalGPUs = %d, бюджет 6 превышен", r.TotalGPUs)
	}
	if r.RPSCapacity >= 5 {
		t.Errorf("RPSCapacity = %v — урезанный бюджет не должен покрывать 5 RPS", r.RPSCapacity)
	}
	joined := strings.Join(r.Warnings, " ")
	if !strings.Contains(joined, "бюджет") {
		t.Errorf("нет warning о бюджете: %v", r.Warnings)
	}
	if len(r.DeploymentStrategy) == 0 {
		t.Error("стратегия внедрения пуста")
	}
	if r.GpusPerRps <= 0 {
		t.Errorf("GpusPerRps = %v, want > 0", r.GpusPerRps)
	}
	if len(r.QuantAlternatives) != 2 {
		t.Fatalf("альтернатив квантования = %d, want 2 (FP8 и INT4)", len(r.QuantAlternatives))
	}
	fp8, int4 := r.QuantAlternatives[0], r.QuantAlternatives[1]
	if fp8.Quant != 8 || int4.Quant != 4 {
		t.Errorf("квантования альтернатив = %d/%d, want 8/4", fp8.Quant, int4.Quant)
	}
	// v5: сравнение по GPU некорректно, когда FP16 не покрывает RPS в бюджете —
	// каждый квант оптимизируется сам. Честные инварианты: альтернативы с
	// меньшей битностью покрывают 5 RPS в бюджете, и INT4 требует меньше GPU,
	// чем FP8 (обе — «встречающие» конфигурации).
	if int4.TotalGPUs >= fp8.TotalGPUs {
		t.Errorf("ожидалось INT4 < FP8 по GPU среди покрывающих RPS: %d/%d", int4.TotalGPUs, fp8.TotalGPUs)
	}
	if int4.RPSCapacity < 5 || fp8.RPSCapacity < 5 {
		t.Errorf("FP8/INT4 должны покрывать 5 RPS в бюджете 6: %.2f/%.2f", fp8.RPSCapacity, int4.RPSCapacity)
	}
	for _, a := range r.QuantAlternatives {
		if a.TotalGPUs <= 0 || a.AvgLatencySec <= 0 || a.RPSCapacity <= 0 {
			t.Errorf("альтернатива quant=%d некорректна: %+v", a.Quant, a)
		}
		if !a.FitsBudget {
			t.Errorf("альтернатива quant=%d (%d GPU) должна влезать в бюджет 6", a.Quant, a.TotalGPUs)
		}
	}
}

// TestStrategyWithoutBudget — без бюджета стратегия всё равно строится
// и завершается итоговой конфигурацией под целевой RPS.
func TestStrategyWithoutBudget(t *testing.T) {
	req := CalculateRequest{TargetRPS: 5, ContextLen: 8192, OutputTokens: 512, Quant: 16, Mode: "throughput"}
	r := CalculateSizing(req, []LLMModel{qwen2532B()}, testGPUs())[0]
	if len(r.DeploymentStrategy) == 0 {
		t.Fatal("стратегия пуста без бюджета")
	}
	last := r.DeploymentStrategy[len(r.DeploymentStrategy)-1]
	if !strings.Contains(last, "Итог") {
		t.Errorf("последняя строка стратегии должна быть итогом: %q", last)
	}
	if r.RPSCapacity < 5 {
		t.Errorf("RPSCapacity = %v, want >= 5", r.RPSCapacity)
	}
	if r.GpusPerRps <= 0 {
		t.Errorf("GpusPerRps = %v, want > 0", r.GpusPerRps)
	}
}
