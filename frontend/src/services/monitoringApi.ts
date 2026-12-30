import { request } from "./http";
import type { MonitoringStatus, RecentJob } from "../types";

// Мониторинг observability-стека и консистентность артефактов.

/** Статус observability-стека (какие iframe-дашборды доступны). */
export async function fetchMonitoringStatus(): Promise<MonitoringStatus> {
  return request<MonitoringStatus>("/api/monitoring/status");
}

/** Последние AI-job из БД (для панели Jobs во вкладке «Мониторинг»). */
export async function fetchRecentJobs(limit = 50): Promise<RecentJob[]> {
  return request<RecentJob[]>(`/api/admin/jobs/recent?limit=${limit}`);
}

export interface ConsistencyFinding {
  category: string;
  severity: string;
  message: string;
  location?: string;
  suggestion?: string;
}

export interface QualityComponent {
  key: string;
  title: string;
  value: number;
  num?: number;
  den?: number;
  weight: number;
  applicable: boolean;
  misses?: string[];
}

export interface QualityDimension {
  key: string;
  title: string;
  value: number;
  weight: number;
  applicable: boolean;
  components: QualityComponent[];
}

/** Метрика качества Q (ADR-039): 0..100, вердикт pass|warn|fail|blocked|insufficient. */
export interface QualityReport {
  version: string;
  q: number;
  verdict: string;
  dimensions: QualityDimension[];
  violations?: string[];
}

export interface ConsistencyReport {
  score: number;
  verdict: string;
  findings: ConsistencyFinding[];
  quality?: QualityReport | null;
}

export interface ConsistencyHistoryItem {
  id: string;
  score: number;
  verdict: string;
  findings: ConsistencyFinding[];
  createdAt: string;
  quality?: QualityReport | null;
}

/** Проверка консистентности артефактов проекта (метрика дрейфа). */
export async function checkConsistency(projectId?: string): Promise<ConsistencyReport> {
  return request<ConsistencyReport>("/api/consistency/check", {
    method: "POST",
    body: JSON.stringify({ projectId: projectId ?? "" }),
  });
}

/** История отчётов консистентности проекта (новые сверху). */
export async function fetchConsistencyHistory(projectId: string): Promise<ConsistencyHistoryItem[]> {
  const res = await request<{ reports: ConsistencyHistoryItem[] }>(
    `/api/consistency/history?projectId=${encodeURIComponent(projectId)}`
  );
  return res.reports ?? [];
}
