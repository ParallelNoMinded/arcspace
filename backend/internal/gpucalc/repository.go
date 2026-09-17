package gpucalc

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) ListModels(ctx context.Context) ([]LLMModel, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, name, params, layers, kv_heads, head_dim, url,
		default_rps, default_latency, default_context_len,
		sliding_window, full_attn_layers, active_params, mla_kv_per_token,
		num_experts, experts_per_tok, shared_params
		FROM gpu_models ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list models: %w", err)
	}
	defer rows.Close()

	var models []LLMModel
	for rows.Next() {
		var m LLMModel
		if err := rows.Scan(&m.ID, &m.Name, &m.Params, &m.Layers, &m.KVHeads, &m.HeadDim, &m.URL,
			&m.DefaultRPS, &m.DefaultLatency, &m.DefaultCtxLen,
			&m.SlidingWindow, &m.FullAttnLayers, &m.ActiveParams, &m.MlaKvPerToken,
			&m.NumExperts, &m.ExpertsPerTok, &m.SharedParams); err != nil {
			return nil, fmt.Errorf("scan model: %w", err)
		}
		models = append(models, m)
	}
	return models, rows.Err()
}

func (r *Repo) GetModel(ctx context.Context, id string) (*LLMModel, error) {
	row := r.pool.QueryRow(ctx, `SELECT id, name, params, layers, kv_heads, head_dim, url,
		default_rps, default_latency, default_context_len,
		sliding_window, full_attn_layers, active_params, mla_kv_per_token,
		num_experts, experts_per_tok, shared_params
		FROM gpu_models WHERE id = $1`, id)
	var m LLMModel
	if err := row.Scan(&m.ID, &m.Name, &m.Params, &m.Layers, &m.KVHeads, &m.HeadDim, &m.URL,
		&m.DefaultRPS, &m.DefaultLatency, &m.DefaultCtxLen,
		&m.SlidingWindow, &m.FullAttnLayers, &m.ActiveParams, &m.MlaKvPerToken,
		&m.NumExperts, &m.ExpertsPerTok, &m.SharedParams); err != nil {
		return nil, fmt.Errorf("get model %s: %w", id, err)
	}
	return &m, nil
}

func (r *Repo) CreateModel(ctx context.Context, input ModelInput) (*LLMModel, error) {
	row := r.pool.QueryRow(ctx,
		`INSERT INTO gpu_models (name, params, layers, kv_heads, head_dim, url, default_rps, default_latency, default_context_len,
			sliding_window, full_attn_layers, active_params, mla_kv_per_token,
			num_experts, experts_per_tok, shared_params)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		 RETURNING id, name, params, layers, kv_heads, head_dim, url, default_rps, default_latency, default_context_len,
			sliding_window, full_attn_layers, active_params, mla_kv_per_token,
			num_experts, experts_per_tok, shared_params`,
		input.Name, input.Params, input.Layers, input.KVHeads, input.HeadDim, input.URL,
		input.DefaultRPS, input.DefaultLatency, input.DefaultCtxLen,
		input.SlidingWindow, input.FullAttnLayers, input.ActiveParams, input.MlaKvPerToken,
		input.NumExperts, input.ExpertsPerTok, input.SharedParams,
	)
	var m LLMModel
	if err := row.Scan(&m.ID, &m.Name, &m.Params, &m.Layers, &m.KVHeads, &m.HeadDim, &m.URL,
		&m.DefaultRPS, &m.DefaultLatency, &m.DefaultCtxLen,
		&m.SlidingWindow, &m.FullAttnLayers, &m.ActiveParams, &m.MlaKvPerToken,
		&m.NumExperts, &m.ExpertsPerTok, &m.SharedParams); err != nil {
		return nil, fmt.Errorf("create model: %w", err)
	}
	return &m, nil
}

func (r *Repo) UpdateModel(ctx context.Context, id string, input ModelInput) (*LLMModel, error) {
	row := r.pool.QueryRow(ctx,
		`UPDATE gpu_models SET name=$1, params=$2, layers=$3, kv_heads=$4, head_dim=$5, url=$6,
		 default_rps=$7, default_latency=$8, default_context_len=$9,
		 sliding_window=$10, full_attn_layers=$11, active_params=$12, mla_kv_per_token=$13,
		 num_experts=$14, experts_per_tok=$15, shared_params=$16
		 WHERE id=$17
		 RETURNING id, name, params, layers, kv_heads, head_dim, url, default_rps, default_latency, default_context_len,
			sliding_window, full_attn_layers, active_params, mla_kv_per_token,
			num_experts, experts_per_tok, shared_params`,
		input.Name, input.Params, input.Layers, input.KVHeads, input.HeadDim, input.URL,
		input.DefaultRPS, input.DefaultLatency, input.DefaultCtxLen,
		input.SlidingWindow, input.FullAttnLayers, input.ActiveParams, input.MlaKvPerToken,
		input.NumExperts, input.ExpertsPerTok, input.SharedParams, id,
	)
	var m LLMModel
	if err := row.Scan(&m.ID, &m.Name, &m.Params, &m.Layers, &m.KVHeads, &m.HeadDim, &m.URL,
		&m.DefaultRPS, &m.DefaultLatency, &m.DefaultCtxLen,
		&m.SlidingWindow, &m.FullAttnLayers, &m.ActiveParams, &m.MlaKvPerToken,
		&m.NumExperts, &m.ExpertsPerTok, &m.SharedParams); err != nil {
		return nil, fmt.Errorf("update model %s: %w", id, err)
	}
	return &m, nil
}

