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

// modelColumns — единый список колонок gpu_models для SELECT/RETURNING.
const modelColumns = `id, name, params, layers, kv_heads, head_dim, url,
		default_rps, default_latency, default_context_len,
		sliding_window, full_attn_layers, active_params, mla_kv_per_token,
		num_experts, experts_per_tok, shared_params, linear_state_per_layer`

func scanModel(row interface{ Scan(dest ...any) error }) (*LLMModel, error) {
	var m LLMModel
	if err := row.Scan(&m.ID, &m.Name, &m.Params, &m.Layers, &m.KVHeads, &m.HeadDim, &m.URL,
		&m.DefaultRPS, &m.DefaultLatency, &m.DefaultCtxLen,
		&m.SlidingWindow, &m.FullAttnLayers, &m.ActiveParams, &m.MlaKvPerToken,
		&m.NumExperts, &m.ExpertsPerTok, &m.SharedParams, &m.LinearStatePerLayer); err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *Repo) ListModels(ctx context.Context) ([]LLMModel, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+modelColumns+` FROM gpu_models ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list models: %w", err)
	}
	defer rows.Close()

	var models []LLMModel
	for rows.Next() {
		m, err := scanModel(rows)
		if err != nil {
			return nil, fmt.Errorf("scan model: %w", err)
		}
		models = append(models, *m)
	}
	return models, rows.Err()
}

func (r *Repo) CreateModel(ctx context.Context, input ModelInput) (*LLMModel, error) {
	row := r.pool.QueryRow(ctx,
		`INSERT INTO gpu_models (name, params, layers, kv_heads, head_dim, url, default_rps, default_latency, default_context_len,
			sliding_window, full_attn_layers, active_params, mla_kv_per_token,
			num_experts, experts_per_tok, shared_params, linear_state_per_layer)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		 RETURNING `+modelColumns,
		input.Name, input.Params, input.Layers, input.KVHeads, input.HeadDim, input.URL,
		input.DefaultRPS, input.DefaultLatency, input.DefaultCtxLen,
		input.SlidingWindow, input.FullAttnLayers, input.ActiveParams, input.MlaKvPerToken,
		input.NumExperts, input.ExpertsPerTok, input.SharedParams, input.LinearStatePerLayer,
	)
	m, err := scanModel(row)
	if err != nil {
		return nil, fmt.Errorf("create model: %w", err)
	}
	return m, nil
}

func (r *Repo) UpdateModel(ctx context.Context, id string, input ModelInput) (*LLMModel, error) {
	row := r.pool.QueryRow(ctx,
		`UPDATE gpu_models SET name=$1, params=$2, layers=$3, kv_heads=$4, head_dim=$5, url=$6,
		 default_rps=$7, default_latency=$8, default_context_len=$9,
		 sliding_window=$10, full_attn_layers=$11, active_params=$12, mla_kv_per_token=$13,
		 num_experts=$14, experts_per_tok=$15, shared_params=$16, linear_state_per_layer=$17
		 WHERE id=$18
		 RETURNING `+modelColumns,
		input.Name, input.Params, input.Layers, input.KVHeads, input.HeadDim, input.URL,
		input.DefaultRPS, input.DefaultLatency, input.DefaultCtxLen,
		input.SlidingWindow, input.FullAttnLayers, input.ActiveParams, input.MlaKvPerToken,
		input.NumExperts, input.ExpertsPerTok, input.SharedParams, input.LinearStatePerLayer, id,
	)
	m, err := scanModel(row)
	if err != nil {
		return nil, fmt.Errorf("update model %s: %w", id, err)
	}
	return m, nil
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
