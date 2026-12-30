import { request } from "./http";
import type { QualityReport } from "./monitoringApi";

// Стабильность генераций: история прогонов и дрейф между ними (ADR-039, ADR-050).

export interface DriftComponent {
  key: string;
  title: string;
  similarity: number;
  weight: number;
  applicable: boolean;
  countA?: number;
  countB?: number;
  matched?: number;
  onlyA?: string[];
  onlyB?: string[];
}

export interface DriftSection {
  drift: number;
  applicable: boolean;
  components: DriftComponent[];
}

/** Дрейф D между двумя генерациями: 0 — идентичны, verdict excellent|ok|warn|alarm|insufficient. */
export interface DriftReport {
  version: string;
  drift: number;
  stability: number;
  verdict: string;
  sameInputs?: boolean;
  hoursA: number;
  hoursB: number;
  hoursDeltaPct: number;
  arch: DriftSection;
  wbs: DriftSection;
}

export interface RunDriftSummary {
  prevRunId: string;
  drift: number;
  verdict: string;
  hoursDeltaPct: number;
  inputsChanged?: string[];
}

export interface GenerationRun {
  id: string;
  kind: string;
  fresh: boolean;
  fingerprint: {
    prdHash: string;
    promptVersion: string;
    routes: Record<string, string>;
    normsHash?: string;
    pipeline: string;
  };
  quality?: QualityReport | null;
  driftPrev?: RunDriftSummary | null;
  createdAt: string;
}

export interface RunsDriftResult {
  drift: DriftReport;
  qualityA: QualityReport | null;
  qualityB: QualityReport | null;
  inputsChanged?: string[];
}

/** История генераций проекта (новые сверху, до 100). */
export async function fetchGenerationRuns(projectId: string): Promise<GenerationRun[]> {
  const res = await request<{ runs: GenerationRun[] }>(
    `/api/generation-runs?projectId=${encodeURIComponent(projectId)}`
  );
  return res.runs ?? [];
}

/** Дрейф между двумя прогонами истории (A — старый, B — новый). */
export async function fetchRunsDrift(runA: string, runB: string): Promise<RunsDriftResult> {
  return request<RunsDriftResult>("/api/drift", {
    method: "POST",
    body: JSON.stringify({ runA, runB }),
  });
}