func (r *Repo) DeleteModel(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, "DELETE FROM gpu_models WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("delete model %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("model %s not found", id)
	}
	return nil
}

func (r *Repo) ListGPUs(ctx context.Context) ([]GpuHardware, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, name, vram_gb, bandwidth_gb_s, tflops_fp16, tflops_fp8 FROM gpu_hardware ORDER BY vram_gb`)
	if err != nil {
		return nil, fmt.Errorf("list gpus: %w", err)
	}
	defer rows.Close()

	var gpus []GpuHardware
	for rows.Next() {
		var g GpuHardware
		if err := rows.Scan(&g.ID, &g.Name, &g.VRAMGB, &g.BandwidthGBs, &g.TFlopsFP16, &g.TFlopsFP8); err != nil {
			return nil, fmt.Errorf("scan gpu: %w", err)
		}
		gpus = append(gpus, g)
	}
	return gpus, rows.Err()
}

func (r *Repo) CreateGPU(ctx context.Context, input GpuInput) (*GpuHardware, error) {
	row := r.pool.QueryRow(ctx,
		`INSERT INTO gpu_hardware (name, vram_gb, bandwidth_gb_s, tflops_fp16, tflops_fp8)
		 VALUES ($1,$2,COALESCE(NULLIF($3,0),2039),COALESCE(NULLIF($4,0),312),$5)
		 RETURNING id, name, vram_gb, bandwidth_gb_s, tflops_fp16, tflops_fp8`,
		input.Name, input.VRAMGB, input.BandwidthGBs, input.TFlopsFP16, input.TFlopsFP8,
	)
	var g GpuHardware
	if err := row.Scan(&g.ID, &g.Name, &g.VRAMGB, &g.BandwidthGBs, &g.TFlopsFP16, &g.TFlopsFP8); err != nil {
		return nil, fmt.Errorf("create gpu: %w", err)
	}
	return &g, nil
}

func (r *Repo) UpdateGPU(ctx context.Context, id string, input GpuInput) (*GpuHardware, error) {
	row := r.pool.QueryRow(ctx,
		`UPDATE gpu_hardware SET name=$1, vram_gb=$2,
		 bandwidth_gb_s=COALESCE(NULLIF($3,0),bandwidth_gb_s),
		 tflops_fp16=COALESCE(NULLIF($4,0),tflops_fp16), tflops_fp8=$5
		 WHERE id=$6
		 RETURNING id, name, vram_gb, bandwidth_gb_s, tflops_fp16, tflops_fp8`,
		input.Name, input.VRAMGB, input.BandwidthGBs, input.TFlopsFP16, input.TFlopsFP8, id,
	)
	var g GpuHardware
	if err := row.Scan(&g.ID, &g.Name, &g.VRAMGB, &g.BandwidthGBs, &g.TFlopsFP16, &g.TFlopsFP8); err != nil {
		return nil, fmt.Errorf("update gpu %s: %w", id, err)
	}
	return &g, nil
}

func (r *Repo) DeleteGPU(ctx context.Context, id string) error {
	tag, err := r.pool.Exec(ctx, "DELETE FROM gpu_hardware WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("delete gpu %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("gpu %s not found", id)
	}
	return nil
}

func (r *Repo) SeedDefaults(ctx context.Context) error {
	var count int
	if err := r.pool.QueryRow(ctx, "SELECT COUNT(*) FROM gpu_models").Scan(&count); err != nil {
		return fmt.Errorf("check models count: %w", err)
	}
	if count > 0 {
		return nil
	}

	// Дефолты профиля нагрузки заданы явно: CreateModel вставляет значения
	// как есть (NULL-дефолты БД не применяются к явным нулям), а без них
	// калькулятор молча подставляет скрытые фолбэки (5 RPS / 2048 ctx).
	models := []ModelInput{
		{Name: "qwen2.5-32b", Params: 32500000000, Layers: 64, KVHeads: 8, HeadDim: 128, URL: "Qwen/Qwen2.5-32B", DefaultRPS: 5, DefaultCtxLen: 8192},
		{Name: "llama3-8b", Params: 8000000000, Layers: 32, KVHeads: 8, HeadDim: 128, URL: "meta-llama/Llama-3-8B", DefaultRPS: 5, DefaultCtxLen: 8192},
		{Name: "mistral-7b", Params: 7200000000, Layers: 32, KVHeads: 8, HeadDim: 128, URL: "mistralai/Mistral-7B-v0.1", DefaultRPS: 5, DefaultCtxLen: 8192},
	}
	for _, m := range models {
		if _, err := r.CreateModel(ctx, m); err != nil {
			return fmt.Errorf("seed model %s: %w", m.Name, err)
		}
	}

	// Значения синхронизированы с миграцией 011_gpu_calc_v2 (A100/H100 →
	// значения A100: у комбинированного имени H100-UPDATE пропускается guard'ом
	// bandwidth <= 1000 после первого UPDATE).
	gpus := []GpuInput{
		{Name: "1x RTX 3090/4090 (24GB)", VRAMGB: 24, BandwidthGBs: 1008, TFlopsFP16: 165, TFlopsFP8: 330},
		{Name: "1x A6000 / L40S (48GB)", VRAMGB: 48, BandwidthGBs: 864, TFlopsFP16: 366, TFlopsFP8: 733},
		{Name: "1x A100/H100 (80GB)", VRAMGB: 80, BandwidthGBs: 2039, TFlopsFP16: 312, TFlopsFP8: 0},
	}
	for _, g := range gpus {
		if _, err := r.CreateGPU(ctx, g); err != nil {
			return fmt.Errorf("seed gpu %s: %w", g.Name, err)
		}
	}
	return nil
}
