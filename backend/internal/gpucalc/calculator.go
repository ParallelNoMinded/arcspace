package gpucalc

import (
	"fmt"
	"log/slog"
	"math"
	"slices"
)

// CalculateSizing — физическая двухфазная модель LLM-инференса (v5, фасад).
//
//	prefill (compute-bound): TTFT = 2·Params_eff·Ctx / (TP·PP·TFLOPS·1e12·MFU·ηTP·ηPP)
//	decode (memory-bound):   TPOT(B) = (readStep(B)/(TP·PP)) / (BW·1e9·MBU·ηTP)
//	задержка и ёмкость:      Latency = TTFT + Out·TPOT;  RPS_replica = B/Latency
//
// Архитектуры внимания — стратегии (attention.go): Standard/GQA, SlidingWindow,
// MLA, LinearHybrid (константный рекуррентный стейт линейных слоёв).
// Солвер (solver.go): сетка TP ∈ {1,2,4,8} × PP ∈ {1,2,4 при мультиноде} ×
// batch 1..32, guardrails задержки профилей, knee-of-throughput, бюджет MaxGPUs.
// Итог честен: Feasible=false + Remediation вместо «0 GPU / 0 ms»,
// EstimateSource=analytical и Limitations вместо мнимого бенчмарка.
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
		// KV-квант независим от кванта весов: 0 = как веса (совместимость),
		// некорректное значение — откат к кванту весов вместо тихого FP16.
		kvQuant := req.KVQuant
		if kvQuant != 4 && kvQuant != 8 && kvQuant != 16 {
			kvQuant = quant
		}

		gpu := pickGPU(gpusSorted, req.GPUHardwareID)
		if gpu.BandwidthGBs <= 0 {
			slog.Warn("GPU bandwidth is zero or unset, falling back to default", "gpu", gpu.Name, "fallback", defaultBandwidthGBs)
		}

		primary := sizeModel(m, gpu, quant, kvQuant, req, targetRPS, float64(ctxLen), float64(outputTokens))
		alts := quantAlternatives(m, gpu, quant, req, targetRPS, float64(ctxLen), float64(outputTokens))

		if primary.tp == 0 {
			results = append(results, SizingResult{
				ModelName:         m.Name,
				Quant:             quant,
				KVQuant:           kvQuant,
				Feasible:          false,
				Reason:            infeasibleReason(m, gpu, quant, kvQuant),
				EstimateSource:    estimateSourceAnalytical,
				Limitations:       estimateLimitations(m),
				Remediation:       remediationFor(m, gpu, quant, kvQuant, req, targetRPS, float64(ctxLen), float64(outputTokens)),
				QuantAlternatives: alts,
				Warnings:          []string{"Нет допустимой конфигурации в пределах VRAM, TP, PP и бюджета GPU. Увеличьте бюджет, рассмотрите PP (мультиноду) или квантование FP8/INT4."},
			})
			continue
		}
		// ─── продолжение: предупреждения и сборка результата ───

		maxGpus := req.MaxGPUs
		if maxGpus > 0 && primary.rpsCapacity < targetRPS {
			warnings = append(warnings, fmt.Sprintf(
				"В пределах бюджета %d GPU лучшая найденная конфигурация покрывает %.2f из %.2f RPS. Постоянный избыток входящего потока приведёт к росту очереди.",
				maxGpus, primary.rpsCapacity, targetRPS))
		}

		// Consumer-GPU без NVLink: TP≥2 идёт через PCIe.
		if primary.tp >= 2 && isConsumerGPU(gpu.Name) {
			warnings = append(warnings, fmt.Sprintf(
				"%s — consumer-GPU без NVLink: TP=%d идёт через PCIe, реальная скорость ниже расчётной. Для TP≥2 рекомендуются A100/H100/L40S.",
				gpu.Name, primary.tp))
		}

		// Честное предупреждение о высокой задержке (decode-память).
		if primary.latencySec > 15 {
			warnings = append(warnings, fmt.Sprintf(
				"Полная задержка %.1f c высока: генерация %d токенов упирается в decode-память. Уменьшите контекст/длину ответа, возьмите FP8/INT4 (альтернативы ниже) или GPU с большей bandwidth.",
				primary.latencySec, outputTokens))
		}

		// Speed-of-Light Gate: физический предел одного потока.
		minLatency := primary.ttftSec + float64(outputTokens)*primary.tpotB1Sec
		if req.MaxLatencySLA > 0 && req.MaxLatencySLA < minLatency {
			warnings = append(warnings, fmt.Sprintf(
				"Заданный SLA (%.2f c) физически недостижим: генерация 1 запроса требует минимум %.2f c (скорость decode %.1f ток/с). Расчёт выполнен по физическому пределу.",
				req.MaxLatencySLA, minLatency, 1.0/primary.tpotB1Sec))
		}

		if hasHybridLinearAttention(m) {
			warnings = append(warnings, fmt.Sprintf(
				"Гибридное внимание: полный KV-кэш только в %d из %d слоёв; линейные слои (GatedDeltaNet/Mamba-подобные) хранят фиксированное рекуррентное состояние, которое %s — точность оценки по ним ниже.",
				m.FullAttnLayers, m.Layers, linearStateNote(m)))
		}

		// Guardrail профиля: ни один кандидат не уложился в кап задержки.
		if primary.guardrailRelaxed {
			warnings = append(warnings, fmt.Sprintf(
				"Ни одна топология не уложилась в guardrail задержки профиля (%.0f c). Показана лучшая конфигурация по ёмкости — задайте SLA явно или уменьшите контекст/длину ответа.",
				latencyGuardrailSec(req.Mode, 0)))
		}

		// Мультинода: межузловые коммуникации не моделируются.
		if primary.pp > 1 {
			warnings = append(warnings, fmt.Sprintf(
				"Pipeline parallelism PP=%d — мультинода: межузловые коммуникации (PCIe/IB) не моделируются, оценка скорости оптимистична.",
				primary.pp))
		}

		strategy, gpusPerRps := buildStrategy(m, primary, targetRPS, maxGpus)

		gpuName := gpu.Name
		if primary.neededGPUs > 1 {
			gpuName = formatMultiGPU(primary.neededGPUs, gpu.Name)
		}
		vcpu := 4 * primary.tp
		ramGB := int(math.Ceil(primary.totalWeightsGB * 1.25))

		results = append(results, SizingResult{
			ModelName:          m.Name,
			GPUType:            gpuName,
			TotalGPUs:          primary.neededGPUs,
			Replicas:           primary.replicas,
			TensorParallel:     primary.tp,
			PipelineParallel:   primary.pp,
			WorkingBatch:       primary.workingBatch,
			MaxBatchByVRAM:     primary.maxBatch,
			TTFTSec:            round3(primary.ttftSec),
			TPOTSec:            round4(primary.tpotSec),
			AvgLatencySec:      round2(primary.latencySec),
			TokensPerSecStream: round1(primary.streamTPS),
			RPSCapacity:        round2(primary.rpsCapacity),
			TotalTokensPerSec:  round1(primary.totalTPS),
			WeightsGB:          round2(primary.perGpuWeights),
			KVCacheGB:          round2(primary.perGpuKV),
			OverheadGB:         round2(primary.perGpuOverhead),
			TotalVRAMPerGPU:    round2(primary.vramPerGPU),
			VRAMCapacityGB:     gpu.VRAMGB,
			VRAMUtilizationPct: round1(primary.vramUtilPct),
			VCPU:               vcpu,
			RAMGB:              ramGB,
			Quant:              quant,
			KVQuant:            kvQuant,
			Feasible:           true,
			EstimateSource:     estimateSourceAnalytical,
			Limitations:        estimateLimitations(m),
			Warnings:           warnings,
			DeploymentStrategy: strategy,
			GpusPerRps:         round2(gpusPerRps),
			QuantAlternatives:  alts,
		})
	}

	return results
}

