package gpucalc

import (
	"fmt"
	"math"
	"slices"
)

// GiB — байт в гибибайте. Bandwidth задаётся в ГБ/с (для оценки ≈ ГиБ/с).
const GiB = 1024.0 * 1024.0 * 1024.0

// Дефолты, когда значения не заданы.
const (
	defaultOutputTokens = 512
	defaultBandwidthGBs = 1000.0
	defaultQuant        = 4
	defaultVRAMGB       = 80.0
	defaultTPSGPU       = 2039.0 // A100/H100 80GB
	maxTensorParallel   = 8      // максимум GPU в реплике (тензорный параллелизм)
)

// CalculateSizing — двухкритериальная модель (ТЗ п.3): учитывает И VRAM
// (веса + KV-кэш), И пропускную способность памяти GPU (decode-скорость,
// memory-bound). Формулы:
//
//	kvPerSeqGB        = 2·L·H_kv·D_head·ctx·bytesPerElem   — KV-кэш ОДНОГО запроса
//	concurrency       = ceil(RPS·latency)                  — закон Литтла
//	maxBatch(N)       = floor((VRAM − (w+ov)/N) / (kv/N))  — VRAM-лимит батча реплики
//	tokensPerSec(N,B) = BW / (w/(N·B) + kv/N)              — decode-скорость реплики
//	rpsCapacity       = tokensPerSec / outputTokens
//
// N — GPU в реплике (тензорный параллелизм: веса и KV делятся между GPU),
// B — батч реплики, replicas — число реплик (растёт, когда concurrency не
// влезает в maxBatch). ВАЖНО: рост latency при фиксированном RPS увеличивает
// concurrency (закон Литтла), а не требование к VRAM одной GPU: VRAM
// ограничивает maxBatch, дальше масштабирование идёт репликами.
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
		targetRPS := req.TargetRPS
		if targetRPS <= 0 {
			targetRPS = m.DefaultRPS
		}
		avgLatency := req.AvgLatency
		if avgLatency <= 0 {
			avgLatency = m.DefaultLatency
		}
		ctxLen := req.ContextLen
		if ctxLen <= 0 {
			ctxLen = m.DefaultCtxLen
		}
		quant := req.Quant
		if quant <= 0 {
			quant = defaultQuant
		}

		bpe := float64(quant) / 8.0
		weightsBytes := float64(m.Params) * bpe
		weightsGB := weightsBytes / GiB
		kvPerSeqBytes := 2.0 * float64(m.Layers) * float64(m.KVHeads) * float64(m.HeadDim) * float64(ctxLen) * bpe
		kvPerSeqGB := kvPerSeqBytes / GiB
		overheadGB := weightsGB * 0.05

		// Закон Литтла: сколько запросов одновременно «в полёте».
		concurrency := int(math.Ceil(targetRPS * avgLatency))
		if concurrency < 1 {
			concurrency = 1
		}

		gpu := defaultGpu(gpusSorted)
		bw := gpu.BandwidthGBs
		if bw <= 0 {
			bw = defaultBandwidthGBs
		}

		// Подбор минимального N: хватает И VRAM под нужный батч, И скорости
		// decode, чтобы отдать targetRPS при outputTokens токенов в ответе.
		// Ёмкость проверяется при РЕАЛЬНОМ батче min(maxBatch, concurrency):
		// maxBatch — потолок VRAM, а не рабочий батч.
		gpusInReplica := 1
		maxBatch := 0
		for ; gpusInReplica <= maxTensorParallel; gpusInReplica++ {
			maxBatch = maxBatchForVRAM(gpu, gpusInReplica, weightsGB, overheadGB, kvPerSeqGB)
			if maxBatch < 1 {
				continue
			}
			bSel := maxBatch
			if bSel > concurrency {
				bSel = concurrency
			}
			tps := tokensPerSecRate(gpusInReplica, bSel, bw, weightsBytes, kvPerSeqBytes)
			if tps/float64(outputTokens) >= targetRPS {
				break
			}
		}
		if gpusInReplica > maxTensorParallel {
			// Даже maxTensorParallel GPU не устраивает — отдаём конфигурацию с
			// минимально допустимым батчем: нехватку видно по RPSCapacity.
			gpusInReplica = maxTensorParallel
			maxBatch = maxBatchForVRAM(gpu, gpusInReplica, weightsGB, overheadGB, kvPerSeqGB)
			if maxBatch < 1 {
				maxBatch = 1
			}
		}

		// Реплики: пока совокупная decode-скорость (реплики × скорость реплики)
		// не покрывает targetRPS. Добавление реплики уменьшает батч на реплику,
		// что увеличивает её скорость (веса читаются реже на токен).
		replicas := 1
		for i := 0; i < 1024; i++ {
			b := int(math.Ceil(float64(concurrency) / float64(replicas)))
			if b > maxBatch {
				b = maxBatch
			}
			tpsUse := tokensPerSecRate(gpusInReplica, b, bw, weightsBytes, kvPerSeqBytes)
			if tpsUse/float64(outputTokens)*float64(replicas) >= targetRPS {
				break
			}
			replicas++
		}

		batchPerGPU := int(math.Ceil(float64(concurrency) / float64(replicas)))
		if batchPerGPU > maxBatch {
			batchPerGPU = maxBatch
		}
		if batchPerGPU < 1 {
			batchPerGPU = 1
		}

		// VRAM одной GPU реплики: свой кусок весов + KV своих B запросов + overhead.
		perGpuWeights := weightsGB / float64(gpusInReplica)
		perGpuOverhead := overheadGB / float64(gpusInReplica)
		perGpuKV := kvPerSeqGB * float64(batchPerGPU) / float64(gpusInReplica)
		totalVRAM := perGpuWeights + perGpuKV + perGpuOverhead

		vcpu := 4 + (batchPerGPU/4)*2
		if m.Params > 20e9 {
			vcpu += 4
		}
		ramGB := int(math.Ceil(totalVRAM*1.1 + 8))

		totalGPUs := gpusInReplica * replicas
		gpuType := gpu.Name
		if totalGPUs > 1 {
			gpuType = formatMultiGPU(totalGPUs, gpu.Name)
		}

		tpsFinal := tokensPerSecRate(gpusInReplica, batchPerGPU, bw, weightsBytes, kvPerSeqBytes)
		results = append(results, SizingResult{
			ModelName:          m.Name,
			WeightsGB:          round2(perGpuWeights),
			KVCacheGB:          round2(perGpuKV),
			TotalVRAM:          round2(totalVRAM),
			VCPU:               vcpu,
			RAMGB:              ramGB,
			GPUType:            gpuType,
			BatchSize:          concurrency,
			NumGPUs:            gpusInReplica,
			AvgLatency:         round2(avgLatency),
			Quant:              quant,
			KVPerSeqGB:         round2(kvPerSeqGB),
			MaxBatchByVRAM:     maxBatch,
			TokensPerSecPerGPU: round2(tpsFinal),
			RPSCapacity:        round2(tpsFinal / float64(outputTokens)),
			Replicas:           replicas,
			BatchPerGPU:        batchPerGPU,
			OutputTokens:       outputTokens,
		})
	}

	return results
}

