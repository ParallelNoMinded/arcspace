package gpucalc

import (
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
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
	vramSafetyMargin  = 0.90 // максимум VRAM под веса+KV (аналог gpu_memory_utilization=0.9)
)

// tpEfficiency — эмпирические коэффициенты эффективности тензорного
// параллелизма: NCCL all-reduce после каждого слоя не даёт TP=4/8 линейного
// прироста ни TFLOPS (prefill), ни bandwidth (decode).
var tpEfficiency = map[int]float64{1: 1.0, 2: 0.92, 4: 0.85, 8: 0.78}

func tpEff(tp int) float64 {
	if v, ok := tpEfficiency[tp]; ok {
		return v
	}
	return 1.0
}

// modelSizing — сырые метрики расчёта для одного квантования (без округления).
type modelSizing struct {
	tp, maxBatch, workingBatch, replicas    int
	ttftSec, tpotSec, tpotB1Sec             float64
	latencySec, rpsPerReplica               float64
	rpsCapacity, streamTPS, totalTPS        float64
	perGpuWeights, perGpuKV, perGpuOverhead float64
	vramPerGPU, vramUtilPct, totalWeightsGB float64
	neededGPUs                              int
}

// CalculateSizing — физическая двухфазная модель LLM-инференса (v4).
//
//	prefill (compute-bound): TTFT = 2·Params_eff·Ctx / (TP·TFLOPS·1e12·MFU·tpEff)
//	decode (memory-bound):   TPOT(B) = (Weights/TP + KV·B/TP) / (BW·MBU·tpEff)
//	задержка и ёмкость:      Latency = TTFT + Out·TPOT;  RPS_replica = B/Latency
//
// Учёт архитектур (v4):
//   - MLA (DeepSeek): KV-латент mla_kv_per_token эл./токен/слой, K/V слиты (без ×2);
//   - Sliding-window (Gemma): оконные слои хранят min(window, seq) токенов;
//   - MoE (Qwen-A3B): TTFT по активным параметрам, VRAM по полным весам;
//   - VRAM-лимит батча — 90% карты (vramSafetyMargin), а не 100%;
//   - tpEff понижает эффективность TP≥4 (NCCL all-reduce на каждом слое);
//   - MaxGPUs — бюджет: при превышении конфигурация урезается, разрыв RPS
//     честно показывается вместе со стратегией внедрения и альтернативами
//     квантования (QuantAlternatives).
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

		if primary.tp == 0 {
			results = append(results, SizingResult{ModelName: m.Name, Quant: quant,
				KVQuant:        kvQuant,
				Feasible:       false,
				Reason:         infeasibleReason(m, gpu, quant, kvQuant),
				EstimateSource: estimateSourceAnalytical,
				Limitations:    estimateLimitations(m),
				Warnings: []string{"Нет допустимой конфигурации в пределах VRAM, TP и бюджета GPU. Увеличьте бюджет или выберите другое оборудование."}})
			continue
		}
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
				"Гибридное внимание: полный KV-кэш только в %d из %d слоёв; линейные слои (GatedDeltaNet/Mamba-подобные) хранят фиксированное рекуррентное состояние, которое в этой модели не учтено — точность оценки по ним ниже.",
				m.FullAttnLayers, m.Layers))
		}

		strategy, gpusPerRps := buildStrategy(m, primary, targetRPS, primary.tp, maxGpus)

		// Альтернативы квантования: те же формулы для FP8 и INT4
		// (карточки «а если квантовать» на дашборде).
		var alts []QuantAlternative
		// Альтернатива — полное квантование (веса и KV-кэш в aq бит): именно это
		// снимает нагрузку по VRAM. Явно заданный KV-квант (req.KVQuant) при этом
		// не подменяет основной расчёт — он остаётся в primary и SizingResult.
		for _, aq := range []int{8, 4} {
			if aq == quant {
				continue
			}
			alt := sizeModel(m, gpu, aq, aq, req, targetRPS, float64(ctxLen), float64(outputTokens))
			alts = append(alts, QuantAlternative{
				Quant:              aq,
				TotalGPUs:          alt.neededGPUs,
				Replicas:           alt.replicas,
				AvgLatencySec:      round2(alt.latencySec),
				TokensPerSecStream: round1(alt.streamTPS),
				RPSCapacity:        round2(alt.rpsCapacity),
				FitsBudget:         maxGpus <= 0 || alt.neededGPUs <= maxGpus,
				SlaOk:              req.MaxLatencySLA > 0 && alt.latencySec <= req.MaxLatencySLA,
			})
		}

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

