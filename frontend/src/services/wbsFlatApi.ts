import type { WBSFlatData } from "../types";
import type { ModelChoice } from "../domain/modelPick";
import { streamJob, waitForJobResult } from "./api";

const BASE = "/api/projects";

async function request<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  if (!res.ok) {
    const text = await res.text().catch(() => "");
    throw new Error(`WBS API ${res.status}: ${text}`);
  }
  return res.json();
}

export async function getWBSFlat(projectId: string): Promise<WBSFlatData> {
  return request<WBSFlatData>(`${BASE}/${projectId}/wbs-flat`);
}

export async function putWBSFlat(projectId: string, data: WBSFlatData): Promise<{ status: string }> {
  return request<{ status: string }>(`${BASE}/${projectId}/wbs-flat`, {
    method: "PUT",
    body: JSON.stringify(data),
  });
}

export interface PushEstimatorResult {
  status: string;
  estimatorProjectId?: string;
  mapping?: {
    projectId: string;
    phases: Record<string, string>;
    epics: Record<string, string>;
    stories: Record<string, string>;
    tasks: Record<string, string>;
    risks?: Record<string, string>;
  };
  error?: string;
}

export async function pushWBSToEstimator(projectId: string, body?: { estimatorProjectName?: string; defaultRoleName?: string; estimateMode?: "full" | "ai" }): Promise<PushEstimatorResult> {
  return request<PushEstimatorResult>(`${BASE}/${projectId}/wbs-flat/push-to-estimator`, {
    method: "POST",
    body: body ? JSON.stringify(body) : undefined,
  });
}

export interface GitLabExportResult {
  status: string;
  gitlabProjectId?: number;
  gitlabProjectUrl?: string;
  filesCount?: number;
  warnings?: string[];
  error?: string;
}

export async function exportToGitLab(projectId: string, body?: { projectName?: string; displayName?: string; namespace?: string }): Promise<GitLabExportResult> {
  return request<GitLabExportResult>(`${BASE}/${projectId}/wbs-flat/export-to-gitlab`, {
    method: "POST",
    body: JSON.stringify(body || {}),
  });
}

/** Трек генерации задач: полная разработка, AI-разработка или оба (ADR-029). */
export type GenerateTrack = "full" | "ai" | "both";

/** Что пересоздать: выбранные эпики, истории и задачи (задача означает «задачи её истории»). Пусто — всё. */
export interface TaskScope { epics?: string[]; stories?: string[]; tasks?: string[] }

export async function generateTasks(projectId: string, track: GenerateTrack = "full", choice?: ModelChoice, scope?: TaskScope): Promise<WBSFlatData & { warnings?: string[] }> {
  const res = await fetch(`${BASE}/${projectId}/wbs-flat/generate-tasks`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ track, provider: choice?.provider, model: choice?.model, scope }),
  });
  if (!res.ok) {
    const text = await res.text().catch(() => "");
    throw new Error(`WBS API ${res.status}: ${text}`);
  }
  const created = await res.json();
  if (!created.jobId) {
    throw new Error("no jobId returned");
  }
  return waitForJobResult<WBSFlatData & { warnings?: string[] }>(created.jobId);
}

// ─── Генерация WBS агентом Hermes (ADR-030) ──────────────────────────────────

/**
 * Генерация WBS агентом Hermes: задача в очереди, ход работы — onProgress
 * (сообщения Hermes и ArcSpace), результат — WBS проекта после приёмки.
 */
export async function generateWithHermes(projectId: string, onProgress?: (message: string) => void): Promise<WBSFlatData> {
  const res = await fetch(`${BASE}/${projectId}/wbs-flat/generate-hermes`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    const err = new Error(body.error || `HTTP ${res.status}`) as Error & { code?: string };
    // Нет личного рантайма Hermes (ADR-045) — интерфейс откроет личный кабинет.
    err.code = body.code;
    throw err;
  }
  const { jobId } = (await res.json()) as { jobId?: string };
  if (!jobId) throw new Error("no jobId returned");
  return followHermesJob(jobId, onProgress);
}

/** Идущая генерация WBS Hermes проекта (после анализа она ставится сама) или null. */
export async function getActiveHermesJob(projectId: string): Promise<string | null> {
  const res = await fetch(`${BASE}/${projectId}/wbs-flat/hermes-job`);
  if (!res.ok) return null;
  const { jobId } = (await res.json()) as { jobId?: string };
  return jobId || null;
}

/** Ход генерации Hermes и её результат — WBS проекта. */
export async function followHermesJob(jobId: string, onProgress?: (message: string) => void): Promise<WBSFlatData> {
  let failure: Error | null = null;
  try {
    for await (const msg of streamJob(jobId)) {
      const data = (msg.data ?? {}) as { message?: string; error?: string; result?: WBSFlatData };
      if (msg.event === "progress" && data.message) onProgress?.(data.message);
      if (msg.event === "done" && data.result) return data.result;
      if (msg.event === "failed" || msg.event === "canceled") {
        failure = new Error(data.error || "генерация не удалась");
        break;
      }
    }
  } catch {
    // Поток оборвался (прокси, сеть) — задача продолжается на сервере: дождёмся опросом.
  }
  if (failure) throw failure;
  return waitForJobResult<WBSFlatData>(jobId);
}
