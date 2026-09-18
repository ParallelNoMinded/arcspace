package gpucalc

import (
	"fmt"
	"math"
)

// modelSizing — сырые метрики расчёта для одного квантования (без округления).
type modelSizing struct {
	tp, pp, maxBatch, workingBatch, replicas int
	ttftSec, tpotSec, tpotB1Sec              float64
	latencySec, rpsPerReplica                float64
	rpsCapacity, streamTPS, totalTPS         float64
	perGpuWeights, perGpuKV, perGpuOverhead  float64
	vramPerGPU, vramUtilPct, totalWeightsGB  float64
	neededGPUs                               int
	guardrailRelaxed                         bool
}

// sizeModel searches TP, PP and batch jointly. The performance equations remain
// estimates; optimality here means only optimal within this candidate grid.
func sizeModel(m LLMModel, gpu GpuHardware, quant, kvQuant int, req CalculateRequest, targetRPS, ctxLen, outputTokens float64) modelSizing {
	cap := latencyGuardrailSec(req.Mode, req.MaxLatencySLA)
	best := searchBest(m, gpu, quant, kvQuant, req, targetRPS, ctxLen, outputTokens, cap)
	if best.tp == 0 && cap > 0 {
		// Ни один кандидат не уложился в guardrail профиля — отдаём лучшую
		// по ёмкости конфигурацию без капа и честно предупреждаем (фасад).
		best = searchBest(m, gpu, quant, kvQuant, req, targetRPS, ctxLen, outputTokens, 0)
		best.guardrailRelaxed = true
	}
	return best
}

// searchBest — перебор сетки (TP, PP, batch) с одним жёстким капом задержки.
func searchBest(m LLMModel, gpu GpuHardware, quant, kvQuant int, req CalculateRequest, targetRPS, ctxLen, outputTokens, hardCap float64) modelSizing {
	var best modelSizing
	maxBatch := selectWorkingBatch(req.Mode, 32)
	for _, tp := range []int{1, 2, 4, 8} {
		if m.KVHeads%tp != 0 || (req.MaxGPUs > 0 && tp > req.MaxGPUs) {
			continue
		}
		for _, pp := range ppOptions(m, gpu, quant) {
			if m.Layers%pp != 0 {
				continue
			}
			if req.MaxGPUs > 0 && tp*pp > req.MaxGPUs {
				continue
			}
			var prevRps, prevLat float64
			for batch := 1; batch <= maxBatch; batch++ {
				candidate := sizeModelCandidate(m, gpu, quant, kvQuant, targetRPS, ctxLen, outputTokens, tp, pp, batch)
				if candidate.tp == 0 {
					continue
				}
				if hardCap > 0 && candidate.latencySec > hardCap {
					// Задержка монотонно растёт с батчем — дальше только хуже.
					break
				}
				if prevRps > 0 && batchKnee(prevRps, prevLat, candidate.rpsPerReplica, candidate.latencySec) {
					// Прирост ёмкости маржинален — больший батч не рассматриваем.
					break
				}
				if req.MaxGPUs > 0 && candidate.neededGPUs > req.MaxGPUs {
					budgetReplicas := req.MaxGPUs / (tp * pp)
					if budgetReplicas < 1 {
						// Даже одна реплика (TP×PP GPU) не влезает в бюджет.
						break
					}
					candidate = clampToBudget(candidate, budgetReplicas, targetRPS, outputTokens)
				}
				if best.tp == 0 || betterSizing(candidate, best, req, targetRPS) {
					best = candidate
				}
				prevRps, prevLat = candidate.rpsPerReplica, candidate.latencySec
			}
		}
	}
	return best
}

// ppOptions — конвейерный параллелизм включается только когда модель не
// помещается в одну ноду даже при TP=8 (веса+overhead > 90% VRAM на GPU).
func ppOptions(m LLMModel, gpu GpuHardware, quant int) []int {
	weightsGB := float64(m.Params) * bpeFromBits(quant) / GiB
	perGPUAtTP8 := (weightsGB + weightsGB*overheadRatio) / 8.0
	if perGPUAtTP8 > gpu.VRAMGB*vramSafetyMargin {
		return []int{1, 2, 4}
	}
	return []int{1}
}

