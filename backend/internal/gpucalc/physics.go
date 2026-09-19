package gpucalc

import (
	"math"
	"strings"
)

// bpeFromBits — байты на элемент для битности квантования.
func bpeFromBits(bits int) float64 { return float64(bits) / 8.0 }

// calcPrefillTime — время префилла (compute-bound): 2·Params·Ctx FLOPs на
// кластере TP×PP GPU с эффективностью MFU, потерями NCCL (tpEff) и пузырём
// конвейера 1F1B (ppEff). Для MoE передаётся Params = активные параметры.
func calcPrefillTime(params, promptTokens float64, tp, pp int, gpuTFlops float64) float64 {
	flops := 2.0 * params * promptTokens
	effectiveTFlops := float64(tp*pp) * gpuTFlops * 1e12 * computeEfficiency * tpEff(tp) * ppEff(pp)
	if effectiveTFlops <= 0 {
		return 0
	}
	return flops / effectiveTFlops
}

// decodeTimeFromRead — шаг decode по фактическому трафику чтения на GPU.
// Bandwidth задаётся каталогом в десятичных ГБ/с: ГБ/с → байт/с = ×10⁹
// (маркетинговые ГБ/с — десятичные единицы; прежний ×1024³ завышал скорость
// decode на 7.4%).
func decodeTimeFromRead(tp, pp int, bwGBs, readBytesPerGPU float64) float64 {
	effectiveBandwidthBytesSec := bwGBs * 1e9 * memEfficiency * tpEff(tp)
	if effectiveBandwidthBytesSec <= 0 || readBytesPerGPU <= 0 {
		return 0
	}
	return readBytesPerGPU / effectiveBandwidthBytesSec
}

// calcDecodeStepTime — время одного шага decode для батча B (memory-bound):
// каждая GPU реплики читает свой кусок весов и свой кусок KV всех B
// последовательностей; TP×PP шардит и веса, и KV (PP — по стадиям конвейера).
func calcDecodeStepTime(tp, pp, batch int, bwGBs, weightsBytes, kvPerSeqBytes float64) float64 {
	readBytesPerGPU := (weightsBytes + kvPerSeqBytes*float64(batch)) / float64(tp*pp)
	return decodeTimeFromRead(tp, pp, bwGBs, readBytesPerGPU)
}

// maxBatchForVRAM — сколько одновременных запросов (B) влезает в VRAM реплики
// из TP×PP GPU с запасом vramSafetyMargin (90%): активации, фрагментация и пик
// PagedAttention не должны приводить к OOM на ровном месте.
func maxBatchForVRAM(g GpuHardware, tp, pp int, weightsGB, overheadGB, kvPerSeqGB float64) int {
	shard := float64(tp * pp)
	usableVRAM := g.VRAMGB*vramSafetyMargin - (weightsGB+overheadGB)/shard
	if usableVRAM <= 0 || kvPerSeqGB <= 0 {
		return 0
	}
	kvPerGPU := kvPerSeqGB / shard
	return int(math.Floor(usableVRAM / kvPerGPU))
}

// latencyGuardrailSec — жёсткий кап задержки кандидата, когда пользователь не
// задал SLA: профиль «latency» = интерактивный чат (10 c), «throughput» =
// RAG/батч (20 c). Пользовательский SLA остаётся мягким критерием
// (betterSizing + SoL-гейт), поэтому возвращает 0 = без капа.
func latencyGuardrailSec(mode string, userSLA float64) float64 {
	if userSLA > 0 {
		return 0
	}
	if mode == "latency" {
		return defaultLatencyGuardrailSec
	}
	return defaultThroughputGuardrailSec
}

// batchKnee — knee of throughput: прирост RPS реплики < 3% при росте задержки
// > 15% — маржинальная полезность батча исчерпана, больший батч отбрасывается.
func batchKnee(prevRpsPerReplica, prevLatencySec, rpsPerReplica, latencySec float64) bool {
	if prevRpsPerReplica <= 0 || prevLatencySec <= 0 {
		return false
	}
	rpsGain := (rpsPerReplica - prevRpsPerReplica) / prevRpsPerReplica
	latencyGrowth := (latencySec - prevLatencySec) / prevLatencySec
	return rpsGain < kneeMinRPSGain && latencyGrowth > kneeMaxLatencyGrowth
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
