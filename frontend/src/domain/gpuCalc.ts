// Типы GPU-калькулятора: модели, GPU, запросы расчёта и результат сайзинга.
// Вынесено из src/types.ts (E1: сведение типов в domain/).

export interface LLMModel {
  id: string;
  name: string;
  params: number;
  layers: number;
  kv_heads: number;
  head_dim: number;
  url: string;
  default_rps: number;
  default_latency: number;
  default_context_len: number;
  sliding_window: number;
  full_attn_layers: number;
  active_params: number;
  mla_kv_per_token: number;
  num_experts: number;
  experts_per_tok: number;
  shared_params: number;
  linear_state_per_layer: number;
}

export interface GpuHardware {
  id: string;
  name: string;
  vram_gb: number;
  bandwidth_gb_s: number;
  tflops_fp16: number;
  tflops_fp8: number;
}

export interface ModelInput {
  name: string;
  params: number;
  layers: number;
  kv_heads: number;
  head_dim: number;
  url: string;
  default_rps: number;
  default_latency: number;
  default_context_len: number;
  sliding_window?: number;
  full_attn_layers?: number;
  active_params?: number;
  mla_kv_per_token?: number;
  num_experts?: number;
  experts_per_tok?: number;
  shared_params?: number;
  linear_state_per_layer?: number;
}

export interface GpuInput {
  name: string;
  vram_gb: number;
  bandwidth_gb_s: number;
  tflops_fp16: number;
  tflops_fp8: number;
}

export interface CalculateRequest {
  model_ids?: string[];
  target_rps: number;
  context_length: number;
  output_tokens: number;
  quant?: number;
  kv_quant?: number;
  mode?: "latency" | "throughput";
  max_latency_sla?: number;
  max_gpus?: number;
  gpu_hardware_id?: string;
}

export interface SizingResult {
  model_name: string;
  gpu: string;
  total_gpus: number;
  replicas: number;
  tensor_parallel: number;
  pipeline_parallel: number;
  working_batch: number;
  max_batch_by_vram: number;
  ttft_sec: number;
  tpot_sec: number;
  avg_latency_sec: number;
  tokens_per_sec_stream: number;
  rps_capacity: number;
  total_tokens_per_sec: number;
  weights_gb: number;
  kv_cache_gb: number;
  overhead_gb: number;
  total_vram_per_gpu: number;
  vram_capacity_gb: number;
  vram_utilization_pct: number;
  vcpu: number;
  ram_gb: number;
  quant: number;
  kv_quant: number;
  feasible: boolean;
  reason?: string;
  estimate_source?: string;
  limitations?: string[];
  warnings?: string[];
  remediation?: RemediationAdvice;
  gpus_per_rps: number;
  deployment_strategy?: string[];
  quant_alternatives?: QuantAlternative[];
}

// RemediationAdvice (v5) — graceful auto-remediation при feasible=false:
// минимальная рабочая альтернатива (квант/топология) вместо экрана с нулями.
export interface RemediationAdvice {
  min_gpus_needed: number;
  suggested_topology: string;
  quantization_alternative?: string;
  reason: string;
}

export interface QuantAlternative {
  quant: number;
  total_gpus: number;
  replicas: number;
  avg_latency_sec: number;
  tokens_per_sec_stream: number;
  rps_capacity: number;
  fits_budget: boolean;
  sla_ok: boolean;
}
