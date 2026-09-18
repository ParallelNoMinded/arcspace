package gpucalc

import (
	"math"
	"testing"
)

// ═══════════ DoD-1: MoE-префилл по активным параметрам ═══════════

// Test_Qwen3_6_A3B_MoE_Prefill — MoE 36B/3B active, ctx 8192, TP=2 A100:
// TTFT обязан быть ≤ 300 мс (dense-подсчёт давал ≈2.6 с). Префилл считается
// по ActiveParams, а не по полным весам.
func Test_Qwen3_6_A3B_MoE_Prefill(t *testing.T) {
	r := CalculateSizing(v41Req("throughput"), []LLMModel{qwen36A3B}, []GpuHardware{a100GPU})[0]
	if r.TensorParallel != 2 {
		t.Fatalf("TP = %d, want 2", r.TensorParallel)
	}
	if r.TTFTSec > 0.3 {
		t.Errorf("TTFT = %.3f c, want <= 0.3 (префилл по активным 3.07B)", r.TTFTSec)
	}
	if r.TTFTSec <= 0 {
		t.Errorf("TTFT = %.3f c, должен быть положительным", r.TTFTSec)
	}
}

// ═══════════ DoD-2: SWA-окно сокращает KV-кэш ═══════════

// Test_Gemma_SWA_KVCache — 60 слоёв (10 full / 50 оконных, схема Gemma 5:1),
// окно 4096, seq 8192: слой-токены 10·8192 + 50·4096 = 286720 против
// классических 60·8192 = 491520 → KV меньше MHA на 41.7%.
// NOTE: коридор ТЗ «20–35%» справедлив для сбалансированного сплита 1:1
// (при 30/30 экономия 25%); для 5:1 экономия больше — фиксируем точную формулу.
func Test_Gemma_SWA_KVCache(t *testing.T) {
	m := LLMModel{Layers: 60, KVHeads: 16, HeadDim: 256, SlidingWindow: 4096, FullAttnLayers: 10}
	dense := m
	dense.SlidingWindow, dense.FullAttnLayers = 0, 0
	const seq = 8192.0
	kvSWA := kvPerSeqBytes(m, seq, 2.0)
	kvMHA := kvPerSeqBytes(dense, seq, 2.0)
	wantSWA := 2.0 * 16 * 256 * (10*8192 + 50*4096) * 2.0
	if math.Abs(kvSWA-wantSWA) > 1 {
		t.Errorf("KV SWA = %.0f, want %.0f", kvSWA, wantSWA)
	}
	ratio := kvSWA / kvMHA
	if ratio < 0.58 || ratio > 0.59 {
		t.Errorf("KV SWA/MHA = %.4f, want ≈0.5833 (экономия 41.7%%)", ratio)
	}
}

// ═══════════ DoD-3: MLA-компрессия ═══════════

// Test_DeepSeek_MLA_Compression — 61 слой, kv_lora_rank 512 + rope 64:
// 68.6 КБ/токен при FP16-KV (коридор ТЗ 50–70 КБ) и сжатие ≥40× против
// классического MHA-бейзлайна 128 kv_heads × head_dim 128.
func Test_DeepSeek_MLA_Compression(t *testing.T) {
	mla := LLMModel{Layers: 61, KVHeads: 128, HeadDim: 128, MlaKvPerToken: 576}
	classic := LLMModel{Layers: 61, KVHeads: 128, HeadDim: 128}
	const seq = 8192.0
	mlaPerToken := kvPerSeqBytes(mla, 1.0, 2.0)
	if mlaPerToken < 50*1024 || mlaPerToken > 70*1024 {
		t.Errorf("MLA KV/токен = %.0f B, want в [51200, 71680] (68.6 КБ)", mlaPerToken)
	}
	compression := kvPerSeqBytes(classic, seq, 2.0) / kvPerSeqBytes(mla, seq, 2.0)
	if compression < 40 {
		t.Errorf("MLA сжатие = %.1f×, want >= 40×", compression)
	}
}

// ═══════════ DoD-5: тождество сквозного потока ═══════════

// Test_TotalTPS_Consistency — TotalOutputTPS ≡ clusterRPS · OutTokens:
// сквозной поток учитывает простой на префилле (старая формула B·replicas/TPOT
// завышала поток, игнорируя TTFT).
func Test_TotalTPS_Consistency(t *testing.T) {
	for _, mode := range []string{"latency", "throughput"} {
		r := CalculateSizing(v41Req(mode), []LLMModel{qwen36A3B}, []GpuHardware{a100GPU})[0]
		if !r.Feasible {
			t.Fatalf("%s: конфигурация должна быть допустимой: %s", mode, r.Reason)
		}
		want := r.RPSCapacity * 512
		diff := math.Abs(r.TotalTokensPerSec - want)
		// Допуск на округление полей DTO (RPS до 2 знаков → ≤0.005·512).
		if diff > 3.0 {
			t.Errorf("%s: TotalTokensPerSec %.1f != RPS·Out %.1f (diff %.2f)",
				mode, r.TotalTokensPerSec, want, diff)
		}
	}
}

// ═══════════ Единицы: десятичная bandwidth ═══════════

// Test_DecodeBandwidthDecimal — BW каталога в десятичных ГБ/с: 1000 ГБ/с →
// 1·10¹² байт/с; с MBU 0.65 чтение 6.5·10¹¹ байт занимает ровно 1 c.
// (Прежний пересчёт через ×1024³ завышал скорость decode на 7.4%.)
func Test_DecodeBandwidthDecimal(t *testing.T) {
	got := decodeTimeFromRead(1, 1, 1000, 1000e9*memEfficiency)
	if math.Abs(got-1.0) > 1e-9 {
		t.Errorf("decodeTimeFromRead = %.9f c, want 1.0", got)
	}
}

// Test_PPEfficiencyTable — ηPP учитывает пузырь конвейера 1F1B.
func Test_PPEfficiencyTable(t *testing.T) {
	if ppEff(1) != 1.0 || ppEff(2) != 0.95 || ppEff(4) != 0.90 {
		t.Errorf("таблица ppEff изменилась: %v", ppEfficiency)
	}
	if !(ppEff(4) < ppEff(2) && ppEff(2) < ppEff(1)) {
		t.Error("ppEff должен монотонно падать с ростом PP")
	}
}
