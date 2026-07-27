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
