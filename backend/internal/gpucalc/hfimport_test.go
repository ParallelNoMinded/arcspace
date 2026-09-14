//go:build integration

package gpucalc

import (
	"testing"
)

func TestImportFromHF_Llama32_1B(t *testing.T) {
	// Llama 3.2 1B (non-gated variant)
	result, err := ImportFromHF("https://huggingface.co/unsloth/Llama-3.2-1B-Instruct")
	if err != nil {
		t.Fatalf("Llama import: %v", err)
	}
	t.Logf("Llama: name=%s params=%d layers=%d kv_heads=%d head_dim=%d",
		result.Name, result.Params, result.Layers, result.KVHeads, result.HeadDim)

	if result.Params <= 0 {
		t.Errorf("expected params > 0, got %d", result.Params)
	}
	if result.Layers <= 0 {
		t.Errorf("expected layers > 0, got %d", result.Layers)
	}
	if result.KVHeads <= 0 {
		t.Errorf("expected kv_heads > 0, got %d", result.KVHeads)
	}
	if result.HeadDim <= 0 {
		t.Errorf("expected head_dim > 0, got %d", result.HeadDim)
	}
}

func TestImportFromHF_Mistral(t *testing.T) {
	result, err := ImportFromHF("https://huggingface.co/mistralai/Mistral-7B-v0.3")
	if err != nil {
		t.Fatalf("Mistral import: %v", err)
	}
	t.Logf("Mistral: name=%s params=%d layers=%d kv_heads=%d head_dim=%d",
		result.Name, result.Params, result.Layers, result.KVHeads, result.HeadDim)

	if result.Name != "Mistral-7B-v0.3" {
		t.Errorf("expected name 'Mistral-7B-v0.3', got %q", result.Name)
	}
	if result.Params <= 0 {
		t.Errorf("expected params > 0, got %d", result.Params)
	}
	if result.Layers <= 0 {
		t.Errorf("expected layers > 0, got %d", result.Layers)
	}
	if result.KVHeads <= 0 {
		t.Errorf("expected kv_heads > 0, got %d", result.KVHeads)
	}
	if result.HeadDim <= 0 {
		t.Errorf("expected head_dim > 0, got %d", result.HeadDim)
	}
}

func TestImportFromHF_QwenMoE(t *testing.T) {
	// Qwen3 MoE — has text_config nesting
	result, err := ImportFromHF("https://huggingface.co/Qwen/Qwen3-30B-A3B")
	if err != nil {
		t.Fatalf("Qwen MoE import: %v", err)
	}
	t.Logf("Qwen MoE: name=%s params=%d layers=%d kv_heads=%d head_dim=%d",
		result.Name, result.Params, result.Layers, result.KVHeads, result.HeadDim)

	if result.Name != "Qwen3-30B-A3B" {
		t.Errorf("expected name 'Qwen3-30B-A3B', got %q", result.Name)
	}
	if result.Params <= 0 {
		t.Errorf("expected params > 0, got %d", result.Params)
	}
	if result.Layers <= 0 {
		t.Errorf("expected layers > 0, got %d", result.Layers)
	}
	if result.KVHeads <= 0 {
		t.Errorf("expected kv_heads > 0, got %d", result.KVHeads)
	}
	if result.HeadDim <= 0 {
		t.Errorf("expected head_dim > 0, got %d", result.HeadDim)
	}
	// v4: MoE — активные параметры для TTFT (128 экспертов, 8 на токен).
	if result.ActiveParams <= 0 {
		t.Errorf("expected active_params > 0 (MoE), got %d", result.ActiveParams)
	}
	if result.ActiveParams >= result.Params/2 {
		t.Errorf("active_params = %d должен быть заметно меньше полных %d", result.ActiveParams, result.Params)
	}
}

