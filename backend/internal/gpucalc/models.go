package gpucalc

// LLMModel — запись каталога gpu_models. DefaultLatency сохранён для
// совместимости схемы БД/UI; физическая модель v3 его не использует.
// Архитектурные поля v4 (0 = dense с полным вниманием):
// SlidingWindow — окно SWA (Gemma), FullAttnLayers — число full-attention
// слоёв, ActiveParams — активные параметры MoE (для TTFT), MlaKvPerToken —
// размер MLA-латента на токен на слой (DeepSeek: kv_lora+rope).
type LLMModel struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Params         int64   `json:"params"`
	Layers         int     `json:"layers"`
	KVHeads        int     `json:"kv_heads"`
	HeadDim        int     `json:"head_dim"`
	URL            string  `json:"url"`
	DefaultRPS     float64 `json:"default_rps"`
	DefaultLatency float64 `json:"default_latency"`
	DefaultCtxLen  int     `json:"default_context_len"`
	SlidingWindow  int     `json:"sliding_window"`
	FullAttnLayers int     `json:"full_attn_layers"`
	ActiveParams   int64   `json:"active_params"`
	MlaKvPerToken  int     `json:"mla_kv_per_token"`
	NumExperts     int     `json:"num_experts"`
	ExpertsPerTok  int     `json:"experts_per_tok"`
	SharedParams   int64   `json:"shared_params"`
}

// GpuHardware — запись каталога gpu_hardware: память, пропускная способность
// памяти (ГБ/с, decode) и плотность FLOPS (TFLOPS, prefill).
type GpuHardware struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	VRAMGB       float64 `json:"vram_gb"`
	BandwidthGBs float64 `json:"bandwidth_gb_s"`
	TFlopsFP16   float64 `json:"tflops_fp16"`
	TFlopsFP8    float64 `json:"tflops_fp8"`
}

// CalculateRequest — вход расчёта сайзинга. MaxLatencySLA — опциональный
// Speed-of-Light порог (0 = не задан); GPUHardwareID фиксирует конкретную GPU;
// MaxGPUs — бюджет кластера (0 = без лимита; при превышении выдаётся
// конфигурация под бюджет + стратегия внедрения).
type CalculateRequest struct {
	// KVQuant — битность KV-кэша (16/8/4), независимо от кванта весов Quant:
	// FP8-веса + FP16-KV и INT4-веса + FP8-KV физически допустимы.
	// 0 = как Quant (обратная совместимость со старыми запросами).
	KVQuant       int      `json:"kv_quant"`
	ModelIDs      []string `json:"model_ids"`
	TargetRPS     float64  `json:"target_rps"`
	ContextLen    int      `json:"context_length"`
	OutputTokens  int      `json:"output_tokens"`
	Quant         int      `json:"quant"`
	Mode          string   `json:"mode"`
	MaxLatencySLA float64  `json:"max_latency_sla"`
	GPUHardwareID string   `json:"gpu_hardware_id"`
	MaxGPUs       int      `json:"max_gpus"`
}

// QuantAlternative — альтернативная конфигурация при другом квантовании
// (карточка «а если квантовать»).
type QuantAlternative struct {
	Quant              int     `json:"quant"`
	TotalGPUs          int     `json:"total_gpus"`
	Replicas           int     `json:"replicas"`
	AvgLatencySec      float64 `json:"avg_latency_sec"`
	TokensPerSecStream float64 `json:"tokens_per_sec_stream"`
	RPSCapacity        float64 `json:"rps_capacity"`
	FitsBudget         bool    `json:"fits_budget"`
	SlaOk              bool    `json:"sla_ok"`
}

// SizingResult — инженерный отчёт: топология, двухфазная задержка (TTFT +
// decode), пропускная способность кластера и VRAM на одну GPU реплики.
type SizingResult struct {
	ModelName      string `json:"model_name"`
	GPUType        string `json:"gpu"`
	TotalGPUs      int    `json:"total_gpus"`
	Replicas       int    `json:"replicas"`
	TensorParallel int    `json:"tensor_parallel"`
	WorkingBatch   int    `json:"working_batch"`
	MaxBatchByVRAM int    `json:"max_batch_by_vram"`

	TTFTSec            float64 `json:"ttft_sec"`
	TPOTSec            float64 `json:"tpot_sec"`
	AvgLatencySec      float64 `json:"avg_latency_sec"`
	TokensPerSecStream float64 `json:"tokens_per_sec_stream"`
	RPSCapacity        float64 `json:"rps_capacity"`
	TotalTokensPerSec  float64 `json:"total_tokens_per_sec"`

	WeightsGB          float64 `json:"weights_gb"`
	KVCacheGB          float64 `json:"kv_cache_gb"`
	OverheadGB         float64 `json:"overhead_gb"`
	TotalVRAMPerGPU    float64 `json:"total_vram_per_gpu"`
	VRAMCapacityGB     float64 `json:"vram_capacity_gb"`
	VRAMUtilizationPct float64 `json:"vram_utilization_pct"`

	VCPU     int      `json:"vcpu"`
	RAMGB    int      `json:"ram_gb"`
	Quant    int      `json:"quant"`
	KVQuant  int      `json:"kv_quant"`
	Warnings []string `json:"warnings,omitempty"`

	// Стратегия внедрения под заданный RPS (v4).
	DeploymentStrategy []string           `json:"deployment_strategy,omitempty"`
	GpusPerRps         float64            `json:"gpus_per_rps"`
	QuantAlternatives  []QuantAlternative `json:"quant_alternatives,omitempty"`

	// Feasible=false означает, что ни одна топология в пределах VRAM/TP/бюджета
	// не подошла: числовые поля остаются нулевыми и не должны показываться как
	// реальная конфигурация, Reason объясняет физическую причину.
	Feasible       bool     `json:"feasible"`
	Reason         string   `json:"reason,omitempty"`
	EstimateSource string   `json:"estimate_source,omitempty"`
	Limitations    []string `json:"limitations,omitempty"`
}

// ModelInput — payload CRUD gpu_models (и результат HF-import).
type ModelInput struct {
	Name           string  `json:"name"`
	Params         int64   `json:"params"`
	Layers         int     `json:"layers"`
	KVHeads        int     `json:"kv_heads"`
	HeadDim        int     `json:"head_dim"`
	URL            string  `json:"url"`
	DefaultRPS     float64 `json:"default_rps"`
	DefaultLatency float64 `json:"default_latency"`
	DefaultCtxLen  int     `json:"default_context_len"`
	SlidingWindow  int     `json:"sliding_window"`
	FullAttnLayers int     `json:"full_attn_layers"`
	ActiveParams   int64   `json:"active_params"`
	MlaKvPerToken  int     `json:"mla_kv_per_token"`
	NumExperts     int     `json:"num_experts"`
	ExpertsPerTok  int     `json:"experts_per_tok"`
	SharedParams   int64   `json:"shared_params"`
}

// GpuInput — payload CRUD gpu_hardware.
type GpuInput struct {
	Name         string  `json:"name"`
	VRAMGB       float64 `json:"vram_gb"`
	BandwidthGBs float64 `json:"bandwidth_gb_s"`
	TFlopsFP16   float64 `json:"tflops_fp16"`
	TFlopsFP8    float64 `json:"tflops_fp8"`
}
