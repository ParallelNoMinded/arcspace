// Клиент API алертов и журнала LLM-вызовов (admin). Единственная точка связи
// модуля с бэкендом.

export interface Alert {
  id: number;
  key: string;
  ruleId: string;
  severity: "critical" | "high" | "medium";
  title: string;
  detail?: string;
  /** "monitoring:<tab>" | "project:<id>:<section>" */
  link?: string;
  status: "firing" | "resolved";
  firedAt: string;
  lastSeenAt: string;
  resolvedAt?: string;
  ackBy?: string;
  ackAt?: string;
}

export interface LLMCall {
  at: string;
  provider: string;
  model: string;
  purpose?: string;
  promptVersion?: string;
  outcome: "ok" | "error";
  error?: string;
  durationMs: number;
  promptTokens: number;
  completionTokens: number;
  costUsd: number;
}

export interface LLMStat {
  model: string;
  purpose: string;
  calls: number;
  errors: number;
  avgMs: number;
  p95Ms: number;
  tokens: number;
  costUsd: number;
}

export interface LLMCallFilter { hours?: number; model?: string; purpose?: string; outcome?: string; limit?: number }

async function call<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, { headers: { "Content-Type": "application/json" }, ...init });
  const text = await res.text();
  const body = text ? JSON.parse(text) : {};
  if (!res.ok) throw new Error(body.error || `HTTP ${res.status}`);
  return body as T;
}

const query = (f: Record<string, string | number | undefined>) =>
  Object.entries(f).filter(([, v]) => v !== undefined && v !== "").map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`).join("&");

export const monitoringApi = {
  alerts: (history = false) => call<Alert[]>(`/api/monitoring/alerts${history ? "?history=1" : ""}`),
  ack: (id: number) => call<{ ok: boolean }>(`/api/monitoring/alerts/${id}/ack`, { method: "POST" }),
  llmCalls: (f: LLMCallFilter = {}) => call<LLMCall[]>(`/api/monitoring/llm/calls?${query({ ...f })}`),
  llmStats: (hours = 24) => call<LLMStat[]>(`/api/monitoring/llm/stats?hours=${hours}`),
};

export const SEVERITY_LABEL: Record<Alert["severity"], string> = { critical: "критично", high: "высокая", medium: "средняя" };
export const SEVERITY_BADGE: Record<Alert["severity"], string> = { critical: "badge badge-danger", high: "badge badge-warning", medium: "badge badge-info" };
