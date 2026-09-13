package gpucalc

import (
	"fmt"
	"log/slog"
	"math"
	"slices"
)

// GiB — байт в гибибайте. Bandwidth задаётся в ГБ/с (для оценки ≈ ГиБ/с).
const GiB = 1024.0 * 1024.0 * 1024.0

// Дефолты, когда значения не заданы.
const (
	defaultOutputTokens = 512
	defaultContextLen   = 2048
	defaultBandwidthGBs = 2039.0
	defaultQuant        = 16
	defaultVRAMGB       = 80.0
	defaultTFLOPSFP16   = 312.0

	memEfficiency     = 0.65 // MBU — эффективность vLLM по памяти (decode, memory-bound)
	computeEfficiency = 0.40 // MFU — эффективность Tensor Core (prefill, compute-bound)
	overheadRatio     = 0.10 // VRAM-резерв под CUDA runtime, активации и PagedAttention
)

// CalculateSizing — физическая двухфазная модель LLM-инференса (ТЗ v2).
// Формулы:
//
//	prefill (compute-bound):
//		TTFT = 2·Params·Ctx / (TP·TFLOPS·1e12·MFU)
//	decode (memory-bound), TPOT для батча B:
//		TPOT(B) = (WeightsBytes/TP + KVPerSeqBytes·B/TP) / (BandwidthBytesSec·MBU)
//	полная задержка запроса и ёмкость реплики:
//		Latency(B) = TTFT + OutputTokens·TPOT(B);  RPS_replica = B / Latency(B)
//
// Параметр latency пользователя убран: одновременные запросы — СЛЕДСТВИЕ
// модели (закон Литтла), а не вход: concurrency = ceil(RPS·Latency),
// activeReplicas = ceil(concurrency/B) — простаивающие реплики больше не
// попадают в смету. TP ∈ {1,2,4,8} — степень двойки, делящая число KV-голов
// нацело; B — рабочий батч по профилю оптимизации (latency ≤ 8,
// throughput ≤ 32, default 16), ограниченный maxBatch. Недостающие RPS
// закрываются репликами (Replicas).
func CalculateSizing(req CalculateRequest, models []LLMModel, gpus []GpuHardware) []SizingResult {
	gpusSorted := slices.Clone(gpus)
	slices.SortFunc(gpusSorted, func(a, b GpuHardware) int {
		if a.VRAMGB > b.VRAMGB {
			return -1
		}
		if a.VRAMGB < b.VRAMGB {
			return 1
		}
		return 0
	})

	outputTokens := req.OutputTokens
	if outputTokens <= 0 {
		outputTokens = defaultOutputTokens
	}

	results := make([]SizingResult, 0, len(models))

	for _, m := range models {
		if m.Params <= 0 || m.Layers <= 0 || m.KVHeads <= 0 || m.HeadDim <= 0 {
			results = append(results, SizingResult{
				ModelName: m.Name,
				Warnings:  []string{"У модели не заполнена архитектура (params/layers/kv_heads/head_dim) — расчёт невозможен. Заполните параметры во вкладке «Модели» или через HF Import."},
			})
			continue
		}

		var warnings []string

		targetRPS := req.TargetRPS
		if targetRPS <= 0 {
			targetRPS = m.DefaultRPS
			if targetRPS <= 0 {
				targetRPS = 5.0
			}
		}
		ctxLen := req.ContextLen
		if ctxLen <= 0 {
			ctxLen = m.DefaultCtxLen
			if ctxLen <= 0 {
				ctxLen = defaultContextLen
			}
		}
		quant := req.Quant
		if quant <= 0 {
			quant = defaultQuant
		}
		if quant != 4 && quant != 8 && quant != 16 {
			quant = defaultQuant
		}

		bpe := float64(quant) / 8.0
		weightsBytes := float64(m.Params) * bpe
		weightsGB := weightsBytes / GiB
		overheadGB := weightsGB * overheadRatio

		// KV-кэш растёт до полной длины последовательности (промпт + ответ).
		totalSeqLen := float64(ctxLen + outputTokens)
		kvPerSeqBytes := 2.0 * float64(m.Layers) * float64(m.KVHeads) * float64(m.HeadDim) * totalSeqLen * bpe
		kvPerSeqGB := kvPerSeqBytes / GiB

		gpu := pickGPU(gpusSorted, req.GPUHardwareID)
		bw := gpu.BandwidthGBs
		if bw <= 0 {
			slog.Warn("GPU bandwidth is zero or unset, falling back to default", "gpu", gpu.Name, "fallback", defaultBandwidthGBs)
			bw = defaultBandwidthGBs
		}

		// FP8/INT8 decode использует FP8-ядра, если GPU их имеет.
		tflops := gpu.TFlopsFP16
		if quant <= 8 && gpu.TFlopsFP8 > 0 {
			tflops = gpu.TFlopsFP8
		}
		if tflops <= 0 {
			tflops = defaultTFLOPSFP16
		}

		tp := selectValidTP(weightsGB+overheadGB, gpu.VRAMGB, m.KVHeads)
		maxBatch := maxBatchForVRAM(gpu, tp, weightsGB, overheadGB, kvPerSeqGB)
		if maxBatch < 1 {
			maxBatch = 1
			warnings = append(warnings, "Недостаточно VRAM для безопасного батчинга. Увеличьте квантование или выберите GPU большего объёма.")
		}

		ttftSec := calcPrefillTime(float64(m.Params), float64(ctxLen), tp, tflops)
		tpotMinSec := calcDecodeStepTime(tp, 1, bw, weightsBytes, kvPerSeqBytes)
		minAchievableLatency := ttftSec + (float64(outputTokens) * tpotMinSec)

		// Speed-of-Light Gate: физический предел одного потока.
		if req.MaxLatencySLA > 0 && req.MaxLatencySLA < minAchievableLatency {
			warnings = append(warnings, fmt.Sprintf(
				"Заданный SLA (%.2f с) физически недостижим: генерация 1 запроса требует минимум %.2f с (скорость decode %.1f ток/с). Расчёт выполнен по физическому пределу.",
				req.MaxLatencySLA, minAchievableLatency, 1.0/tpotMinSec,
			))
		}

		workingBatch := selectWorkingBatch(req.Mode, maxBatch)
		tpotSec := calcDecodeStepTime(tp, workingBatch, bw, weightsBytes, kvPerSeqBytes)
		latencySec := ttftSec + (float64(outputTokens) * tpotSec)
		rpsPerReplica := float64(workingBatch) / latencySec
		if rpsPerReplica <= 0 {
			rpsPerReplica = 1
		}

		replicas := int(math.Ceil(targetRPS / rpsPerReplica))
		if replicas < 1 {
			replicas = 1
		}

		// Параллелизм запросов — следствие модели (закон Литтла).
		concurrency := int(math.Ceil(targetRPS * latencySec))
		activeReplicas := int(math.Ceil(float64(concurrency) / float64(workingBatch)))
		if activeReplicas > replicas {
			activeReplicas = replicas
		}
		if activeReplicas < 1 {
			activeReplicas = 1
		}

		actualClusterRPS := float64(activeReplicas) * rpsPerReplica
		tokensPerSecStream := 1.0 / tpotSec
		totalClusterTPS := float64(activeReplicas*workingBatch) / tpotSec

		// VRAM одной GPU реплики: свой кусок весов + KV своего батча + overhead.
		perGpuWeights := weightsGB / float64(tp)
		perGpuOverhead := overheadGB / float64(tp)
		perGpuKV := (kvPerSeqGB * float64(workingBatch)) / float64(tp)
		totalVRAMPerGPU := perGpuWeights + perGpuKV + perGpuOverhead
		vramUtilPct := (totalVRAMPerGPU / gpu.VRAMGB) * 100.0

		vcpu := 4 * tp
		ramGB := int(math.Ceil((weightsGB + overheadGB) * 1.25))

		totalGPUs := tp * replicas
		gpuName := gpu.Name
		if totalGPUs > 1 {
			gpuName = formatMultiGPU(totalGPUs, gpu.Name)
		}

		results = append(results, SizingResult{
			ModelName:          m.Name,
			GPUType:            gpuName,
			TotalGPUs:          totalGPUs,
			Replicas:           replicas,
			TensorParallel:     tp,
			WorkingBatch:       workingBatch,
			MaxBatchByVRAM:     maxBatch,
			TTFTSec:            round3(ttftSec),
			TPOTSec:            round4(tpotSec),
			AvgLatencySec:      round2(latencySec),
			TokensPerSecStream: round1(tokensPerSecStream),
			RPSCapacity:        round2(actualClusterRPS),
			TotalTokensPerSec:  round1(totalClusterTPS),
			WeightsGB:          round2(perGpuWeights),
			KVCacheGB:          round2(perGpuKV),
			OverheadGB:         round2(perGpuOverhead),
			TotalVRAMPerGPU:    round2(totalVRAMPerGPU),
			VRAMCapacityGB:     gpu.VRAMGB,
			VRAMUtilizationPct: round1(vramUtilPct),
			VCPU:               vcpu,
			RAMGB:              ramGB,
			Quant:              quant,
			Warnings:           warnings,
		})
	}

	return results
}