func TestImportFromHF_Phi4(t *testing.T) {
	result, err := ImportFromHF("https://huggingface.co/microsoft/Phi-4-mini-instruct")
	if err != nil {
		t.Fatalf("Phi-4 import: %v", err)
	}
	t.Logf("Phi-4: name=%s params=%d layers=%d kv_heads=%d head_dim=%d",
		result.Name, result.Params, result.Layers, result.KVHeads, result.HeadDim)

	if result.Name != "Phi-4-mini-instruct" {
		t.Errorf("expected name 'Phi-4-mini-instruct', got %q", result.Name)
	}
	if result.Params <= 0 {
		t.Errorf("expected params > 0, got %d", result.Params)
	}
	if result.Layers <= 0 {
		t.Errorf("expected layers > 0, got %d", result.Layers)
	}
	if result.KVHeads <= 0 {
		t.Errorf("expected kv_heads > 0, got %d", result.KVHeads)
	}
	if result.HeadDim <= 0 {
		t.Errorf("expected head_dim > 0, got %d", result.HeadDim)
	}
}

func TestImportFromHF_DeepSeekV3(t *testing.T) {
	// DeepSeek-V3 uses different field names (n_layer, n_embd, n_head, n_head_kv)
	result, err := ImportFromHF("https://huggingface.co/deepseek-ai/DeepSeek-V3-0324")
	if err != nil {
		t.Fatalf("DeepSeek import: %v", err)
	}
	t.Logf("DeepSeek: name=%s params=%d layers=%d kv_heads=%d head_dim=%d",
		result.Name, result.Params, result.Layers, result.KVHeads, result.HeadDim)

	if result.Name != "DeepSeek-V3-0324" {
		t.Errorf("expected name 'DeepSeek-V3-0324', got %q", result.Name)
	}
	if result.Params <= 0 {
		t.Errorf("expected params > 0, got %d", result.Params)
	}
	if result.Layers <= 0 {
		t.Errorf("expected layers > 0, got %d", result.Layers)
	}
	if result.KVHeads <= 0 {
		t.Errorf("expected kv_heads > 0, got %d", result.KVHeads)
	}
	if result.HeadDim <= 0 {
		t.Errorf("expected head_dim > 0, got %d", result.HeadDim)
	}
	// v4: MLA — латент kv_lora_rank + qk_rope_head_dim (512 + 64 = 576).
	if result.MlaKvPerToken != 576 {
		t.Errorf("expected mla_kv_per_token = 576 (DeepSeek MLA), got %d", result.MlaKvPerToken)
	}
}

// TestImportFromHF_GemmaSWA — Gemma: импорт захватывает sliding_window и
// число full-attention слоёв из layer_types (живой случай регресса 28 GPU).
func TestImportFromHF_GemmaSWA(t *testing.T) {
	result, err := ImportFromHF("https://huggingface.co/google/gemma-4-31B-it")
	if err != nil {
		t.Fatalf("Gemma import: %v", err)
	}
	t.Logf("Gemma: name=%s params=%d layers=%d sliding_window=%d full_attn_layers=%d",
		result.Name, result.Params, result.Layers, result.SlidingWindow, result.FullAttnLayers)

	if result.SlidingWindow != 1024 {
		t.Errorf("expected sliding_window = 1024, got %d", result.SlidingWindow)
	}
	if result.FullAttnLayers <= 0 || result.FullAttnLayers >= result.Layers {
		t.Errorf("expected 0 < full_attn_layers < layers (%d), got %d", result.Layers, result.FullAttnLayers)
	}
}

func TestImportFromHF_GatedModel(t *testing.T) {
	_, err := ImportFromHF("https://huggingface.co/meta-llama/Llama-3.2-1B")
	if err == nil {
		t.Fatal("expected error for gated model, got nil")
	}
	t.Logf("Gated model error: %v", err)
}

func TestImportFromHF_InvalidURL(t *testing.T) {
	_, err := ImportFromHF("https://huggingface.co/this-does-not-exist-12345")
	if err == nil {
		t.Fatal("expected error for non-existent model, got nil")
	}
	t.Logf("Expected error: %v", err)
}

func TestImportFromHF_MalformedURL(t *testing.T) {
	_, err := ImportFromHF("not-a-url")
	if err == nil {
		t.Fatal("expected error for malformed URL, got nil")
	}
}
