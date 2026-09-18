package gpucalc

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var hfClient = &http.Client{Timeout: 15 * time.Second}

type hfModelInfo struct {
	Safetensors *struct {
		Total int64 `json:"total"`
	} `json:"safetensors"`
	Config json.RawMessage `json:"config"`
}

type hfConfig struct {
	NumHiddenLayers     *int     `json:"num_hidden_layers"`
	NLayer              *int     `json:"n_layer"`
	NumLayers           *int     `json:"num_layers"`
	DecoderLayers       *int     `json:"decoder_layers"`
	NumKeyValueHeads    *int     `json:"num_key_value_heads"`
	NHeadKV             *int     `json:"n_head_kv"`
	NumKVHeads          *int     `json:"num_kv_heads"`
	NumAttentionHeads   *int     `json:"num_attention_heads"`
	NHead               *int     `json:"n_head"`
	NumHeads            *int     `json:"num_heads"`
	HiddenSize          *int     `json:"hidden_size"`
	DModel              *int     `json:"d_model"`
	NEmbd               *int     `json:"n_embd"`
	HeadDim             *int     `json:"head_dim"`
	NumParams           *int64   `json:"num_parameters"`
	SlidingWindow       *int     `json:"sliding_window"`
	LayerTypes          []string `json:"layer_types"`
	NumExperts          *int     `json:"num_experts"`
	NumExpertsPerTok    *int     `json:"num_experts_per_tok"`
	NRoutedExperts      *int     `json:"n_routed_experts"`
	NumRoutedExperts    *int     `json:"num_routed_experts"`
	KvLoraRank          *int     `json:"kv_lora_rank"`
	QkRopeHeadDim       *int     `json:"qk_rope_head_dim"`
	NumLocalExperts     *int     `json:"num_local_experts"`
	LinearNumValueHeads *int     `json:"linear_num_value_heads"`
	LinearValueHeadDim  *int     `json:"linear_value_head_dim"`
	LinearKeyHeadDim    *int     `json:"linear_key_head_dim"`
}

// fullAttnLayersFromLayerTypes — число слоёв с полным вниманием по config.layer_types.
// 0 означает «неизвестно/не гибрид»: вызывающий сохраняет консервативный фолбэк
// (все слои полные), чтобы не занизить KV-кэш неизвестной архитектуры.
func fullAttnLayersFromLayerTypes(layerTypes []string) int {
	full := 0
	for _, lt := range layerTypes {
		if lt == "full_attention" {
			full++
		}
	}
	return full
}

