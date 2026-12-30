import type {
  CalculateRequest,
  GpuHardware,
  GpuInput,
  LLMModel,
  ModelInput,
  SizingResult,
} from "../types";

const BASE = "/api/gpu-calc";

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, init);
  if (!res.ok) {
    const body = await res.json().catch(() => ({ error: res.statusText }));
    throw new Error(body.error || res.statusText);
  }
  if (res.status === 204) return undefined as T;
  return res.json();
}

// Единый API-клиент GPU-калькулятора: расчёт (физическая модель TTFT/TPOT),
// CRUD каталогов моделей и GPU, импорт архитектуры с HuggingFace.
export const gpuCalcApi = {
  getModels: (): Promise<LLMModel[]> => request(`${BASE}/models`),

  // Совместимость со старыми вызовами каталогов.
  listModels: (): Promise<LLMModel[]> => request(`${BASE}/models`),

  getGpus: (): Promise<GpuHardware[]> => request(`${BASE}/gpus`),

  // Совместимость со старыми вызовами.
  listGPUs: (): Promise<GpuHardware[]> => request(`${BASE}/gpus`),

  calculate: (req: CalculateRequest): Promise<SizingResult[]> =>
    request(`${BASE}/calculate`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(req),
    }),

  createModel: (input: ModelInput): Promise<LLMModel> =>
    request(`${BASE}/models`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    }),

  updateModel: (id: string, input: ModelInput): Promise<LLMModel> =>
    request(`${BASE}/models/${encodeURIComponent(id)}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    }),

  deleteModel: (id: string): Promise<void> =>
    request(`${BASE}/models/${encodeURIComponent(id)}`, { method: "DELETE" }),

  createGPU: (input: GpuInput): Promise<GpuHardware> =>
    request(`${BASE}/gpus`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    }),

  updateGPU: (id: string, input: GpuInput): Promise<GpuHardware> =>
    request(`${BASE}/gpus/${encodeURIComponent(id)}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(input),
    }),

  deleteGPU: (id: string): Promise<void> =>
    request(`${BASE}/gpus/${encodeURIComponent(id)}`, { method: "DELETE" }),

  hfImport: (url: string): Promise<ModelInput> =>
    request(`${BASE}/hf-import?url=${encodeURIComponent(url)}`),

  // Новые API для сметы, режимов, резерва и чувствительности.
  estimate: (req: {
    modelName: string;
    totalGpus: number;
    replicas: number;
    provider: string;
    platform: string;
    pricePerHour: number;
    requestsPerMonth: number;
  }): Promise<{
    modelName: string;
    configuration: string;
    replicas: number;
    totalGpus: number;
    pricePerMonth: number;
    pricePer1000Reqs: number;
    requestsPerMonth: number;
    currency: string;
    provider: string;
    platform: string;
  }> =>
    request(`${BASE}/estimate`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(req),
    }),

  compareModes: (req: {
    modelName: string;
    totalGpus: number;
    replicas: number;
    requestsPerMonth: number;
    offers: any[];
  }): Promise<{
    modelName: string;
    baselineMode: string;
    comparisonModes: any[];
    bestMode: string;
    savingsPercent: number;
    savingsRub: number;
  }> =>
    request(`${BASE}/compare-modes`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(req),
    }),

  reserveN1: (req: {
    baseReplicas: number;
    gpuPerReplica: number;
    pricePerGPUHour: number;
  }): Promise<{
    baseReplicas: number;
    reserveReplicas: number;
    totalReplicas: number;
    additionalGpus: number;
    additionalCost: number;
    verdict: string;
  }> =>
    request(`${BASE}/reserve-n1`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(req),
    }),

  sensitivity: (req: {
    baseRps: number;
    baseReplicas: number;
    pricePerMonth: number;
  }): Promise<{
    baseRps: number;
    scenarios: any[];
    maxLoadRps: number;
    bottleneck: string;
  }> =>
    request(`${BASE}/sensitivity`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(req),
    }),
};
