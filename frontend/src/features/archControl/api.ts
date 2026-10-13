// Клиент API графа и паспорта. Единственная точка связи модуля с бэкендом:
// смена транспорта или эндпоинтов не затрагивает экраны.

import { waitForJobResult } from "../../services/api";
import type { ModelChoice } from "../../domain/modelPick";
import type { CodeDrift, CodeModelUpload, ControlView, ControlViewKind, DecisionDraft, GraphDrift, GraphResponse, Passport, Revision, WBSPlanResponse } from "./types";

async function call<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, { headers: { "Content-Type": "application/json" }, ...init });
  const text = await res.text();
  const body = text ? JSON.parse(text) : {};
  if (!res.ok) {
    const err = new Error(body.error || `HTTP ${res.status}`) as Error & { status?: number };
    err.status = res.status;
    throw err;
  }
  return body as T;
}

const base = (projectId: string) => `/api/projects/${encodeURIComponent(projectId)}`;

export const archControlApi = {
  graph: (projectId: string) => call<GraphResponse>(`${base(projectId)}/graph`),
  revisions: (projectId: string) => call<Revision[]>(`${base(projectId)}/graph/revisions`),
  snapshot: (projectId: string, reason: string) =>
    call<{ rev: number }>(`${base(projectId)}/graph/revisions`, { method: "POST", body: JSON.stringify({ reason }) }),
  setBaseline: (projectId: string, rev = 0) =>
    call<{ baselineRev: number }>(`${base(projectId)}/graph/baseline`, { method: "POST", body: JSON.stringify({ rev }) }),
  view: (projectId: string, kind: ControlViewKind) => call<ControlView>(`${base(projectId)}/views/${kind}`),
  diff: (projectId: string, from: number, to = 0) =>
    call<GraphDrift>(`${base(projectId)}/graph/diff?from=${from}&to=${to}`),

  /** Паспорт проекта; null — ещё не построен. */
  passport: async (projectId: string): Promise<Passport | null> => {
    try {
      return await call<Passport>(`${base(projectId)}/passport`);
    } catch (e) {
      if ((e as { status?: number }).status === 404) return null;
      throw e;
    }
  },
  /** Построить паспорт (фоновая задача) и дождаться результата. */
  extractPassport: async (projectId: string, choice: ModelChoice): Promise<Passport> => {
    const { jobId } = await call<{ jobId: string }>(`${base(projectId)}/passport/extract`, {
      method: "POST",
      body: JSON.stringify(choice ? { provider: choice.provider, model: choice.model } : {}),
    });
    return waitForJobResult<Passport>(jobId);
  },
  setFact: (projectId: string, factId: string, status: string, value = "") =>
    call<Passport>(`${base(projectId)}/passport/facts/${encodeURIComponent(factId)}`, {
      method: "PUT", body: JSON.stringify({ status, value }),
    }),
  decide: (projectId: string, gapId: string, alternative: string, rationale = "") =>
    call<Passport>(`${base(projectId)}/passport/gaps/${encodeURIComponent(gapId)}/decide`, {
      method: "POST", body: JSON.stringify({ alternative, rationale }),
    }),
  reopen: (projectId: string, gapId: string) =>
    call<Passport>(`${base(projectId)}/passport/gaps/${encodeURIComponent(gapId)}/reopen`, { method: "POST" }),
  /** Оформить находку решением архитектора (паспорт создаётся, если его нет). */
  recordDecision: (projectId: string, d: DecisionDraft) =>
    call<Passport>(`${base(projectId)}/passport/decisions`, { method: "POST", body: JSON.stringify(d) }),
  revokeDecision: (projectId: string, id: string) =>
    call<Passport>(`${base(projectId)}/passport/decisions/${encodeURIComponent(id)}/revoke`, { method: "POST" }),

  /** Сверка «дизайн ↔ код»; null — модель кода ещё не загружена. */
  codeDrift: async (projectId: string): Promise<CodeDrift | null> => {
    try {
      return await call<CodeDrift>(`${base(projectId)}/code-drift`);
    } catch (e) {
      if ((e as { status?: number }).status === 404) return null;
      throw e;
    }
  },
  uploadCodeModel: (projectId: string, m: CodeModelUpload) =>
    call<CodeDrift>(`${base(projectId)}/code-model`, { method: "PUT", body: JSON.stringify(m) }),

  wbsPlan: (projectId: string) => call<WBSPlanResponse>(`${base(projectId)}/wbs-plan`),
  /** Эталонный WBS архитектора: выгрузка WBS или список задач {phase, name, hours}. */
  setReference: (projectId: string, wbs: unknown) =>
    call<WBSPlanResponse>(`${base(projectId)}/wbs-plan/reference`, { method: "PUT", body: JSON.stringify(wbs) }),
  /** Добавить работы в WBS; пусто — все непокрытые с решённой мерой. */
  applyPlan: (projectId: string, items: string[] = []) =>
    call<WBSPlanResponse & { added: number }>(`${base(projectId)}/wbs-plan/apply`, { method: "POST", body: JSON.stringify({ items }) }),
};
