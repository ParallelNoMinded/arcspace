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

export async function listModels(): Promise<import("../types").LLMModel[]> {
  return request(`${BASE}/models`);
}

export async function createModel(input: import("../types").ModelInput): Promise<import("../types").LLMModel> {
  return request(`${BASE}/models`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
}

export async function updateModel(id: string, input: import("../types").ModelInput): Promise<import("../types").LLMModel> {
  return request(`${BASE}/models/${encodeURIComponent(id)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
}

export async function deleteModel(id: string): Promise<void> {
  return request(`${BASE}/models/${encodeURIComponent(id)}`, { method: "DELETE" });
}

export async function listGPUs(): Promise<import("../types").GpuHardware[]> {
  return request(`${BASE}/gpus`);
}

export async function createGPU(input: import("../types").GpuInput): Promise<import("../types").GpuHardware> {
  return request(`${BASE}/gpus`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
}

export async function updateGPU(id: string, input: import("../types").GpuInput): Promise<import("../types").GpuHardware> {
  return request(`${BASE}/gpus/${encodeURIComponent(id)}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
}

export async function deleteGPU(id: string): Promise<void> {
  return request(`${BASE}/gpus/${encodeURIComponent(id)}`, { method: "DELETE" });
}

export async function calculate(req: import("../types").CalculateRequest): Promise<import("../types").SizingResult[]> {
  return request(`${BASE}/calculate`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(req),
  });
}

export async function hfImport(url: string): Promise<import("../types").ModelInput> {
  return request(`${BASE}/hf-import?url=${encodeURIComponent(url)}`);
}
