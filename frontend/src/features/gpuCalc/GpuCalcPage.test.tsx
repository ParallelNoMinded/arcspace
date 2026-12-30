import { describe, it, expect, beforeEach, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { GpuCalcPage } from "./GpuCalcPage";
import type { LLMModel, GpuHardware, SizingResult } from "../../types";

// Гибридная модель: 16 full-attention слоёв из 64 (как Qwen3-Next) — сценарий,
// в котором прежний калькулятор завышал KV-кэш вчетверо.
const model: LLMModel = {
  id: "m1", name: "qwen-hybrid-27b", params: 27_000_000_000, layers: 64,
  kv_heads: 4, head_dim: 256, url: "", default_rps: 5, default_latency: 0,
  default_context_len: 8192, sliding_window: 0, full_attn_layers: 16,
  active_params: 0, mla_kv_per_token: 0, num_experts: 0, experts_per_tok: 0,
  shared_params: 0, linear_state_per_layer: 0,
};

const gpu: GpuHardware = {
  id: "g1", name: "RTX 3090 (24GB)", vram_gb: 24, bandwidth_gb_s: 936,
  tflops_fp16: 142, tflops_fp8: 0,
};

const infeasible: SizingResult = {
  model_name: model.name, gpu: "RTX 3090 (24GB)", total_gpus: 0, replicas: 0,
  tensor_parallel: 0, pipeline_parallel: 1, working_batch: 0, max_batch_by_vram: 0, ttft_sec: 0, tpot_sec: 0,
  avg_latency_sec: 0, tokens_per_sec_stream: 0, rps_capacity: 0, total_tokens_per_sec: 0,
  weights_gb: 0, kv_cache_gb: 0, overhead_gb: 0, total_vram_per_gpu: 0,
  vram_capacity_gb: 24, vram_utilization_pct: 0, vcpu: 0, ram_gb: 0, quant: 16,
  kv_quant: 16, feasible: false,
  reason: "Не помещается даже на 8 GPU (TP=8): веса 931.3 GiB",
  estimate_source: "analytical",
  limitations: ["Рекуррентное состояние линейных слоёв не моделируется."],
  gpus_per_rps: 0,
};

const { apiMock } = vi.hoisted(() => ({
  apiMock: {
    getModels: vi.fn(), getGpus: vi.fn(), listModels: vi.fn(), listGPUs: vi.fn(),
    calculate: vi.fn(), createModel: vi.fn(), updateModel: vi.fn(), deleteModel: vi.fn(),
    createGPU: vi.fn(), updateGPU: vi.fn(), deleteGPU: vi.fn(), hfImport: vi.fn(),
  },
}));

vi.mock("../../services/gpuCalcApi", () => ({ gpuCalcApi: apiMock }));

const calcButton = () =>
  screen.findByRole("button", { name: /Рассчитать конфигурацию/i });

describe("GpuCalcPage — KV-квант и честная выдача", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    apiMock.getModels.mockResolvedValue([model]);
    apiMock.getGpus.mockResolvedValue([gpu]);
    apiMock.calculate.mockResolvedValue([]);
  });

  it("по умолчанию отправляет kv_quant, равный кванту весов", async () => {
    const user = userEvent.setup();
    render(<GpuCalcPage />);
    await user.click(await calcButton());

    expect(apiMock.calculate).toHaveBeenCalledTimes(1);
    expect(apiMock.calculate.mock.calls[0][0]).toMatchObject({
      quant: 16,
      kv_quant: 16,
      model_ids: [model.id],
    });
    // GPU не выбран руками — калькулятор сам возьмёт самую ёмкую из каталога.
    expect(apiMock.calculate.mock.calls[0][0].gpu_hardware_id).toBeUndefined();
  });

  it("независимый KV-квант уходит отдельно от кванта весов", async () => {
    const user = userEvent.setup();
    render(<GpuCalcPage />);

    const kvCard = (await screen.findByText(/2b\. Точность KV-кэша/))
      .closest("label")?.parentElement as HTMLElement;
    await user.click(within(kvCard).getByRole("button", { name: /FP8/ }));
    await user.click(await calcButton());

    expect(apiMock.calculate).toHaveBeenCalledTimes(1);
    expect(apiMock.calculate.mock.calls[0][0]).toMatchObject({
      quant: 16,
      kv_quant: 8,
    });
  });

  it("недопустимая конфигурация показывает причину, а не нули", async () => {
    apiMock.calculate.mockResolvedValue([infeasible]);
    const user = userEvent.setup();
    render(<GpuCalcPage />);
    await user.click(await calcButton());

    expect(await screen.findByText(/Не помещается даже на 8 GPU/)).toBeInTheDocument();
    expect(screen.getByText("Нет допустимой топологии")).toBeInTheDocument();
    expect(screen.getByText(/не бенчмарк/)).toBeInTheDocument();
    expect(screen.queryByText("Рекомендуемая конфигурация")).not.toBeInTheDocument();
  });
});