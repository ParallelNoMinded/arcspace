package gpucalc

import (
	"math"
	"testing"
)

// testModel — llama3-8b-подобная модель: 8B параметров, 32 слоя, 8 KV-голов,
// head_dim 128. При quant=4: веса ≈ 3.73 ГиБ, KV на запрос (ctx 8192) ≈ 0.25 ГиБ.
func testModel() LLMModel {
	return LLMModel{
		ID: "m1", Name: "llama3-8b", Params: 8000000000,
		Layers: 32, KVHeads: 8, HeadDim: 128,
		DefaultRPS: 10, DefaultLatency: 0.5, DefaultCtxLen: 8192,
	}
}

func testGPU() []GpuHardware {
	return []GpuHardware{{ID: "g1", Name: "1x A100/H100 (80GB)", VRAMGB: 80, BandwidthGBs: 2039}}
}

// TestLatencyGrowsConcurrencyNotVRAMLimiter — закон Литтла: рост latency при
// фиксированном RPS растит concurrency (BatchSize), а ограничение по VRAM
// (maxBatch) не меняется; пока батч влезает — реплика одна.
func TestLatencyGrowsConcurrencyNotVRAMLimiter(t *testing.T) {
	req := CalculateRequest{TargetRPS: 10, ContextLen: 8192, Quant: 4, OutputTokens: 512}
	low := CalculateSizing(req, []LLMModel{testModel()}, testGPU())
	req.AvgLatency = 2
	high := CalculateSizing(req, []LLMModel{testModel()}, testGPU())

	if low[0].BatchSize != 5 {
		t.Errorf("latency 0.5: batch = %d, want 5", low[0].BatchSize)
	}
	if high[0].BatchSize != 20 {
		t.Errorf("latency 2: batch = %d, want 20", high[0].BatchSize)
	}
	if low[0].KVPerSeqGB != high[0].KVPerSeqGB {
		t.Errorf("KV на запрос не должен зависеть от latency: %v vs %v", low[0].KVPerSeqGB, high[0].KVPerSeqGB)
	}
	if high[0].Replicas != 1 {
		t.Errorf("latency 2: replicas = %d, want 1 (батч влезает в VRAM)", high[0].Replicas)
	}
	// VRAM одной GPU растёт с батчем (больше одновременных KV) — но в разы
	// слабже, чем в старой модели: веса не дублируются, KV — линейно по батчу.
	if high[0].TotalVRAM <= low[0].TotalVRAM {
		t.Errorf("VRAM при большем concurrency должен быть больше: %v vs %v", high[0].TotalVRAM, low[0].TotalVRAM)
	}
}

// TestVRAMShardingTensorParallel — модель, не влезающая весами в одну GPU
// (175B quant4 ≈ 87.5 ГиБ весов), распределяется тензорным параллелизмом.
func TestVRAMShardingTensorParallel(t *testing.T) {
	m := testModel()
	m.Params = 175000000000
	m.Layers = 80
	req := CalculateRequest{TargetRPS: 1, ContextLen: 8192, Quant: 4, OutputTokens: 512}
	res := CalculateSizing(req, []LLMModel{m}, testGPU())

	if res[0].NumGPUs < 2 {
		t.Errorf("NumGPUs = %d, want >= 2 (веса 87.5 ГиБ > 80 ГиБ VRAM)", res[0].NumGPUs)
	}
	perGpuWeights := math.Round(float64(m.Params)*0.5/GiB/float64(res[0].NumGPUs)*100) / 100
	if res[0].WeightsGB != perGpuWeights {
		t.Errorf("WeightsGB = %v, want per-GPU shard %v", res[0].WeightsGB, perGpuWeights)
	}
	if res[0].TotalVRAM > testGPU()[0].VRAMGB {
		t.Errorf("TotalVRAM %v превышает VRAM одной GPU %v", res[0].TotalVRAM, testGPU()[0].VRAMGB)
	}
}

// TestThroughputSharding — медленная GPU (300 ГБ/с) не отдаёт 10 RPS при
// 512 токенах в ответе даже с большим батчем: N растёт до предела, где
// совокупная bandwidth достаточна.
func TestThroughputSharding(t *testing.T) {
	gpus := []GpuHardware{{ID: "g1", Name: "1x RTX 3060 (12GB)", VRAMGB: 12, BandwidthGBs: 300}}
	m := testModel()
	m.Params = 4000000000 // ~2 ГиБ весов — VRAM хватает, упор в throughput
	req := CalculateRequest{TargetRPS: 10, ContextLen: 8192, Quant: 4, OutputTokens: 512}
	res := CalculateSizing(req, []LLMModel{m}, gpus)

	if res[0].NumGPUs != maxTensorParallel {
		t.Errorf("NumGPUs = %d, want %d (300 ГБ/с не отдают 10 RPS×512 ток)", res[0].NumGPUs, maxTensorParallel)
	}
	// Совокупная ёмкость (реплики × decode-скорость реплики) покрывает targetRPS;
	// если нет — лимит TP исчерпан и нехватка видна напрямую.
	total := res[0].RPSCapacity * float64(res[0].Replicas)
	if total < 10 {
		t.Errorf("RPSCapacity×Replicas = %v, want >= 10", total)
	}
}

// TestReplicasWhenConcurrencyExceedsBatch — большой concurrency при жёстком
// VRAM-лимите масштабируется репликами, а не бесконечным батчем.
func TestReplicasWhenConcurrencyExceedsBatch(t *testing.T) {
	m := testModel()
	m.Params = 70000000000 // ~32.6 ГиБ весов + KV — maxBatch мал
	gpus := []GpuHardware{{ID: "g1", Name: "1x A100 (40GB)", VRAMGB: 40, BandwidthGBs: 1555}}
	req := CalculateRequest{TargetRPS: 10, AvgLatency: 2, ContextLen: 8192, Quant: 4, OutputTokens: 512}
	res := CalculateSizing(req, []LLMModel{m}, gpus)

	if res[0].BatchPerGPU > res[0].MaxBatchByVRAM {
		t.Errorf("BatchPerGPU %d превышает VRAM-лимит %d", res[0].BatchPerGPU, res[0].MaxBatchByVRAM)
	}
	wantReplicas := int(math.Ceil(float64(res[0].BatchSize) / float64(res[0].MaxBatchByVRAM)))
	if res[0].Replicas < wantReplicas {
		t.Errorf("Replicas = %d, want >= ceil(concurrency/maxBatch) = %d", res[0].Replicas, wantReplicas)
	}
}

// TestOutputTokensDefault — не заданное число токенов ответа подставляется
// дефолтом и отражается в результате.
func TestOutputTokensDefault(t *testing.T) {
	res := CalculateSizing(CalculateRequest{TargetRPS: 1}, []LLMModel{testModel()}, testGPU())
	if res[0].OutputTokens != defaultOutputTokens {
		t.Errorf("OutputTokens = %d, want %d", res[0].OutputTokens, defaultOutputTokens)
	}
}

// TestEmptyGPUList — без GPU в каталоге используется виртуальная база.
func TestEmptyGPUList(t *testing.T) {
	res := CalculateSizing(CalculateRequest{TargetRPS: 1}, []LLMModel{testModel()}, nil)
	if res[0].GPUType == "" {
		t.Errorf("GPUType пуст при отсутствии GPU в каталоге")
	}
	if res[0].TotalVRAM <= 0 {
		t.Errorf("TotalVRAM = %v, want > 0", res[0].TotalVRAM)
	}
}