func ImportFromHF(rawURL string) (*ModelInput, error) {
	id := parseHFURL(rawURL)
	if id == "" {
		return nil, fmt.Errorf("invalid HuggingFace URL: %s", rawURL)
	}

	// Fetch model metadata (safetensors size, gating info, and API config as fallback)
	var params int64
	var safetensorsTotal int64
	var apiConfig json.RawMessage
	apiURL := fmt.Sprintf("https://huggingface.co/api/models/%s", id)
	resp, err := hfClient.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", apiURL, err)
	}

	switch resp.StatusCode {
	case http.StatusOK:
		var info hfModelInfo
		if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
			resp.Body.Close()
			return nil, fmt.Errorf("parse HF response: %w", err)
		}
		if info.Safetensors != nil && info.Safetensors.Total > 0 {
			params = info.Safetensors.Total
			safetensorsTotal = info.Safetensors.Total
		}
		apiConfig = info.Config
		resp.Body.Close()
	case http.StatusForbidden:
		resp.Body.Close()
		return nil, fmt.Errorf("model %s requires authentication (gated)", id)
	case http.StatusNotFound:
		resp.Body.Close()
		return nil, fmt.Errorf("model %s not found on HuggingFace", id)
	case http.StatusTooManyRequests:
		resp.Body.Close()
		return nil, fmt.Errorf("HuggingFace rate limit exceeded, try again later")
	default:
		resp.Body.Close()
		return nil, fmt.Errorf("HuggingFace API returned %d for %s", resp.StatusCode, id)
	}

	// Fetch raw config.json for architecture parameters; fall back to API config on 404
	cfg, err := fetchRawConfig(id)
	if err != nil {
		if strings.Contains(err.Error(), "returned 401") || strings.Contains(err.Error(), "returned 403") {
			return nil, fmt.Errorf("model %s requires authentication (gated)", id)
		}
		cfg, err = parseConfigRaw(apiConfig)
		if err != nil {
			return nil, fmt.Errorf("cannot get model config for %s: %v", id, err)
		}
	}

	layers := first(cfg.NumHiddenLayers, cfg.NLayer, cfg.NumLayers, cfg.DecoderLayers)
	kvHeads := first(cfg.NumKeyValueHeads, cfg.NHeadKV, cfg.NumKVHeads, cfg.NumAttentionHeads, cfg.NHead, cfg.NumHeads)
	hiddenSize := first(cfg.HiddenSize, cfg.DModel, cfg.NEmbd)
	numAttnHeads := first(cfg.NumAttentionHeads, cfg.NHead, cfg.NumHeads)

	if layers == nil || hiddenSize == nil || numAttnHeads == nil {
		return nil, fmt.Errorf("incomplete model config: need layers, hidden_size, and num_attention_heads")
	}

	headDim := *hiddenSize / *numAttnHeads
	if cfg.HeadDim != nil && *cfg.HeadDim > 0 {
		headDim = *cfg.HeadDim
	}

	// Приоритет источников числа параметров: истинный num_parameters из
	// config.json, затем safetensors.total (это БАЙТЫ весов — корректно как
	// params только для FP16-чекпоинтов), затем грубая оценка 12·h²·L.
	// Sanity-check: num_parameters меньше четверти байтов весов — это активные
	// параметры MoE, а не полный размер; доверяем safetensors.total/2 (FP8) как
	// нижней границе полного размера.
	if cfg.NumParams != nil && *cfg.NumParams > 0 {
		if safetensorsTotal <= 0 || float64(*cfg.NumParams) >= float64(safetensorsTotal)/4.0 {
			params = *cfg.NumParams
		}
	}
	if params == 0 {
		params = int64(math.Pow(float64(*hiddenSize), 2) * float64(*layers) * 12)
	}

	name := id
	if idx := strings.LastIndex(name, "/"); idx >= 0 {
		name = name[idx+1:]
	}

	if kvHeads == nil {
		kvHeads = numAttnHeads
	}

	// SWA: окно и число full-attention слоёв (layer_types; фолбэк — все слои
	// полные, консервативно как в v3).
	slidingWindow := 0
	fullAttnLayers := *layers
	if cfg.SlidingWindow != nil && *cfg.SlidingWindow > 0 {
		slidingWindow = *cfg.SlidingWindow
		fullAttnLayers = *layers // консервативный фолбэк
	}

	// layer_types — единственный источник числа full-attention слоёв: гибридные
	// архитектуры (Qwen3-Next/GatedDeltaNet, Mamba-подобные) задают его без
	// sliding_window, поэтому разбор не привязан к SWA. Линейные слои не держат
	// классический KV-кэш — их состояние обрабатывает attentionLayerSplit.
	if full := fullAttnLayersFromLayerTypes(cfg.LayerTypes); full > 0 {
		fullAttnLayers = full
	}

	// MoE: активные параметры для TTFT. Доля экспертов на токен применяется
	// только к routed-части; shared (attention/embedding) ≈ 12·h²·L.
	activeParams := int64(0)
	sharedParams := int64(0)
	experts := 0
	if cfg.NumExperts != nil {
		experts = *cfg.NumExperts
	} else if cfg.NRoutedExperts != nil {
		experts = *cfg.NRoutedExperts
	} else if cfg.NumRoutedExperts != nil {
		experts = *cfg.NumRoutedExperts
	} else if cfg.NumLocalExperts != nil {
		experts = *cfg.NumLocalExperts
	}
	perTok := 0
	if cfg.NumExpertsPerTok != nil {
		perTok = *cfg.NumExpertsPerTok
	}
	if experts > 0 && perTok > 0 && perTok < experts && params > 0 {
		shared := int64(12.0 * float64(*hiddenSize) * float64(*hiddenSize) * float64(*layers))
		if shared > params {
			shared = params
		}
		sharedParams = shared
		routed := params - shared
		activeParams = shared + int64(float64(routed)*float64(perTok)/float64(experts))
		if activeParams < 1 {
			activeParams = params
		}
	}

	// MLA (DeepSeek): латент на токен на слой, без фактора ×2 (K и V слиты).
	mlaKvPerToken := 0
	if cfg.KvLoraRank != nil && *cfg.KvLoraRank > 0 {
		mlaKvPerToken = *cfg.KvLoraRank
		if cfg.QkRopeHeadDim != nil {
			mlaKvPerToken += *cfg.QkRopeHeadDim
		}
	}

	// Рекуррентное состояние линейных слоёв (GatedDeltaNet): дельта-правило
	// держит матрицу [d_k × d_v] на голову — элементов = v_heads·d_v·d_k.
	// Выводится только когда config задаёт все три поля; иначе 0 (не моделируется).
	linearStatePerLayer := 0
	if cfg.LinearNumValueHeads != nil && cfg.LinearValueHeadDim != nil && cfg.LinearKeyHeadDim != nil {
		linearStatePerLayer = *cfg.LinearNumValueHeads * *cfg.LinearValueHeadDim * *cfg.LinearKeyHeadDim
	}

	// Дефолты профиля нагрузки: без них модель попадает в БД с нулями и
	// калькулятор молча подставляет скрытые фолбэки (5 RPS / 2048 ctx).
	return &ModelInput{
		Name:                name,
		Params:              params,
		Layers:              *layers,
		KVHeads:             *kvHeads,
		HeadDim:             headDim,
		URL:                 id,
		DefaultRPS:          5,
		DefaultLatency:      0,
		DefaultCtxLen:       8192,
		SlidingWindow:       slidingWindow,
		FullAttnLayers:      fullAttnLayers,
		ActiveParams:        activeParams,
		MlaKvPerToken:       mlaKvPerToken,
		NumExperts:          experts,
		ExpertsPerTok:       perTok,
		SharedParams:        sharedParams,
		LinearStatePerLayer: linearStatePerLayer,
	}, nil
}

