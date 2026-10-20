package ai

import (
	"strings"
	"testing"
)

func resetPricing(t *testing.T) {
	t.Helper()
	pricing = newPricingState()
	t.Cleanup(func() { pricing = newPricingState() })
}

// Regression: env fallback defaulted to 0 and zeroed every price, so all
// LLM spend was recorded as $0.
func TestResolveModelPriceKnownModelWithoutEnv(t *testing.T) {
	resetPricing(t)
	LoadPricing()
	mp, ok := LookupModelPrice("openai/gpt-4o")
	if !ok || mp.PromptUSDPerM != 2.5 || mp.CompletionUSDPerM != 10 {
		t.Fatalf("gpt-4o: %+v ok=%v", mp, ok)
	}
	if got := CostUSD(ResolveModelPrice("openai/gpt-4o"), 1_000_000, 100_000); got != 3.5 {
		t.Fatalf("cost: %v", got)
	}
}

func TestUnknownModelIsUnpriced(t *testing.T) {
	resetPricing(t)
	LoadPricing()
	if mp, ok := LookupModelPrice("acme/unknown"); ok || mp != (ModelPrice{}) {
		t.Fatalf("unknown model: %+v ok=%v", mp, ok)
	}
	if IsPriced("acme/unknown") {
		t.Fatal("unknown model reported as priced")
	}
	if !IsPriced("minimax/minimax-m3:free") {
		t.Fatal("free model in the table is priced (at 0)")
	}
}

// Env prices are a fallback for unknown models and never override the table.
func TestEnvPriceIsFallbackOnly(t *testing.T) {
	resetPricing(t)
	t.Setenv("AI_PRICE_INPUT_USD_PER_M", "1")
	t.Setenv("AI_PRICE_OUTPUT_USD_PER_M", "2")
	LoadPricing()
	if mp, _ := LookupModelPrice("openai/gpt-4o"); mp.PromptUSDPerM != 2.5 || mp.CompletionUSDPerM != 10 {
		t.Fatalf("table overridden by env: %+v", mp)
	}
	if mp, ok := LookupModelPrice("acme/unknown"); !ok || mp.PromptUSDPerM != 1 || mp.CompletionUSDPerM != 2 {
		t.Fatalf("fallback: %+v ok=%v", mp, ok)
	}
}

// Streams are counted in tokens: provider usage wins, the rest is estimated
// (before: completion = bytes of text, prompt = 0).
func TestStreamUsage(t *testing.T) {
	msgs := []Message{{Role: "user", Content: strings.Repeat("архитектура ", 50)}}
	text := strings.Repeat("контейнер ", 40)

	est := streamUsage(Usage{}, msgs, text)
	if est.PromptTokens == 0 || est.CompletionTokens == 0 {
		t.Fatalf("estimate: %+v", est)
	}
	if est.CompletionTokens >= len(text) {
		t.Fatalf("completion counted in bytes: %d tokens for %d bytes", est.CompletionTokens, len(text))
	}
	if est.TotalTokens != est.PromptTokens+est.CompletionTokens {
		t.Fatalf("total: %+v", est)
	}

	var reported Usage
	mergeUsage(&reported, &Usage{PromptTokens: 123})
	mergeUsage(&reported, &Usage{CompletionTokens: 45})
	mergeUsage(&reported, nil)
	if got := streamUsage(reported, msgs, text); got.PromptTokens != 123 || got.CompletionTokens != 45 || got.TotalTokens != 168 {
		t.Fatalf("reported: %+v", got)
	}
}

// Admin prices win over the table, name new models, and removing one falls
// back to the table again.
func TestAdminPricesOverrideTable(t *testing.T) {
	resetPricing(t)
	LoadPricing()
	SetAdminPrices(map[string]ModelPrice{"openai/gpt-4o": {PromptUSDPerM: 2, CompletionUSDPerM: 8}, "acme/new": {PromptUSDPerM: 1, CompletionUSDPerM: 1}})
	if mp, _ := LookupModelPrice("openai/gpt-4o"); mp.PromptUSDPerM != 2 {
		t.Fatalf("admin price ignored: %+v", mp)
	}
	if !IsPriced("acme/new") {
		t.Fatal("admin price for a new model")
	}
	src := map[string]PriceSource{}
	for _, e := range PriceTable() {
		src[e.Model] = e.Src
	}
	if src["openai/gpt-4o"] != PriceAdmin || src["acme/new"] != PriceAdmin || src["openai/gpt-4o-mini"] != PriceDefault {
		t.Fatalf("sources: %v", src)
	}
	SetAdminPrices(nil)
	if mp, _ := LookupModelPrice("openai/gpt-4o"); mp.PromptUSDPerM != 2.5 {
		t.Fatalf("fallback to table: %+v", mp)
	}
	if IsPriced("acme/new") {
		t.Fatal("removed admin price still priced")
	}
}
