package gpucalc

import (
	"testing"
)

// TestParseHFURL — полный URL, домен без схемы, сокращённая запись owner/model.
func TestParseHFURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://huggingface.co/Qwen/Qwen3-30B-A3B", "Qwen/Qwen3-30B-A3B"},
		{"huggingface.co/meta-llama/Llama-3-8B", "meta-llama/Llama-3-8B"},
		{"Qwen/Qwen3-30B-A3B", "Qwen/Qwen3-30B-A3B"},
		{"https://huggingface.co/Qwen/Qwen3-30B-A3B/", "Qwen/Qwen3-30B-A3B"},
	}
	for _, c := range cases {
		if got := parseHFURL(c.in); got != c.want {
			t.Errorf("parseHFURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, bad := range []string{"", "justname"} {
		if got := parseHFURL(bad); got != "" {
			t.Errorf("parseHFURL(%q) = %q, want empty", bad, got)
		}
	}
}

// TestParseConfigNumParams — num_parameters из config.json распознаётся
// (приоритет над байтами safetensors проверяется в ImportFromHF).
func TestParseConfigNumParams(t *testing.T) {
	body := []byte(`{"num_hidden_layers":32,"hidden_size":4096,"num_attention_heads":32,"num_key_value_heads":8,"num_parameters":8000000000}`)
	cfg, err := parseConfigBytes(body)
	if err != nil {
		t.Fatalf("parseConfigBytes: %v", err)
	}
	if cfg.NumParams == nil || *cfg.NumParams != 8000000000 {
		t.Fatalf("num_parameters не распознан: %+v", cfg.NumParams)
	}
}

// TestParseConfigMoETextConfig — MoE-модели (Qwen3) прячут архитектуру в text_config.
func TestParseConfigMoETextConfig(t *testing.T) {
	body := []byte(`{"architectures":["Qwen3MoeForCausalLM"],"text_config":{"num_hidden_layers":48,"hidden_size":2048,"num_attention_heads":32,"num_key_value_heads":4,"head_dim":128}}`)
	cfg, err := parseConfigBytes(body)
	if err != nil {
		t.Fatalf("parseConfigBytes: %v", err)
	}
	if cfg.NumHiddenLayers == nil || *cfg.NumHiddenLayers != 48 {
		t.Errorf("text_config.num_hidden_layers не смержён: %+v", cfg.NumHiddenLayers)
	}
	if cfg.HiddenSize == nil || *cfg.HiddenSize != 2048 {
		t.Errorf("text_config.hidden_size не смержён")
	}
	if cfg.NumKeyValueHeads == nil || *cfg.NumKeyValueHeads != 4 {
		t.Errorf("text_config.num_key_value_heads не смержён: %+v", cfg.NumKeyValueHeads)
	}
}

// TestParseConfigGPTJNames — legacy имена полей GPT-J (n_layer/n_embd/n_head).
func TestParseConfigGPTJNames(t *testing.T) {
	body := []byte(`{"n_layer":32,"n_embd":4096,"n_head":32,"n_head_kv":8}`)
	cfg, err := parseConfigBytes(body)
	if err != nil {
		t.Fatalf("parseConfigBytes: %v", err)
	}
	if cfg.NLayer == nil || *cfg.NLayer != 32 {
		t.Errorf("n_layer не распознан: %+v", cfg.NLayer)
	}
	if cfg.NHeadKV == nil || *cfg.NHeadKV != 8 {
		t.Errorf("n_head_kv не распознан: %+v", cfg.NHeadKV)
	}
}

// TestParseConfigGemmaSWA — Gemma: sliding_window и layer_types в text_config
// (живой случай google/gemma-*: окно 1024, часть слоёв full-attention).
func TestParseConfigGemmaSWA(t *testing.T) {
	body := []byte(`{"architectures":["Gemma4ForConditionalGeneration"],"text_config":{"num_hidden_layers":60,"hidden_size":5376,"num_attention_heads":32,"num_key_value_heads":16,"head_dim":256,"sliding_window":1024,"layer_types":["sliding_attention","full_attention","sliding_attention"]}}`)
	cfg, err := parseConfigBytes(body)
	if err != nil {
		t.Fatalf("parseConfigBytes: %v", err)
	}
	if cfg.SlidingWindow == nil || *cfg.SlidingWindow != 1024 {
		t.Errorf("text_config.sliding_window не смержён: %+v", cfg.SlidingWindow)
	}
	if len(cfg.LayerTypes) != 3 {
		t.Errorf("text_config.layer_types не смержён: %d элементов", len(cfg.LayerTypes))
	}
}

// TestParseConfigMLA — DeepSeek: kv_lora_rank и qk_rope_head_dim
// (MLA-латент: 512 + 64 = 576 эл./токен/слой).
func TestParseConfigMLA(t *testing.T) {
	body := []byte(`{"num_hidden_layers":61,"hidden_size":7168,"num_attention_heads":128,"num_key_value_heads":128,"kv_lora_rank":512,"qk_rope_head_dim":64}`)
	cfg, err := parseConfigBytes(body)
	if err != nil {
		t.Fatalf("parseConfigBytes: %v", err)
	}
	if cfg.KvLoraRank == nil || *cfg.KvLoraRank != 512 {
		t.Errorf("kv_lora_rank не распознан: %+v", cfg.KvLoraRank)
	}
	if cfg.QkRopeHeadDim == nil || *cfg.QkRopeHeadDim != 64 {
		t.Errorf("qk_rope_head_dim не распознан: %+v", cfg.QkRopeHeadDim)
	}
}

// TestParseConfigMoEExperts — Qwen3.6-A3B: num_experts/num_experts_per_tok
// в text_config (256 экспертов, 8 на токен) — вход MoE-модели decode.
func TestParseConfigMoEExperts(t *testing.T) {
	body := []byte(`{"architectures":["Qwen3MoeForCausalLM"],"text_config":{"num_hidden_layers":40,"hidden_size":2048,"num_attention_heads":32,"num_key_value_heads":2,"head_dim":256,"num_experts":256,"num_experts_per_tok":8}}`)
	cfg, err := parseConfigBytes(body)
	if err != nil {
		t.Fatalf("parseConfigBytes: %v", err)
	}
	if cfg.NumExperts == nil || *cfg.NumExperts != 256 {
		t.Errorf("text_config.num_experts не смержён: %+v", cfg.NumExperts)
	}
	if cfg.NumExpertsPerTok == nil || *cfg.NumExpertsPerTok != 8 {
		t.Errorf("text_config.num_experts_per_tok не смержён: %+v", cfg.NumExpertsPerTok)
	}
}
// TestFullAttnLayersFromLayerTypes — гибрид без sliding_window (Qwen3-Next,
// GatedDeltaNet) обязан отдавать число full-attention слоёв из layer_types:
// без этого KV-кэш считался по всем слоям (завышение в разы).
func TestFullAttnLayersFromLayerTypes(t *testing.T) {
	hybrid := make([]string, 0, 64)
	for i := 0; i < 64; i++ {
		if i%4 == 0 {
			hybrid = append(hybrid, "full_attention")
		} else {
			hybrid = append(hybrid, "linear_attention")
		}
	}
	if got := fullAttnLayersFromLayerTypes(hybrid); got != 16 {
		t.Errorf("гибрид: got %d, want 16", got)
	}
	if got := fullAttnLayersFromLayerTypes(nil); got != 0 {
		t.Errorf("без layer_types: got %d, want 0 (фолбэк — все слои полные)", got)
	}
	if got := fullAttnLayersFromLayerTypes([]string{"full_attention", "sliding_attention"}); got != 1 {
		t.Errorf("SWA-конфиг: got %d, want 1", got)
	}
}