// sizeModel searches TP and batch jointly. The performance equations remain
// estimates; optimality here means only optimal within this candidate grid.
func sizeModel(m LLMModel, gpu GpuHardware, quant, kvQuant int, req CalculateRequest, targetRPS, ctxLen, outputTokens float64) modelSizing {
	var best modelSizing
	for _, tp := range []int{1, 2, 4, 8} {
		if m.KVHeads%tp != 0 || (req.MaxGPUs > 0 && tp > req.MaxGPUs) {
			continue
		}
		for batch := 1; batch <= selectWorkingBatch(req.Mode, 32); batch++ {
			candidate := sizeModelCandidate(m, gpu, quant, kvQuant, targetRPS, ctxLen, outputTokens, tp, batch)
			if candidate.tp == 0 {
				continue
			}
			if req.MaxGPUs > 0 && candidate.neededGPUs > req.MaxGPUs {
				candidate = clampToBudget(candidate, req.MaxGPUs/tp, targetRPS)
			}
			if best.tp == 0 || betterSizing(candidate, best, req, targetRPS) {
				best = candidate
			}
		}
	}
	return best
}

// Prefer meeting RPS, then SLA where possible, then minimum GPU count.
// If the budget cannot cover RPS, maximize capacity instead of retaining
// the topology chosen for an unlimited budget. Ties prefer lower latency.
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

// sizeModelCandidate evaluates one topology without silently forcing an
// impossible batch to fit. A zero result means this candidate is infeasible.
func sizeModelCandidate(m LLMModel, gpu GpuHardware, quant, kvQuant int, targetRPS, ctxLen, outputTokens float64, tp, workingBatch int) modelSizing {
	bpe := float64(quant) / 8.0
	kvBpe := bpeFromBits(kvQuant)
	weightsBytes := float64(m.Params) * bpe
	weightsGB := weightsBytes / GiB
	overheadGB := weightsGB * overheadRatio

	// KV-кэш растёт до полной длины последовательности (промпт + ответ),
	// с поправками на MLA и sliding-window (см. kvPerSeqBytes).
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

	maxBatch := maxBatchForVRAM(gpu, tp, weightsGB, overheadGB, kvGB)
	if gpu.VRAMGB <= 0 || workingBatch < 1 || workingBatch > maxBatch {
		return modelSizing{}
	}

	// MoE: FLOPs префилла — по активным параметрам, VRAM — по полным весам.
	ttftParams := float64(m.Params)
	if m.ActiveParams > 0 && m.ActiveParams < m.Params {
		ttftParams = float64(m.ActiveParams)
	}

	ttftSec := calcPrefillTime(ttftParams, ctxLen, tp, tflops)

	// Decode-трафик шага (байты на всю реплику): dense читает все веса каждый
	// шаг; MoE — shared-часть + только затронутых экспертов, доля которых
	// растёт с батчем: 1-(1-k/E)^B (при больших батчах приближается к dense).
	// B=1 читает ровно активные параметры — физика A3B-моделей.
	readStepBytes := func(batch float64) float64 {
		read := weightsBytes + kvBytes*batch
		if m.SharedParams > 0 && m.NumExperts > 0 && m.ExpertsPerTok > 0 && m.ExpertsPerTok < m.NumExperts {
			sharedBytes := float64(m.SharedParams) * bpe
			routedBytes := math.Max(weightsBytes-sharedBytes, 0)
			touchedFrac := 1.0 - math.Pow(1.0-float64(m.ExpertsPerTok)/float64(m.NumExperts), batch)
			read = sharedBytes + routedBytes*touchedFrac + kvBytes*batch
		}
		return read / float64(tp)
	}
	tpotB1 := decodeTimeFromRead(tp, bw, readStepBytes(1))

	tpotSec := decodeTimeFromRead(tp, bw, readStepBytes(float64(workingBatch)))
	latencySec := ttftSec + outputTokens*tpotSec
	rpsPerReplica := float64(workingBatch) / latencySec
	if rpsPerReplica <= 0 {
		rpsPerReplica = 1
	}

	replicas := int(math.Ceil(targetRPS / rpsPerReplica))
	if replicas < 1 {
		replicas = 1
	}

	// Параллелизм запросов — следствие модели (закон Литтла):
	// активные реплики не превышают доступные.
	concurrency := int(math.Ceil(targetRPS * latencySec))
	active := int(math.Ceil(float64(concurrency) / float64(workingBatch)))
	if active > replicas {
		active = replicas
	}
	if active < 1 {
		active = 1
	}

	perGpuWeights := weightsGB / float64(tp)
	perGpuOverhead := overheadGB / float64(tp)
	perGpuKV := kvGB * float64(workingBatch) / float64(tp)
	vramPerGPU := perGpuWeights + perGpuKV + perGpuOverhead

	return modelSizing{
		tp:             tp,
		maxBatch:       maxBatch,
		workingBatch:   workingBatch,
		replicas:       replicas,
		ttftSec:        ttftSec,
		tpotSec:        tpotSec,
		tpotB1Sec:      tpotB1,
		latencySec:     latencySec,
		rpsPerReplica:  rpsPerReplica,
		rpsCapacity:    float64(active) * rpsPerReplica,
		streamTPS:      1.0 / tpotSec,
		totalTPS:       float64(active*workingBatch) / tpotSec,
		perGpuWeights:  perGpuWeights,
		perGpuKV:       perGpuKV,
		perGpuOverhead: perGpuOverhead,
		vramPerGPU:     vramPerGPU,
		vramUtilPct:    vramPerGPU / gpu.VRAMGB * 100.0,
		totalWeightsGB: weightsGB,
		neededGPUs:     tp * replicas,
	}
}

