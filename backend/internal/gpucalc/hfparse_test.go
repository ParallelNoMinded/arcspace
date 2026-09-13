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
