package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"arcspace/backend/internal/ai"
	"arcspace/backend/internal/auth"
	"arcspace/backend/internal/llmlog"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Цены моделей (FinOps B5, admin):
//
//	GET    /api/monitoring/llm/prices          — действующие цены и модели без цены за 7 дней
//	PUT    /api/monitoring/llm/prices          — задать цену {model, promptUsdPerM, completionUsdPerM}
//	DELETE /api/monitoring/llm/prices?model=m  — снять цену администратора (вернётся цена из таблицы)
//
// Цены администратора хранятся в model_prices и перекрывают встроенную
// таблицу и AI_PRICING_JSON. Пакет ai о БД не знает: сюда загружаются строки,
// туда уходит готовая карта (ai.SetAdminPrices).

// maxPriceUSDPerM — защита от опечатки: самые дорогие модели стоят десятки $/M.
const maxPriceUSDPerM = 1000

// ModelPriceRow — цена модели для интерфейса.
type ModelPriceRow struct {
	Model             string         `json:"model"`
	PromptUSDPerM     float64        `json:"promptUsdPerM"`
	CompletionUSDPerM float64        `json:"completionUsdPerM"`
	Source            ai.PriceSource `json:"source"`
	UpdatedBy         string         `json:"updatedBy,omitempty"`
	UpdatedAt         string         `json:"updatedAt,omitempty"`
}

// UnpricedModel — модель, чьи вызовы за период записаны по $0 без цены.
type UnpricedModel struct {
	Model  string `json:"model"`
	Calls  int    `json:"calls"`
	Tokens int64  `json:"tokens"`
}

type adminPrice struct {
	price     ai.ModelPrice
	updatedBy string
	updatedAt string
}

func loadAdminPriceRows(ctx context.Context, pool *pgxpool.Pool) (map[string]adminPrice, error) {
	rows, err := pool.Query(ctx, `SELECT model, prompt_usd_per_m, completion_usd_per_m, updated_by, updated_at::text FROM model_prices`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]adminPrice{}
	for rows.Next() {
		var m string
		var p adminPrice
		if err := rows.Scan(&m, &p.price.PromptUSDPerM, &p.price.CompletionUSDPerM, &p.updatedBy, &p.updatedAt); err != nil {
			return nil, err
		}
		out[m] = p
	}
	return out, rows.Err()
}

// LoadAdminPrices читает цены администратора из БД в ai. Вызывается при
// старте и после каждой правки.
func LoadAdminPrices(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := loadAdminPriceRows(ctx, pool)
	if err != nil {
		return err
	}
	prices := make(map[string]ai.ModelPrice, len(rows))
	for m, p := range rows {
		prices[m] = p.price
	}
	ai.SetAdminPrices(prices)
	return nil
}

// ModelPricesHandler — цены моделей (гейт admin — в routes.go).
func ModelPricesHandler(pool *pgxpool.Pool, llm llmStatsReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			listModelPrices(w, r, pool, llm)
		case http.MethodPut:
			putModelPrice(w, r, pool)
		case http.MethodDelete:
			model := strings.TrimSpace(r.URL.Query().Get("model"))
			if model == "" {
				JSONError(w, "model required", http.StatusBadRequest)
				return
			}
			if _, err := pool.Exec(r.Context(), `DELETE FROM model_prices WHERE model = $1`, model); err != nil {
				JSONError(w, "database error", http.StatusInternalServerError)
				return
			}
			reloadAdminPrices(r.Context(), pool)
			w.WriteHeader(http.StatusNoContent)
		default:
			JSONError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}
}

// llmStatsReader — сводка журнала LLM для списка моделей без цены.
type llmStatsReader interface {
	Stats(ctx context.Context, since time.Time) ([]llmlog.Stat, error)
}