// sizeModelCandidate — одна топология (TP, PP, batch); tp==0 = недопустима.
func sizeModelCandidate(m LLMModel, gpu GpuHardware, quant, kvQuant int, targetRPS, ctxLen, outputTokens float64, tp, pp, workingBatch int) modelSizing {
	bpe := float64(quant) / 8.0
	kvBpe := bpeFromBits(kvQuant)
	weightsBytes := float64(m.Params) * bpe
	weightsGB := weightsBytes / GiB
	overheadGB := weightsGB * overheadRatio

	// KV-кэш растёт до полной длины (промпт + ответ), с поправками стратегий.
	totalSeqLen := ctxLen + outputTokens
	kvBytes := kvPerSeqBytes(m, totalSeqLen, kvBpe)
	kvGB := kvBytes / GiB

	bw := gpu.BandwidthGBs
	if bw <= 0 {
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

	maxBatch := maxBatchForVRAM(gpu, tp, pp, weightsGB, overheadGB, kvGB)
	if gpu.VRAMGB <= 0 || workingBatch < 1 || workingBatch > maxBatch {
		return modelSizing{}
	}

	// MoE: FLOPs префилла — по активным параметрам, VRAM — по полным весам.
	ttftParams := float64(m.Params)
	if m.ActiveParams > 0 && m.ActiveParams < m.Params {
		ttftParams = float64(m.ActiveParams)
	}

	ttftSec := calcPrefillTime(ttftParams, ctxLen, tp, pp, tflops)

	// Decode-трафик шага: dense читает все веса; MoE — shared + только
	// затронутых экспертов, доля 1-(1-k/E)^B; B=1 читает активные параметры.
	readStepBytes := func(batch float64) float64 {
		read := weightsBytes + kvBytes*batch
		if m.SharedParams > 0 && m.NumExperts > 0 && m.ExpertsPerTok > 0 && m.ExpertsPerTok < m.NumExperts {
			sharedBytes := float64(m.SharedParams) * bpe
			routedBytes := math.Max(weightsBytes-sharedBytes, 0)
			touchedFrac := 1.0 - math.Pow(1.0-float64(m.ExpertsPerTok)/float64(m.NumExperts), batch)
			read = sharedBytes + routedBytes*touchedFrac + kvBytes*batch
		}
		return read / float64(tp*pp)
	}
	tpotB1 := decodeTimeFromRead(tp, pp, bw, readStepBytes(1))

	tpotSec := decodeTimeFromRead(tp, pp, bw, readStepBytes(float64(workingBatch)))
	latencySec := ttftSec + outputTokens*tpotSec
	rpsPerReplica := float64(workingBatch) / latencySec
	if rpsPerReplica <= 0 {
		rpsPerReplica = 1
	}

	replicas := int(math.Ceil(targetRPS / rpsPerReplica))
	if replicas < 1 {
		replicas = 1
	}

	// Закон Литтла: активные реплики не превышают доступные.
	concurrency := int(math.Ceil(targetRPS * latencySec))
	active := int(math.Ceil(float64(concurrency) / float64(workingBatch)))
	if active > replicas {
		active = replicas
	}
	if active < 1 {
		active = 1
	}

	shard := float64(tp * pp)
	perGpuWeights := weightsGB / shard
	perGpuOverhead := overheadGB / shard
	perGpuKV := kvGB * float64(workingBatch) / shard
	vramPerGPU := perGpuWeights + perGpuKV + perGpuOverhead
	rpsCapacity := float64(active) * rpsPerReplica

	return modelSizing{
		tp:             tp,
		pp:             pp,
		maxBatch:       maxBatch,
		workingBatch:   workingBatch,
		replicas:       replicas,
		ttftSec:        ttftSec,
		tpotSec:        tpotSec,
		tpotB1Sec:      tpotB1,
		latencySec:     latencySec,
		rpsPerReplica:  rpsPerReplica,
		rpsCapacity:    rpsCapacity,
		streamTPS:      1.0 / tpotSec,
		totalTPS:       rpsCapacity * outputTokens, // сквозной поток: RPS × OutTokens
		perGpuWeights:  perGpuWeights,
		perGpuKV:       perGpuKV,
		perGpuOverhead: perGpuOverhead,
		vramPerGPU:     vramPerGPU,
		vramUtilPct:    vramPerGPU / gpu.VRAMGB * 100.0,
		totalWeightsGB: weightsGB,
		neededGPUs:     tp * pp * replicas,
	}
}

// betterSizing — покрыть RPS → SLA → (иначе) максимум ёмкости →
// минимум GPU → минимальная латентность.
func betterSizing(a, b modelSizing, req CalculateRequest, targetRPS float64) bool {
	aMeets, bMeets := a.rpsCapacity >= targetRPS, b.rpsCapacity >= targetRPS
	if aMeets != bMeets {
		return aMeets
	}
	if req.MaxLatencySLA > 0 {
		aSLA, bSLA := a.latencySec <= req.MaxLatencySLA, b.latencySec <= req.MaxLatencySLA
		if aSLA != bSLA {
			return aSLA
		}
	}
	if !aMeets && math.Abs(a.rpsCapacity-b.rpsCapacity) > 1e-9 {
		return a.rpsCapacity > b.rpsCapacity
	}
	if a.neededGPUs != b.neededGPUs {
		return a.neededGPUs < b.neededGPUs
	}
	return a.latencySec < b.latencySec
}

// clampToBudget — урезание под бюджет GPU: ёмкость пересчитывается по
// фактическим репликам (разрыв RPS — честно).
func clampToBudget(s modelSizing, budgetReplicas int, targetRPS, outputTokens float64) modelSizing {
	concurrency := int(math.Ceil(targetRPS * s.latencySec))
	active := int(math.Ceil(float64(concurrency) / float64(s.workingBatch)))
	if active > budgetReplicas {
		active = budgetReplicas
	}
	if active < 1 {
		active = 1
	}
	s.replicas = budgetReplicas
	s.rpsCapacity = float64(active) * s.rpsPerReplica
	s.totalTPS = s.rpsCapacity * outputTokens
	s.neededGPUs = s.replicas * s.tp * s.pp
	return s
}

// buildStrategy — поэтапный план внедрения под заданный RPS: от одной реплики
// до целевой конфигурации, с ценой масштабирования и вариантами закрытия
// разрыва при ограниченном бюджете.
func buildStrategy(m LLMModel, s modelSizing, targetRPS float64, maxGpus int) ([]string, float64) {
	gpusPerReplica := s.tp * s.pp
	gpusPerRps := float64(gpusPerReplica) / s.rpsPerReplica
	neededReplicas := int(math.Ceil(targetRPS / s.rpsPerReplica))
	neededGPUs := neededReplicas * gpusPerReplica

	topo := fmt.Sprintf("TP=%d", s.tp)
	if s.pp > 1 {
		topo += fmt.Sprintf(", PP=%d", s.pp)
	}

	st := []string{
		fmt.Sprintf("Этап 1: 1 реплика (%s, %d GPU) ≈ %.1f RPS при latency %.1f c (рабочий батч %d).",
			topo, gpusPerReplica, s.rpsPerReplica, s.latencySec, s.workingBatch),
	}
	if s.rpsPerReplica < 1 {
		st = append(st, "RPS на реплику < 1: для real-time модель тяжела — рассмотрите FP8/INT4 (альтернативы ниже), сокращение контекста или асинхронную батч-обработку через очередь.")
	}
	if m.ActiveParams > 0 && m.ActiveParams < m.Params {
		st = append(st, fmt.Sprintf(
			"MoE: TTFT по активным %.1fB (полных %.1fB); decode на малом батче читает только затронутых экспертов — профиль Low Latency часто выгоднее по потоку на пользователя.",
			float64(m.ActiveParams)/1e9, float64(m.Params)/1e9))
	}
	if m.SlidingWindow > 0 && m.FullAttnLayers > 0 && m.FullAttnLayers < m.Layers {
		st = append(st, fmt.Sprintf(
			"Sliding-window %d ток.: KV-кэш растёт с контекстом только в %d из %d слоёв — длинный контекст дешевле полного внимания.",
			m.SlidingWindow, m.FullAttnLayers, m.Layers))
	}
	if m.MlaKvPerToken > 0 {
		st = append(st, fmt.Sprintf(
			"MLA: KV-латент %d эл./токен/слой — кэш кратно компактнее классического multi-head внимания.", m.MlaKvPerToken))
	}
	if m.LinearStatePerLayer > 0 && hasHybridLinearAttention(m) {
		st = append(st, fmt.Sprintf(
			"Линейные слои: рекуррентное состояние %d эл./слой учтено константой — не растёт с контекстом.", m.LinearStatePerLayer))
	}
	st = append(st, fmt.Sprintf(
		"Масштабирование: +1 реплика = +%d GPU и +≈%.1f RPS (цена ≈ %.1f GPU на 1 RPS).",
		gpusPerReplica, s.rpsPerReplica, gpusPerRps))
	if maxGpus > 0 && neededGPUs > maxGpus {
		st = append(st, fmt.Sprintf(
			"Бюджет %d GPU покрывает ≈%.0f%% целевых %.1f RPS. Закрыть разрыв: квантование FP8/INT4, сокращение контекста, асинхронная очередь, prefix-кэш, спекулятивный декодинг, GPU класса H100.",
			maxGpus, float64(maxGpus)/float64(neededGPUs)*100, targetRPS))
	} else {
		st = append(st, fmt.Sprintf(
			"Итог для %.1f RPS: %d реплик / %d GPU; далее автоскейлинг реплик по утилизации KV-кэша (>85%%).",
			targetRPS, neededReplicas, neededGPUs))
	}
	return st, gpusPerRps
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

// selectValidTP — минимальный TP из {1,2,4,8}: делит KV-головы нацело и
// раскладывает веса+overhead по 80% VRAM на GPU.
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

// selectWorkingBatch — целевой батч по профилю оптимизации.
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

func formatMultiGPU(numGPUs int, baseName string) string {
	if len(baseName) > 3 && baseName[:3] == "1x " {
		baseName = baseName[3:]
	}
	return fmt.Sprintf("%dx %s", numGPUs, baseName)
}