// clampToBudget — урезание конфигурации под бюджет GPU: ёмкость кластера
// пересчитывается по фактически доступным репликам (разрыв RPS — честно).
func clampToBudget(s modelSizing, budgetReplicas int, targetRPS float64) modelSizing {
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
	s.totalTPS = float64(active*s.workingBatch) / s.tpotSec
	s.neededGPUs = s.replicas * s.tp
	return s
}

// buildStrategy — поэтапный план внедрения под заданный RPS: от одной реплики
// до целевой конфигурации, с ценой масштабирования (GPU на 1 RPS) и вариантами
// закрытия разрыва при ограниченном бюджете.
func buildStrategy(m LLMModel, s modelSizing, targetRPS float64, tp, maxGpus int) ([]string, float64) {
	gpusPerRps := float64(tp) / s.rpsPerReplica
	neededReplicas := int(math.Ceil(targetRPS / s.rpsPerReplica))
	neededGPUs := neededReplicas * tp

	st := []string{
		fmt.Sprintf("Этап 1: 1 реплика (TP=%d, %d GPU) ≈ %.1f RPS при latency %.1f c (рабочий батч %d).",
			tp, tp, s.rpsPerReplica, s.latencySec, s.workingBatch),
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
	st = append(st, fmt.Sprintf(
		"Масштабирование: +1 реплика = +%d GPU и +≈%.1f RPS (цена ≈ %.1f GPU на 1 RPS).",
		tp, s.rpsPerReplica, gpusPerRps))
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

// kvPerSeqBytes — KV-кэш одного запроса с учётом архитектуры внимания:
//   - MLA (DeepSeek): латент kv_lora_rank + rope на токен на слой, K/V слиты — без ×2;
//   - Sliding-window (Gemma): оконные слои хранят min(window, seq) токенов;
//   - классическое MHA/GQA: 2·L·kv_heads·head_dim·seq.
//
// Слой-токены считаются явно: layerTokens = full·seq + windowed·min(w, seq) —
// подстановка effSeq вместо seq в формулу с множителем L ошибочно давала L·effSeq.
func kvPerSeqBytes(m LLMModel, totalSeqLen, kvBpe float64) float64 {
	if m.MlaKvPerToken > 0 {
		return float64(m.Layers) * float64(m.MlaKvPerToken) * totalSeqLen * kvBpe
	}
	attnLayers, windowedLayers := attentionLayerSplit(m)
	layerTokens := float64(attnLayers) * totalSeqLen
	if windowedLayers > 0 {
		layerTokens += float64(windowedLayers) * math.Min(float64(m.SlidingWindow), totalSeqLen)
	}
	return 2.0 * float64(m.KVHeads) * float64(m.HeadDim) * layerTokens * kvBpe
}

// attentionLayerSplit — сколько слоёв держат растущий с контекстом KV-кэш и
// сколько из них ограничены окном sliding-window.
//
//   - Sliding-window (Gemma): full_attention слои хранят всю последовательность,
//     остальные — min(window, seq);
//   - гибрид с линейными слоями (Qwen3-Next/GatedDeltaNet, Mamba-подобные):
//     классический KV есть только у full_attention слоёв, линейные держат
//     фиксированное рекуррентное состояние — оно не растёт с контекстом и здесь
//     не моделируется (см. hasHybridLinearAttention), поэтому берётся нулевым;
//   - dense/MHA/GQA (FullAttnLayers = 0 или = Layers): KV у всех слоёв.
func attentionLayerSplit(m LLMModel) (attnLayers, windowedLayers int) {
	if m.FullAttnLayers > 0 && m.FullAttnLayers < m.Layers {
		if m.SlidingWindow > 0 {
			return m.FullAttnLayers, m.Layers - m.FullAttnLayers
		}
		return m.FullAttnLayers, 0
	}
	return m.Layers, 0
}

// hasHybridLinearAttention — линейные (рекуррентные) слои вместо оконного
// внимания: KV-кэш растёт с контекстом только у full-attention слоёв.
func hasHybridLinearAttention(m LLMModel) bool {
	return m.MlaKvPerToken == 0 && m.SlidingWindow == 0 &&
		m.FullAttnLayers > 0 && m.FullAttnLayers < m.Layers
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
		l = append(l, "Рекуррентное состояние линейных слоёв не моделируется.")
	}
	return l
}

// infeasibleReason — физическая причина, почему не подошла ни одна топология:
// даже при максимальном TP=8 веса и минимальный KV (batch 1) не помещаются.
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

// bpeFromBits — байт на элемент для битности квантования.
func bpeFromBits(bits int) float64 { return float64(bits) / 8.0 }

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
// кластере TP GPU с эффективностью MFU и потерями NCCL (tpEff).
func calcPrefillTime(params, promptTokens float64, tp int, gpuTFlops float64) float64 {
	flops := 2.0 * params * promptTokens
	effectiveTFlops := float64(tp) * gpuTFlops * 1e12 * computeEfficiency * tpEff(tp)
	if effectiveTFlops <= 0 {
		return 0
	}
	return flops / effectiveTFlops
}

// calcDecodeStepTime — время одного шага decode для батча B (memory-bound):
// каждая GPU реплики читает свой кусок весов и свой кусок KV всех B
// последовательностей с эффективной bandwidth (MBU и потери NCCL).
func calcDecodeStepTime(tp, batch int, bwGBs, weightsBytes, kvPerSeqBytes float64) float64 {
	readBytesPerGPU := (weightsBytes / float64(tp)) + (kvPerSeqBytes * float64(batch) / float64(tp))
	return decodeTimeFromRead(tp, bwGBs, readBytesPerGPU)
}

// decodeTimeFromRead — шаг decode по фактическому трафику чтения на GPU
// (MoE читает только затронутых экспертов — см. sizeModel.readStepBytes).
func decodeTimeFromRead(tp int, bwGBs, readBytesPerGPU float64) float64 {
	effectiveBandwidthBytesSec := bwGBs * GiB * memEfficiency * tpEff(tp)
	if effectiveBandwidthBytesSec <= 0 || readBytesPerGPU <= 0 {
		return 0
	}
	return readBytesPerGPU / effectiveBandwidthBytesSec
}

// maxBatchForVRAM — сколько одновременных запросов (B) влезает в VRAM реплики
// из TP GPU с запасом vramSafetyMargin (90%): активации, фрагментация и пик
// PagedAttention не должны приводить к OOM на ровном месте.
func maxBatchForVRAM(g GpuHardware, tp int, weightsGB, overheadGB, kvPerSeqGB float64) int {
	usableVRAM := g.VRAMGB*vramSafetyMargin - ((weightsGB + overheadGB) / float64(tp))
	if usableVRAM <= 0 || kvPerSeqGB <= 0 {
		return 0
	}
	kvPerGPU := kvPerSeqGB / float64(tp)
	return int(math.Floor(usableVRAM / kvPerGPU))
}

// isConsumerGPU — потребительские GPU без NVLink: TP≥2 упирается в PCIe.
func isConsumerGPU(name string) bool {
	l := strings.ToLower(name)
	return strings.Contains(l, "3090") || strings.Contains(l, "4090") || strings.Contains(l, "5090")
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
