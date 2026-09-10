package gpucalc

type LLMModel struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Params   int64   `json:"params"`
	Layers   int     `json:"layers"`
	KVHeads  int     `json:"kv_heads"`
	HeadDim  int     `json:"head_dim"`
	URL      string  `json:"url"`
	DefaultRPS      float64 `json:"default_rps"`
	DefaultLatency  float64 `json:"default_latency"`
	DefaultCtxLen   int     `json:"default_context_len"`
}

type GpuHardware struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	VRAMGB       float64 `json:"vram_gb"`
	BandwidthGBs float64 `json:"bandwidth_gb_s"`
}

type CalculateRequest struct {
	TargetRPS    float64  `json:"target_rps"`
	ContextLen   int      `json:"context_length"`
	Quant        int      `json:"quant"`
	AvgLatency   float64  `json:"avg_latency"`
	OutputTokens int      `json:"output_tokens"`
	ModelIDs     []string `json:"model_ids"`
}

type SizingResult struct {
	ModelName          string  `json:"model_name"`
	WeightsGB          float64 `json:"weights_gb"`
	KVCacheGB          float64 `json:"kv_cache_gb"`
	TotalVRAM          float64 `json:"vram_gb"`
	VCPU               int     `json:"vcpu"`
	RAMGB              int     `json:"ram_gb"`
	GPUType            string  `json:"gpu"`
	BatchSize          int     `json:"batch"`
	NumGPUs            int     `json:"multi_gpu"`
	AvgLatency         float64 `json:"avg_latency"`
	Quant              int     `json:"quant"`
	KVPerSeqGB         float64 `json:"kv_per_seq_gb"`
	MaxBatchByVRAM     int     `json:"max_batch_by_vram"`
	TokensPerSecPerGPU float64 `json:"tokens_per_sec_per_gpu"`
	RPSCapacity        float64 `json:"rps_capacity_per_gpu"`
	Replicas           int     `json:"replicas"`
	BatchPerGPU        int     `json:"batch_per_gpu"`
	OutputTokens       int     `json:"output_tokens"`
}

type ModelInput struct {
	Name    string `json:"name"`
	Params  int64  `json:"params"`
	Layers  int    `json:"layers"`
	KVHeads int    `json:"kv_heads"`
	HeadDim int    `json:"head_dim"`
	URL     string `json:"url"`
	DefaultRPS      float64 `json:"default_rps"`
	DefaultLatency  float64 `json:"default_latency"`
	DefaultCtxLen   int     `json:"default_context_len"`
}

type GpuInput struct {
	Name         string  `json:"name"`
	VRAMGB       float64 `json:"vram_gb"`
	BandwidthGBs float64 `json:"bandwidth_gb_s"`
}