func fetchRawConfig(id string) (*hfConfig, error) {
	cfgURL := fmt.Sprintf("https://huggingface.co/%s/raw/main/config.json", id)
	resp, err := hfClient.Get(cfgURL)
	if err != nil {
		return nil, fmt.Errorf("fetch config.json: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("config.json returned %d for %s", resp.StatusCode, id)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read config.json: %w", err)
	}

	return parseConfigBytes(body)
}

func parseConfigBytes(body []byte) (*hfConfig, error) {
	// Unmarshal known fields
	var cfg hfConfig
	if err := json.Unmarshal(body, &cfg); err != nil {
		return nil, fmt.Errorf("parse config.json: %w", err)
	}

	// Try text_config nesting (MoE models like Qwen3) — use raw map to preserve text_config key
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(body, &rawMap); err != nil {
		return &cfg, nil // partial data better than nothing
	}
	if tc, ok := rawMap["text_config"]; ok {
		mergeTextConfig(&cfg, tc)
	}

	hasRequired := cfg.NumHiddenLayers != nil || cfg.NLayer != nil || cfg.NumLayers != nil || cfg.DecoderLayers != nil
	hasHidden := cfg.HiddenSize != nil || cfg.DModel != nil || cfg.NEmbd != nil
	hasHeads := cfg.NumAttentionHeads != nil || cfg.NHead != nil || cfg.NumHeads != nil

	if !hasRequired || !hasHidden || !hasHeads {
		return nil, fmt.Errorf("incomplete config: missing required fields after text_config merge")
	}

	return &cfg, nil
}