// pickGPU — выбранная пользователем GPU, иначе самая ёмкая из каталога
// (отсортирован по убыванию VRAM), иначе виртуальная A100/H100 80GB.
func pickGPU(gpus []GpuHardware, preferredID string) GpuHardware {
	if preferredID != "" {
		for _, g := range gpus {
			if g.ID == preferredID {
				return g
			}
		}
	}
	if len(gpus) > 0 {
		return gpus[0]
	}
	return GpuHardware{
		ID:           "default",
		Name:         "1x A100/H100 (80GB)",
		VRAMGB:       defaultVRAMGB,
		BandwidthGBs: defaultBandwidthGBs,
		TFlopsFP16:   defaultTFLOPSFP16,
	}
}

// selectValidTP — минимальный тензорный параллелизм из {1,2,4,8}: делит число
// KV-голов нацело (иначе внимание разваливается) и раскладывает веса+overhead
// по 80% VRAM на GPU (10% остаётся KV-кэшу, 10% — резерву модели).
func selectValidTP(weightsTotalGB, gpuVRAM float64, kvHeads int) int {
	for _, tp := range []int{1, 2, 4, 8} {
		if kvHeads%tp != 0 {
			continue
		}
		if (weightsTotalGB / float64(tp)) <= (gpuVRAM * 0.80) {
			return tp
		}
	}
	return 8
}

