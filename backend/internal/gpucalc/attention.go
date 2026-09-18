package gpucalc

import "math"

// AttentionStrategy — стратегия внимания (Strategy Pattern): инкапсулирует
// формулу KV-кэша конкретной архитектуры. Все величины — байты на один запрос.
type AttentionStrategy interface {
	// Name — идентификатор стратегии (тексты стратегии внедрения, отладка).
	Name() string
	// BytesPerToken — байты KV на один токен по растущим с контекстом слоям.
	BytesPerToken(kvBpe float64) float64
	// EffectiveKVTokens — эффективное число слой-токенов при длине seqLen (целое).
	EffectiveKVTokens(seqLen int) float64
	// StaticStateBytes — константное рекуррентное состояние, не растёт с seq.
	StaticStateBytes(kvBpe float64) float64
}

// kvBytesFor — KV-кэш запроса: базовый размер × слой-токены + константный
// стейт линейных слоёв. seqLen — целое (токены).
func kvBytesFor(s AttentionStrategy, seqLen int, kvBpe float64) float64 {
	return s.BytesPerToken(kvBpe)*s.EffectiveKVTokens(seqLen) + s.StaticStateBytes(kvBpe)
}

// StandardGQAStrategy — Llama/Mistral/Qwen dense (MHA/GQA):
// BytesPerToken = 2·L·kv_heads·head_dim, EffectiveKVTokens(seq) = seq.
type StandardGQAStrategy struct{ Layers, KVHeads, HeadDim int }

func (s StandardGQAStrategy) Name() string { return "standard_gqa" }

func (s StandardGQAStrategy) BytesPerToken(kvBpe float64) float64 {
	return 2.0 * float64(s.Layers) * float64(s.KVHeads) * float64(s.HeadDim) * kvBpe
}

func (s StandardGQAStrategy) EffectiveKVTokens(seqLen int) float64 { return float64(seqLen) }

func (s StandardGQAStrategy) StaticStateBytes(kvBpe float64) float64 { return 0 }

// SlidingWindowStrategy — Gemma 2/3, Mistral NeMo: чередование слоёв
// L_full (полный контекст) и L_win (окно W):
// KV(seq) = 2·kvH·hd·kvBpe·(L_full·seq + L_win·min(seq, W)).
type SlidingWindowStrategy struct {
	FullLayers, WindowedLayers, Window, KVHeads, HeadDim int
}

func (s SlidingWindowStrategy) Name() string { return "sliding_window" }

func (s SlidingWindowStrategy) BytesPerToken(kvBpe float64) float64 {
	return 2.0 * float64(s.KVHeads) * float64(s.HeadDim) * kvBpe
}

func (s SlidingWindowStrategy) EffectiveKVTokens(seqLen int) float64 {
	return float64(s.FullLayers)*float64(seqLen) +
		float64(s.WindowedLayers)*math.Min(float64(s.Window), float64(seqLen))
}

func (s SlidingWindowStrategy) StaticStateBytes(kvBpe float64) float64 { return 0 }

// MultiHeadLatentAttentionStrategy — DeepSeek V2/V3: латент
// (kv_lora_rank + qk_rope_head_dim) на токен на слой, K и V слиты (без ×2).
type MultiHeadLatentAttentionStrategy struct{ Layers, LatentPerToken int }

func (s MultiHeadLatentAttentionStrategy) Name() string { return "mla" }

func (s MultiHeadLatentAttentionStrategy) BytesPerToken(kvBpe float64) float64 {
	return float64(s.Layers) * float64(s.LatentPerToken) * kvBpe
}

func (s MultiHeadLatentAttentionStrategy) EffectiveKVTokens(seqLen int) float64 {
	return float64(seqLen)
}

func (s MultiHeadLatentAttentionStrategy) StaticStateBytes(kvBpe float64) float64 {
	return 0
}

// LinearHybridStrategy — Qwen3-Next/GatedDeltaNet, Jamba: классический KV
// только у L_full слоёв; линейные слои держат константное рекуррентное
// состояние (StatePerLayer элементов, 0 = не моделируется):
// KV(seq) = 2·L_full·kvH·hd·seq·kvBpe + StaticStateSize.
type LinearHybridStrategy struct {
	FullLayers, LinearLayers, KVHeads, HeadDim, StatePerLayer int
}

func (s LinearHybridStrategy) Name() string { return "linear_hybrid" }

func (s LinearHybridStrategy) BytesPerToken(kvBpe float64) float64 {
	return 2.0 * float64(s.FullLayers) * float64(s.KVHeads) * float64(s.HeadDim) * kvBpe
}

func (s LinearHybridStrategy) EffectiveKVTokens(seqLen int) float64 { return float64(seqLen) }

func (s LinearHybridStrategy) StaticStateBytes(kvBpe float64) float64 {
	return float64(s.LinearLayers) * float64(s.StatePerLayer) * kvBpe
}

// attentionStrategyFor — выбор стратегии по заполненности архитектуры
// (приоритет: MLA → SWA-чередование → линейный гибрид → dense/MHA/GQA).
func attentionStrategyFor(m LLMModel) AttentionStrategy {
	if m.MlaKvPerToken > 0 {
		return MultiHeadLatentAttentionStrategy{Layers: m.Layers, LatentPerToken: m.MlaKvPerToken}
	}
	attn, windowed := attentionLayerSplit(m)
	if windowed > 0 {
		return SlidingWindowStrategy{
			FullLayers: attn, WindowedLayers: windowed, Window: m.SlidingWindow,
			KVHeads: m.KVHeads, HeadDim: m.HeadDim,
		}
	}
	if m.FullAttnLayers > 0 && m.FullAttnLayers < m.Layers {
		return LinearHybridStrategy{
			FullLayers: m.FullAttnLayers, LinearLayers: m.Layers - m.FullAttnLayers,
			KVHeads: m.KVHeads, HeadDim: m.HeadDim, StatePerLayer: m.LinearStatePerLayer,
		}
	}
	return StandardGQAStrategy{Layers: m.Layers, KVHeads: m.KVHeads, HeadDim: m.HeadDim}
}

// attentionLayerSplit — сколько слоёв держат растущий с контекстом KV-кэш и
// сколько из них ограничены окном sliding-window.
//
//   - Sliding-window (Gemma): full_attention слои хранят всю последовательность,
//     остальные — min(window, seq);
//   - гибрид с линейными слоями (Qwen3-Next/GatedDeltaNet, Mamba-подобные):
//     классический KV есть только у full_attention слоёв, линейные держат
//     фиксированное рекуррентное состояние — оно не растёт с контекстом
//     (см. LinearHybridStrategy.StaticStateBytes и hasHybridLinearAttention);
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

// kvPerSeqBytes — KV-кэш одного запроса: делегирование выбранной стратегии.
// Слой-токены считаются явно (full·seq + windowed·min(w, seq)) — подстановка
// effSeq вместо seq в формулу с множителем L ошибочно давала L·effSeq.
func kvPerSeqBytes(m LLMModel, totalSeqLen, kvBpe float64) float64 {
	return kvBytesFor(attentionStrategyFor(m), int(totalSeqLen), kvBpe)
}
