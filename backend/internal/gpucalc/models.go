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
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	VRAMGB float64 `json:"vram_gb"`
}

type CalculateRequest struct {
	TargetRPS  float64  `json:"target_rps"`
	ContextLen int     `json:"context_length"`
	Quant      int     `json:"quant"`
	AvgLatency float64 `json:"avg_latency"`
	ModelIDs   []string `json:"model_ids"`
}

type SizingResult struct {
	ModelName  string  `json:"model_name"`
	WeightsGB  float64 `json:"weights_gb"`
	KVCacheGB  float64 `json:"kv_cache_gb"`
	TotalVRAM  float64 `json:"vram_gb"`
	VCPU       int     `json:"vcpu"`
	RAMGB      int     `json:"ram_gb"`
	GPUType    string  `json:"gpu"`
	BatchSize  int     `json:"batch"`
	NumGPUs    int     `json:"multi_gpu"`
	AvgLatency float64 `json:"avg_latency"`
	Quant      int     `json:"quant"`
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
	Name   string  `json:"name"`
	VRAMGB float64 `json:"vram_gb"`
}
