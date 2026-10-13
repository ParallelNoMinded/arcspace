// Устаревшие схемы проекта: сервер сравнивает входы, из которых построена
// схема (паспорт, модель, истории, контракт API), с текущими.

import { useCallback, useEffect, useState } from "react";
import type { C4Tab } from "../../types";

/** Вкладка → изменившиеся входы. */
export type Staleness = Partial<Record<C4Tab, string[]>>;

export const INPUT_LABEL: Record<string, string> = {
  passport: "решения паспорта",
  model: "модель архитектуры",
  stories: "истории WBS",
  api: "контракт API",
};

const MODEL_TABS: C4Tab[] = ["c1", "c2", "c3", "deploy", "er"];

export async function fetchStaleness(projectId: string): Promise<Staleness> {
  const res = await fetch(`/api/projects/${encodeURIComponent(projectId)}/staleness`);
  if (!res.ok) return {};
  const body = await res.json().catch(() => ({}));
  return (body?.stale ?? {}) as Staleness;
}

/** Причина устаревания по-русски. */
export function staleReason(inputs: string[] | undefined): string {
  return (inputs ?? []).map((i) => INPUT_LABEL[i] ?? i).join(", ");
}

/**
 * Шаги обновления по порядку зависимостей: модель (по паспорту), затем
 * контракт API, затем Sequence. Одна вкладка модели перестраивает все её схемы.
 */
export function refreshPlan(stale: Staleness): { tab: C4Tab; feedback?: string }[] {
  const plan: { tab: C4Tab; feedback?: string }[] = [];
  if (MODEL_TABS.some((t) => stale[t])) {
    plan.push({ tab: "c2", feedback: "Приведи модель архитектуры в соответствие с паспортом: зафиксированные факты и решения выше обязательны. Остальное не меняй." });
  }
  if (stale.api) plan.push({ tab: "api" });
  if (stale.sequence) plan.push({ tab: "sequence" });
  return plan;
}

/** Устаревшие схемы проекта; перечитываются при смене версии схем. */
export function useStaleness(projectId: string | null, version: unknown): { stale: Staleness; reload: () => void } {
  const [stale, setStale] = useState<Staleness>({});
  const reload = useCallback(() => {
    if (!projectId || projectId === "saving...") { setStale({}); return; }
    fetchStaleness(projectId).then(setStale).catch(() => setStale({}));
  }, [projectId]);
  useEffect(() => {
    const t = window.setTimeout(reload, 400);
    return () => window.clearTimeout(t);
  }, [reload, version]);
  return { stale, reload };
}
