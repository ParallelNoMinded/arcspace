// Предложенная ревизия модели архитектуры (сервер: arch_proposal.go).

export interface ModelChange {
  id: string;
  kind: string;
  op: "added" | "removed" | "changed";
  label: string;
  before?: string;
  after?: string;
  baseline?: boolean;
}

export interface ModelProposal {
  id: string;
  baseRev: number;
  changes: ModelChange[];
  summary: string;
  feedback?: string;
  provenance?: { llm?: string; action?: string; by?: string; at: string };
  createdAt: string;
}

async function call<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, { headers: { "Content-Type": "application/json" }, ...init });
  const text = await res.text();
  const body = text ? JSON.parse(text) : {};
  if (!res.ok) throw new Error(body.error || `HTTP ${res.status}`);
  return body as T;
}

const base = (projectId: string) => `/api/projects/${encodeURIComponent(projectId)}/model-proposal`;

export const proposalApi = {
  get: (projectId: string) => call<ModelProposal>(base(projectId)),
  accept: (projectId: string, changes: string[]) =>
    call<{ applied: number }>(`${base(projectId)}/accept`, { method: "POST", body: JSON.stringify({ changes }) }),
  reject: (projectId: string) => call<{ ok: boolean }>(base(projectId), { method: "DELETE" }),
};