func mergeTextConfig(cfg *hfConfig, raw json.RawMessage) {
	var tc hfConfig
	if err := json.Unmarshal(raw, &tc); err != nil {
		return
	}
	if cfg.NumHiddenLayers == nil {
		cfg.NumHiddenLayers = tc.NumHiddenLayers
	}
	if cfg.NLayer == nil {
		cfg.NLayer = tc.NLayer
	}
	if cfg.NumLayers == nil {
		cfg.NumLayers = tc.NumLayers
	}
	if cfg.DecoderLayers == nil {
		cfg.DecoderLayers = tc.DecoderLayers
	}
	if cfg.NumKeyValueHeads == nil {
		cfg.NumKeyValueHeads = tc.NumKeyValueHeads
	}
	if cfg.NHeadKV == nil {
		cfg.NHeadKV = tc.NHeadKV
	}
	if cfg.NumKVHeads == nil {
		cfg.NumKVHeads = tc.NumKVHeads
	}
	if cfg.NumAttentionHeads == nil {
		cfg.NumAttentionHeads = tc.NumAttentionHeads
	}
	if cfg.NHead == nil {
		cfg.NHead = tc.NHead
	}
	if cfg.NumHeads == nil {
		cfg.NumHeads = tc.NumHeads
	}
	if cfg.HiddenSize == nil {
		cfg.HiddenSize = tc.HiddenSize
	}
	if cfg.DModel == nil {
		cfg.DModel = tc.DModel
	}
	if cfg.NEmbd == nil {
		cfg.NEmbd = tc.NEmbd
	}
	if cfg.HeadDim == nil {
		cfg.HeadDim = tc.HeadDim
	}
	if cfg.NumParams == nil {
		cfg.NumParams = tc.NumParams
	}
	if cfg.SlidingWindow == nil {
		cfg.SlidingWindow = tc.SlidingWindow
	}
	if len(cfg.LayerTypes) == 0 {
		cfg.LayerTypes = tc.LayerTypes
	}
	if cfg.NumExperts == nil {
		cfg.NumExperts = tc.NumExperts
	}
	if cfg.NumExpertsPerTok == nil {
		cfg.NumExpertsPerTok = tc.NumExpertsPerTok
	}
	if cfg.NRoutedExperts == nil {
		cfg.NRoutedExperts = tc.NRoutedExperts
	}
	if cfg.NumRoutedExperts == nil {
		cfg.NumRoutedExperts = tc.NumRoutedExperts
	}
	if cfg.KvLoraRank == nil {
		cfg.KvLoraRank = tc.KvLoraRank
	}
	if cfg.QkRopeHeadDim == nil {
		cfg.QkRopeHeadDim = tc.QkRopeHeadDim
	}
	if cfg.NumLocalExperts == nil {
		cfg.NumLocalExperts = tc.NumLocalExperts
	}
	if cfg.LinearNumValueHeads == nil {
		cfg.LinearNumValueHeads = tc.LinearNumValueHeads
	}
	if cfg.LinearValueHeadDim == nil {
		cfg.LinearValueHeadDim = tc.LinearValueHeadDim
	}
	if cfg.LinearKeyHeadDim == nil {
		cfg.LinearKeyHeadDim = tc.LinearKeyHeadDim
	}
}

func parseConfigRaw(raw json.RawMessage) (*hfConfig, error) {
	if raw == nil {
		return nil, fmt.Errorf("nil config data")
	}
	return parseConfigBytes([]byte(raw))
}

func parseHFURL(rawURL string) string {
	// Сокращённая запись "owner/model" — без домена.
	if !strings.Contains(rawURL, "//") && strings.Count(rawURL, "/") == 1 && rawURL != "" {
		return strings.Trim(rawURL, "/")
	}
	if !strings.Contains(rawURL, "//") {
		rawURL = "https://" + rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	re := regexp.MustCompile(`^/?([^/]+/[^/]+)`)
	m := re.FindStringSubmatch(u.Path)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func first[T any](ptrs ...*T) *T {
	for _, p := range ptrs {
		if p != nil {
			return p
		}
	}
	return nil
}
