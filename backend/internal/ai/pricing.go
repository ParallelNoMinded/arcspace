package ai

import (
	"encoding/json"
	"log/slog"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type ModelPrice struct {
	PromptUSDPerM     float64 `json:"prompt_usd_per_m"`
	CompletionUSDPerM float64 `json:"completion_usd_per_m"`
}

var defaultPricing = map[string]ModelPrice{
	"anthropic/claude-opus-5":              {PromptUSDPerM: 5, CompletionUSDPerM: 25},
	"anthropic/claude-opus-4-20250514":   {PromptUSDPerM: 3, CompletionUSDPerM: 15},
	"anthropic/claude-sonnet-4-20250514":  {PromptUSDPerM: 0.3, CompletionUSDPerM: 1.5},
	"openai/gpt-4o":                      {PromptUSDPerM: 2.5, CompletionUSDPerM: 10},
	"openai/gpt-4o-mini":                 {PromptUSDPerM: 0.15, CompletionUSDPerM: 0.6},
	"deepseek/deepseek-reasoner":          {PromptUSDPerM: 0.6, CompletionUSDPerM: 2.3},
	"google/gemini-3.6-flash":            {PromptUSDPerM: 0.3, CompletionUSDPerM: 1.0},
	"meta-llama/llama-3.3-70b-instruct":  {PromptUSDPerM: 0.2, CompletionUSDPerM: 0.6},
	"mistral/mistral-small-latest":        {PromptUSDPerM: 0.2, CompletionUSDPerM: 0.6},
	"qwen/qwen3.6-27b":                   {PromptUSDPerM: 0.07, CompletionUSDPerM: 0.28},
	"nvidia/nemotron-3.5-lightning-30b-a3b": {PromptUSDPerM: 0, CompletionUSDPerM: 0},
	"nvidia/nemotron-3-super-120b-a12b":  {PromptUSDPerM: 0.1, CompletionUSDPerM: 0.3},
	"gemma-4-31b":                        {PromptUSDPerM: 0.1, CompletionUSDPerM: 0.4},
	"Meta-Llama-3.3-70B-Instruct":       {PromptUSDPerM: 0.35, CompletionUSDPerM: 0.8},
	"minimax/minimax-m3:free":            {PromptUSDPerM: 0, CompletionUSDPerM: 0},
}

// PriceSource says where a model's price comes from.
type PriceSource string

const (
	PriceDefault PriceSource = "default" // built into the code
	PriceFile    PriceSource = "file"    // AI_PRICING_JSON
	PriceAdmin   PriceSource = "admin"   // set by an admin, stored in the DB
)

// PriceEntry is one row of the price table.
type PriceEntry struct {
	Model string      `json:"model"`
	Price ModelPrice  `json:"price"`
	Src   PriceSource `json:"source"`
}

type pricingState struct {
	mu            sync.RWMutex
	byModel       map[string]ModelPrice
	source        map[string]PriceSource
	admin         map[string]ModelPrice
	envPrompt     float64
	envCompletion float64
}

var pricing = newPricingState()

func newPricingState() *pricingState {
	// -1 = env fallback not set. A zero value here used to zero out every price.
	p := &pricingState{byModel: make(map[string]ModelPrice, len(defaultPricing)), source: map[string]PriceSource{},
		admin: map[string]ModelPrice{}, envPrompt: -1, envCompletion: -1}
	for k, v := range defaultPricing {
		p.byModel[k] = v
		p.source[k] = PriceDefault
	}
	return p
}

// SetAdminPrices replaces the admin prices (from the DB). They win over the
// built-in table and AI_PRICING_JSON; a model removed here falls back to them.
func SetAdminPrices(prices map[string]ModelPrice) {
	next := make(map[string]ModelPrice, len(prices))
	for k, v := range prices {
		next[k] = v
	}
	pricing.mu.Lock()
	pricing.admin = next
	pricing.mu.Unlock()
	unpricedWarned.Clear()
}

// PriceTable lists every model with a price, admin prices first in effect.
func PriceTable() []PriceEntry {
	pricing.mu.RLock()
	defer pricing.mu.RUnlock()
	out := make([]PriceEntry, 0, len(pricing.byModel)+len(pricing.admin))
	for m, p := range pricing.admin {
		out = append(out, PriceEntry{Model: m, Price: p, Src: PriceAdmin})
	}
	for m, p := range pricing.byModel {
		if _, ok := pricing.admin[m]; !ok {
			out = append(out, PriceEntry{Model: m, Price: p, Src: pricing.source[m]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Model < out[j].Model })
	return out
}

func LoadPricing() {
	path := os.Getenv("AI_PRICING_JSON")
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			slog.Warn("pricing: cannot read AI_PRICING_JSON", "path", path, "error", err)
		} else {
			var external map[string]ModelPrice
			if err := json.Unmarshal(raw, &external); err != nil {
				slog.Warn("pricing: invalid AI_PRICING_JSON", "error", err)
			} else {
				pricing.mu.Lock()
				for k, v := range external {
					pricing.byModel[k] = v
					pricing.source[k] = PriceFile
				}
				pricing.mu.Unlock()
				slog.Info("pricing: loaded", "path", path, "models", len(external))
			}
		}
	}
	if v := envFloat("AI_PRICE_INPUT_USD_PER_M"); v >= 0 {
		pricing.mu.Lock()
		pricing.envPrompt = v
		pricing.mu.Unlock()
	}
	if v := envFloat("AI_PRICE_OUTPUT_USD_PER_M"); v >= 0 {
		pricing.mu.Lock()
		pricing.envCompletion = v
		pricing.mu.Unlock()
	}
}

// LookupModelPrice returns the model's price and whether it is known. Admin
// prices win, then the table (defaults + AI_PRICING_JSON);
// AI_PRICE_INPUT/OUTPUT_USD_PER_M is only a fallback for models missing from
// both. An unknown model costs 0 but reports ok=false, so callers can flag
// the call instead of hiding spend.
func LookupModelPrice(model string) (ModelPrice, bool) {
	pricing.mu.RLock()
	defer pricing.mu.RUnlock()
	if mp, ok := pricing.admin[model]; ok {
		return mp, true
	}
	if mp, ok := pricing.byModel[model]; ok {
		return mp, true
	}
	if pricing.envPrompt < 0 && pricing.envCompletion < 0 {
		return ModelPrice{}, false
	}
	return ModelPrice{PromptUSDPerM: max(pricing.envPrompt, 0), CompletionUSDPerM: max(pricing.envCompletion, 0)}, true
}

func ResolveModelPrice(model string) ModelPrice {
	mp, _ := LookupModelPrice(model)
	return mp
}

// IsPriced reports whether calls to the model have a known price.
func IsPriced(model string) bool {
	_, ok := LookupModelPrice(model)
	return ok
}

var unpricedWarned sync.Map

// warnUnpriced logs once per model that its calls are recorded at $0.
func warnUnpriced(model string) {
	if _, seen := unpricedWarned.LoadOrStore(model, true); !seen {
		slog.Warn("pricing: no price for model, cost recorded as 0", "model", model)
	}
}

func CostUSD(mp ModelPrice, promptTokens, completionTokens int) float64 {
	return float64(promptTokens)/1_000_000*mp.PromptUSDPerM +
		float64(completionTokens)/1_000_000*mp.CompletionUSDPerM
}

func envFloat(key string) float64 {
	v := os.Getenv(key)
	if v == "" {
		return -1
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || f < 0 {
		slog.Warn("pricing: invalid env float", "key", key, "value", v)
		return -1
	}
	return f
}