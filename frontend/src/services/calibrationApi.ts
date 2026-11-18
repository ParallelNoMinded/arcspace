// Калибровка Hermes (ADR-031): экспертная оценка «Доли» (CSV) против WBS проекта,
// разбор расхождений агентом Hermes и предложения к руководству по оценке,
// которые принимает или отклоняет человек (ADR-032).

import type { HermesUsage } from "../utils/hermesUsage";

export interface CalibMetrics {
  arcHours: number;
  expertHours: number;
  deltaPercent: number;
  arcTasks: number;
  expertTasks: number;
  arcStories: number;
  expertStories: number;
  matchedStories: number;
  matchedTasks: number;
  recall: number;
  precision: number;
  pairMape: number;
  pairMedianRatio: number;
  arcMedianHours: number;
  expertMedianHours: number;
  arcTasksPerStory: number;
  expertTasksPerStory: number;
}

export interface CalibGroupStat {
  name: string;
  arcHours: number;
  expertHours: number;
  arcTasks: number;
  expertTasks: number;
}

export interface CalibPair {
  epic: string;
  story: string;
  arcTask: string;
  arcHours: number;
  arcRole?: string;
  arcNorm?: string;
  expertTask: string;
  expertHours: number;
  expertRole?: string;
  similarity: number;
}

export interface CalibTaskRef {
  epic: string;
  story: string;
  task: string;
  role?: string;
  hours: number;
  norm?: string;
}

export interface CalibComparison {
  mlDelivery?: { hasDS: boolean; approved: boolean; docsVersion: number; estimateReviewed: boolean };
  track: "full" | "ai";
  metrics: CalibMetrics;
  byEpic?: CalibGroupStat[];
  byRole?: CalibGroupStat[];
  pairs?: CalibPair[];
  added?: CalibTaskRef[];
  removed?: CalibTaskRef[];
}

export type GuideSection = "benchmarks" | "lessons";

export interface GuideRule {
  id: string;
  section: GuideSection;
  text: string;
  confirmations: number;
  confidence: "high" | "medium" | "low" | string;
}

export interface GuideVersion {
  version: number;
  rules: GuideRule[];
  author: string;
  comment: string;
  runId?: string;
  createdAt: string;
}

export interface GuideVersionInfo {
  version: number;
  author: string;
  comment: string;
  runId?: string;
  ruleCount: number;
  createdAt: string;
}

export type ProposalAction = "add" | "update" | "remove";
export type ProposalStatus = "pending" | "accepted" | "rejected";

export interface CalibrationProposal {
  id: string;
  runId: string;
  action: ProposalAction;
  ruleId?: string;
  section: GuideSection | "";
  text: string;
  evidence: string;
  confidence: string;
  baseText?: string;
  baseVersion: number;
  status: ProposalStatus;
  decidedBy?: string;
  decidedAt?: string;
  decisionNote?: string;
  appliedVersion?: number;
  appliedText?: string;
  createdAt: string;
}

export interface ProposalStats {
  pending: number;
  accepted: number;
  rejected: number;
}

export type CalibrationStatus = "compared" | "analyzing" | "done" | "failed";

export interface CalibrationRun {
  id: string;
  projectId: string;
  projectTitle?: string;
  author: string;
  fileName: string;
  expertProjectName: string;
  track: "full" | "ai";
  comparison?: CalibComparison;
  status: CalibrationStatus;
  jobId?: string;
  report?: string;
  proposals?: CalibrationProposal[];
  proposalStats: ProposalStats;
  /** Токены, потраченные Hermes на анализ. */
  usage?: HermesUsage;
  error?: string;
  createdAt: string;
  updatedAt: string;
}

const BASE = "/api/calibration/runs";

async function json<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || `HTTP ${res.status}`);
  }
  return res.json() as Promise<T>;
}

export function listCalibrationRuns(projectId?: string): Promise<CalibrationRun[]> {
  const q = projectId ? `?projectId=${encodeURIComponent(projectId)}` : "";
  return fetch(BASE + q).then((r) => json<CalibrationRun[]>(r));
}

export function getCalibrationRun(id: string): Promise<CalibrationRun> {
  return fetch(`${BASE}/${id}`).then((r) => json<CalibrationRun>(r));
}

/** Загрузить CSV «Доли» для проекта: сравнение сразу, анализ Hermes — в очереди. */
export function createCalibrationRun(projectId: string, track: "full" | "ai", file: File): Promise<CalibrationRun> {
  const form = new FormData();
  form.append("projectId", projectId);
  form.append("track", track);
  form.append("file", file);
  return fetch(BASE, { method: "POST", body: form }).then((r) => json<CalibrationRun>(r));
}

export function analyzeCalibrationRun(id: string): Promise<CalibrationRun> {
  return fetch(`${BASE}/${id}/analyze`, { method: "POST" }).then((r) => json<CalibrationRun>(r));
}

// ─── Предложения и руководство по оценке ─────────────────────────────────────

function post<T>(url: string, body?: unknown): Promise<T> {
  return fetch(url, {
    method: "POST",
    headers: body === undefined ? undefined : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  }).then((r) => json<T>(r));
}

export interface ProposalDecision {
  proposal: CalibrationProposal;
  guide: GuideVersion;
}

/** Принять предложение; text — исправленная формулировка (пусто — как предложил Hermes). */
export function acceptProposal(id: string, text?: string): Promise<ProposalDecision> {
  return post(`/api/calibration/proposals/${id}/accept`, text ? { text } : {});
}

export function rejectProposal(id: string, note?: string): Promise<ProposalDecision> {
  return post(`/api/calibration/proposals/${id}/reject`, note ? { note } : {});
}

export function getEstimationGuide(): Promise<{ current: GuideVersion; versions: GuideVersionInfo[] }> {
  return fetch("/api/estimation-guide").then((r) => json(r));
}

export function getGuideVersion(version: number): Promise<GuideVersion> {
  return fetch(`/api/estimation-guide/versions/${version}`).then((r) => json<GuideVersion>(r));
}

/** Откат: новая версия с правилами выбранной. */
export function rollbackGuide(version: number): Promise<GuideVersion> {
  return post("/api/estimation-guide/rollback", { version });
}