// selectWorkingBatch — целевой батч по профилю оптимизации, ограниченный VRAM.
func selectWorkingBatch(mode string, maxBatch int) int {
	var target int
	switch mode {
	case "latency":
		target = 8
	case "throughput":
		target = 32
	default:
		target = 16
	}
	if target > maxBatch {
		return maxBatch
	}
	return target
}

// calcPrefillTime — время префилла (compute-bound): 2·Params·Ctx FLOPs на
// кластере TP GPU с эффективностью MFU.
func calcPrefillTime(params, promptTokens float64, tp int, gpuTFlops float64) float64 {
	flops := 2.0 * params * promptTokens
	effectiveTFlops := float64(tp) * gpuTFlops * 1e12 * computeEfficiency
	if effectiveTFlops <= 0 {
		return 0
	}
	return flops / effectiveTFlops
}

// calcDecodeStepTime — время одного шага decode для батча B (memory-bound):
// каждая GPU реплики читает свой кусок весов и свой кусок KV всех B
// последовательностей с эффективной bandwidth (MBU).
func calcDecodeStepTime(tp, batch int, bwGBs, weightsBytes, kvPerSeqBytes float64) float64 {
	readBytesPerGPU := (weightsBytes / float64(tp)) + (kvPerSeqBytes * float64(batch) / float64(tp))
	effectiveBandwidthBytesSec := bwGBs * GiB * memEfficiency
	if effectiveBandwidthBytesSec <= 0 || readBytesPerGPU <= 0 {
		return 0
	}
	return readBytesPerGPU / effectiveBandwidthBytesSec
}

// maxBatchForVRAM — сколько одновременных запросов (B) влезает в VRAM
// реплики из TP GPU: кусок весов+overhead на GPU + KV по kv/TP на запрос.
func maxBatchForVRAM(g GpuHardware, tp int, weightsGB, overheadGB, kvPerSeqGB float64) int {
	usableVRAM := g.VRAMGB - ((weightsGB + overheadGB) / float64(tp))
	if usableVRAM <= 0 || kvPerSeqGB <= 0 {
		return 0
	}
	kvPerGPU := kvPerSeqGB / float64(tp)
	return int(math.Floor(usableVRAM / kvPerGPU))
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func formatMultiGPU(numGPUs int, baseName string) string {
	if len(baseName) > 3 && baseName[:3] == "1x " {
		baseName = baseName[3:]
	}
	return fmt.Sprintf("%dx %s", numGPUs, baseName)
}