// defaultGpu — базовая единица масштабирования: самая ёмкая GPU из списка
// (отсортированы по убыванию VRAM) или виртуальная A100/H100 80GB.
func defaultGpu(gpus []GpuHardware) GpuHardware {
	if len(gpus) > 0 {
		return gpus[0]
	}
	return GpuHardware{ID: "default", Name: "1x A100/H100 (80GB)", VRAMGB: defaultVRAMGB, BandwidthGBs: defaultTPSGPU}
}

// maxBatchForVRAM — сколько одновременных запросов (B) влезает в VRAM реплики
// из N GPU: свой кусок весов + overhead + KV по kv/N на каждый запрос.
func maxBatchForVRAM(g GpuHardware, n int, weightsGB, overheadGB, kvPerSeqGB float64) int {
	if kvPerSeqGB <= 0 {
		return 1 << 30 // без KV VRAM ограничивает только веса
	}
	usable := g.VRAMGB - (weightsGB+overheadGB)/float64(n)
	if usable <= 0 {
		return 0
	}
	return int(math.Floor(usable / (kvPerSeqGB / float64(n))))
}

// tokensPerSecRate — decode-скорость реплики (N GPU, батч B), memory-bound:
// за шаг генерации каждая GPU читает свой кусок весов и свой кусок KV всех
// B последовательностей со своей пропускной способностью bandwidthGBs.
func tokensPerSecRate(n, batch int, bandwidthGBs, weightsBytes, kvPerSeqBytes float64) float64 {
	if n < 1 || batch < 1 || bandwidthGBs <= 0 {
		return 0
	}
	read := weightsBytes/(float64(n)*float64(batch)) + kvPerSeqBytes/float64(n)
	if read <= 0 {
		return 0
	}
	return bandwidthGBs * GiB / read
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func formatMultiGPU(numGPUs int, baseName string) string {
	if len(baseName) > 3 && baseName[:3] == "1x " {
		baseName = baseName[3:]
	}
	return intToString(numGPUs) + "x " + baseName
}

func intToString(n int) string {
	return fmt.Sprintf("%d", n)
}
