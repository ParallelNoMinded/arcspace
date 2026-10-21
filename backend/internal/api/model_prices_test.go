package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/llmlog"
)

type fakeLLMStats []llmlog.Stat

func (f fakeLLMStats) Stats(context.Context, time.Time) ([]llmlog.Stat, error) { return f, nil }

func TestDBModelPrices(t *testing.T) {
	pool := testPool(t)
	defer pool.Close()
	ctx := context.Background()
	const model = "acme/test-model-b5"
	if _, err := pool.Exec(ctx, `DELETE FROM model_prices WHERE model = $1`, model); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM model_prices WHERE model = $1`, model)
		ai.SetAdminPrices(nil)
	})
	h := ModelPricesHandler(pool, fakeLLMStats{{Model: model, Calls: 3, Tokens: 1200}, {Model: "openai/gpt-4o", Calls: 1, Tokens: 10}})
	do := func(method, target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req = req.WithContext(auth.WithIdentity(req.Context(), "admin@x", auth.RoleAdmin))
		rec := httptest.NewRecorder()
		h(rec, req)
		return rec
	}
	type listing struct {
		Prices   []ModelPriceRow `json:"prices"`
		Unpriced []UnpricedModel `json:"unpriced"`
	}
	list := func() listing {
		var out listing
		if err := json.Unmarshal(do(http.MethodGet, "/api/monitoring/llm/prices", "").Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	// Not priced yet: listed among models spending tokens at $0.
	if l := list(); len(l.Unpriced) != 1 || l.Unpriced[0].Model != model || l.Unpriced[0].Tokens != 1200 {
		t.Fatalf("unpriced: %+v", l.Unpriced)
	}
	if rec := do(http.MethodPut, "/api/monitoring/llm/prices", `{"model":"`+model+`","promptUsdPerM":-1,"completionUsdPerM":2}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("negative price accepted: %d", rec.Code)
	}
	if rec := do(http.MethodPut, "/api/monitoring/llm/prices", `{"model":"`+model+`","promptUsdPerM":1.5}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing price accepted: %d", rec.Code)
	}
	if rec := do(http.MethodPut, "/api/monitoring/llm/prices", `{"model":"`+model+`","promptUsdPerM":1.5,"completionUsdPerM":6}`); rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	// Applied at once: calls are priced, the model leaves the unpriced list.
	if mp, ok := ai.LookupModelPrice(model); !ok || mp.CompletionUSDPerM != 6 {
		t.Fatalf("price not applied: %+v %v", mp, ok)
	}
	l := list()
	if len(l.Unpriced) != 0 {
		t.Fatalf("still unpriced: %+v", l.Unpriced)
	}
	found := false
	for _, p := range l.Prices {
		if p.Model == model {
			found = p.Source == ai.PriceAdmin && p.UpdatedBy == "admin@x" && p.UpdatedAt != ""
		}
	}
	if !found {
		t.Fatalf("admin price not listed: %+v", l.Prices)
	}
	// Survives a restart: loaded back from the DB.
	ai.SetAdminPrices(nil)
	if err := LoadAdminPrices(ctx, pool); err != nil || !ai.IsPriced(model) {
		t.Fatalf("reload: %v", err)
	}
	if rec := do(http.MethodDelete, "/api/monitoring/llm/prices?model="+model, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	if ai.IsPriced(model) {
		t.Fatal("deleted price still applied")
	}
}