// ─── хелперы фасада: альтернативы, remediation, причины, ограничения ───

// quantAlternatives — альтернативы полного квантования (веса и KV в aq бит):
// именно это снимает нагрузку по VRAM. Явно заданный KV-квант (req.KVQuant)
// при этом не подменяет основной расчёт — он остаётся в primary и результате.
func quantAlternatives(m LLMModel, gpu GpuHardware, quant int, req CalculateRequest, targetRPS, ctxLen, outputTokens float64) []QuantAlternative {
	var alts []QuantAlternative
	for _, aq := range []int{8, 4} {
		if aq == quant {
			continue
		}
		alt := sizeModel(m, gpu, aq, aq, req, targetRPS, ctxLen, outputTokens)
		if alt.tp == 0 {
			continue
		}
		alts = append(alts, QuantAlternative{
			Quant:              aq,
			TotalGPUs:          alt.neededGPUs,
			Replicas:           alt.replicas,
			AvgLatencySec:      round2(alt.latencySec),
			TokensPerSecStream: round1(alt.streamTPS),
			RPSCapacity:        round2(alt.rpsCapacity),
			FitsBudget:         req.MaxGPUs <= 0 || alt.neededGPUs <= req.MaxGPUs,
			SlaOk:              req.MaxLatencySLA > 0 && alt.latencySec <= req.MaxLatencySLA,
		})
	}
	return alts
}

