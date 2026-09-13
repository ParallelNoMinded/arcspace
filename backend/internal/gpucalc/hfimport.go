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
	NumHiddenLayers   *int   `json:"num_hidden_layers"`
	NLayer            *int   `json:"n_layer"`
	NumLayers         *int   `json:"num_layers"`
	DecoderLayers     *int   `json:"decoder_layers"`
	NumKeyValueHeads  *int   `json:"num_key_value_heads"`
	NHeadKV           *int   `json:"n_head_kv"`
	NumKVHeads        *int   `json:"num_kv_heads"`
	NumAttentionHeads *int   `json:"num_attention_heads"`
	NHead             *int   `json:"n_head"`
	NumHeads          *int   `json:"num_heads"`
	HiddenSize        *int   `json:"hidden_size"`
	DModel            *int   `json:"d_model"`
	NEmbd             *int   `json:"n_embd"`
	HeadDim           *int   `json:"head_dim"`
	NumParams         *int64 `json:"num_parameters"`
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

	// Дефолты профиля нагрузки: без них модель попадает в БД с нулями и
	// калькулятор молча подставляет скрытые фолбэки (5 RPS / 2048 ctx).
	return &ModelInput{
		Name:           name,
		Params:         params,
		Layers:         *layers,
		KVHeads:        *kvHeads,
		HeadDim:        headDim,
		URL:            id,
		DefaultRPS:     5,
		DefaultLatency: 0,
		DefaultCtxLen:  8192,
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
