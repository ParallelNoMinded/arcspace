import type { WBSFlatData } from "../types";
import { waitForJobResult } from "./api";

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

export async function syncWBSFromAnalysis(projectId: string): Promise<WBSFlatData> {
  return request<WBSFlatData>(`${BASE}/${projectId}/wbs-flat/sync-from-analysis`, {
    method: "POST",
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

export async function generateTasks(projectId: string, track: GenerateTrack = "full"): Promise<WBSFlatData & { warnings?: string[] }> {
  const res = await fetch(`${BASE}/${projectId}/wbs-flat/generate-tasks`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ track }),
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