func listModelPrices(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, llm llmStatsReader) {
	meta, err := loadAdminPriceRows(r.Context(), pool)
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	prices := []ModelPriceRow{}
	for _, e := range ai.PriceTable() {
		row := ModelPriceRow{Model: e.Model, PromptUSDPerM: e.Price.PromptUSDPerM, CompletionUSDPerM: e.Price.CompletionUSDPerM, Source: e.Src}
		if m, ok := meta[e.Model]; ok && e.Src == ai.PriceAdmin {
			row.UpdatedBy, row.UpdatedAt = m.updatedBy, m.updatedAt
		}
		prices = append(prices, row)
	}
	unpriced := []UnpricedModel{}
	if llm != nil {
		stats, err := llm.Stats(r.Context(), time.Now().Add(-7*24*time.Hour))
		if err != nil {
			slog.Warn("model prices: llm stats", "error", err)
		}
		agg := map[string]*UnpricedModel{}
		for _, s := range stats {
			if s.Tokens == 0 || ai.IsPriced(s.Model) {
				continue
			}
			u := agg[s.Model]
			if u == nil {
				u = &UnpricedModel{Model: s.Model}
				agg[s.Model] = u
			}
			u.Calls += s.Calls
			u.Tokens += s.Tokens
		}
		for _, u := range agg {
			unpriced = append(unpriced, *u)
		}
		sort.Slice(unpriced, func(i, j int) bool { return unpriced[i].Tokens > unpriced[j].Tokens })
	}
	writeJSON(w, http.StatusOK, map[string]any{"prices": prices, "unpriced": unpriced})
}

func validPrice(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v <= maxPriceUSDPerM
}

func putModelPrice(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool) {
	var body struct {
		Model             string   `json:"model"`
		PromptUSDPerM     *float64 `json:"promptUsdPerM"`
		CompletionUSDPerM *float64 `json:"completionUsdPerM"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		JSONError(w, "invalid request", http.StatusBadRequest)
		return
	}
	body.Model = strings.TrimSpace(body.Model)
	if body.Model == "" || len(body.Model) > 200 {
		JSONError(w, "model required", http.StatusBadRequest)
		return
	}
	if body.PromptUSDPerM == nil || body.CompletionUSDPerM == nil || !validPrice(*body.PromptUSDPerM) || !validPrice(*body.CompletionUSDPerM) {
		JSONError(w, "prices must be numbers from 0 to 1000 USD per 1M tokens", http.StatusBadRequest)
		return
	}
	author := auth.ContextEmail(r.Context())
	row := ModelPriceRow{Model: body.Model, PromptUSDPerM: *body.PromptUSDPerM, CompletionUSDPerM: *body.CompletionUSDPerM,
		Source: ai.PriceAdmin, UpdatedBy: author}
	err := pool.QueryRow(r.Context(), `
		INSERT INTO model_prices (model, prompt_usd_per_m, completion_usd_per_m, updated_by, updated_at)
		VALUES ($1, $2, $3, $4, NOW())
		ON CONFLICT (model) DO UPDATE SET prompt_usd_per_m = EXCLUDED.prompt_usd_per_m,
			completion_usd_per_m = EXCLUDED.completion_usd_per_m, updated_by = EXCLUDED.updated_by, updated_at = NOW()
		RETURNING updated_at::text`, row.Model, row.PromptUSDPerM, row.CompletionUSDPerM, author).Scan(&row.UpdatedAt)
	if err != nil {
		JSONError(w, "database error", http.StatusInternalServerError)
		return
	}
	reloadAdminPrices(r.Context(), pool)
	slog.Info("model price set", "model", row.Model, "prompt", row.PromptUSDPerM, "completion", row.CompletionUSDPerM, "by", author)
	writeJSON(w, http.StatusOK, row)
}

func reloadAdminPrices(ctx context.Context, pool *pgxpool.Pool) {
	if err := LoadAdminPrices(ctx, pool); err != nil {
		slog.Warn("model prices: reload", "error", err)
	}
}