// remediationFor — graceful auto-remediation при Feasible=false: минимальная
// найденная рабочая альтернатива (FP8, затем INT4) с готовой топологией.
func remediationFor(m LLMModel, gpu GpuHardware, quant, kvQuant int, req CalculateRequest, targetRPS, ctxLen, outputTokens float64) *RemediationAdvice {
	for _, aq := range []int{8, 4} {
		if aq == quant {
			continue
		}
		alt := sizeModel(m, gpu, aq, aq, req, targetRPS, ctxLen, outputTokens)
		if alt.tp == 0 {
			continue
		}
		name := "FP8"
		if aq == 4 {
			name = "INT4"
		}
		topo := fmt.Sprintf("TP=%d", alt.tp)
		if alt.pp > 1 {
			topo += fmt.Sprintf(", PP=%d", alt.pp)
		}
		return &RemediationAdvice{
			MinGPUsNeeded: alt.neededGPUs,
			SuggestedTopology: fmt.Sprintf("%d× %s (%s), %d реплик(и)",
				alt.neededGPUs, gpu.Name, topo, alt.replicas),
			QuantizationAlternative: name,
			Reason:                  infeasibleReason(m, gpu, quant, kvQuant),
		}
	}
	return nil
}

// infeasibleReason — физическая причина, почему не подошла ни одна топология:
// даже при максимальном TP=8 (и PP, если помогает) веса и минимальный KV
// (batch 1) не помещаются.
func infeasibleReason(m LLMModel, gpu GpuHardware, quant, kvQuant int) string {
	const probeSeq = 2048.0
	const maxTP = 8
	weightsGB := float64(m.Params) * bpeFromBits(quant) / GiB
	kvGB := kvPerSeqBytes(m, probeSeq, bpeFromBits(kvQuant)) / GiB
	availableGB := gpu.VRAMGB * maxTP * vramSafetyMargin
	return fmt.Sprintf(
		"Не помещается даже на %d GPU (TP=%d): веса %.1f GiB + KV %.2f GiB (batch 1, контекст %.0f) при доступных %.1f GiB. Уменьшите квантование весов (FP8/INT4), сократите контекст или возьмите GPU с большей VRAM.",
		maxTP, maxTP, weightsGB, kvGB, probeSeq, availableGB)
}

// linearStateNote — как отражено рекуррентное состояние линейных слоёв.
func linearStateNote(m LLMModel) string {
	if m.LinearStatePerLayer > 0 {
		return fmt.Sprintf("учтено константой (%d эл./слой)", m.LinearStatePerLayer)
	}
	return "в этой модели не учтено"
}

// estimateSourceAnalytical — числа получены из формул, а не из измерений.
const estimateSourceAnalytical = "analytical"

// estimateLimitations — что аналитика не моделирует. Ограничения обязаны быть
// видны в UI: иначе оценка читается как обещание бенчмарка.
func estimateLimitations(m LLMModel) []string {
	l := []string{
		"Префилл оценивается для первого запроса, без prefix-кэша.",
		"Спекулятивный декод и engine-уровневые буферы не моделируются.",
	}
	if hasHybridLinearAttention(m) {
		if m.LinearStatePerLayer > 0 {
			l = append(l, "Рекуррентное состояние линейных слоёв учтено константой, без динамики батчей.")
		} else {
			l = append(l, "Рекуррентное состояние линейных слоёв не моделируется.")
		}
	}
	return l
}
