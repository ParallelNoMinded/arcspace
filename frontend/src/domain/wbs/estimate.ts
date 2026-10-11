/**
 * Оценка задач по нормированию (ADR-027) — чистые преобразования дерева WBS
 * перед расчётами Доли (calculations.ts), чтобы не трогать сами формулы:
 *
 *  - режим «AI» подставляет в estimatedHours часы AI-разработки (aiHours);
 *    у старых задач без aiHours остаётся полная оценка (fallback, помечается в UI);
 *  - задачи с normRisk = "pending" (нет норматива, ждут решения во вкладке
 *    «Риски») из итогов исключаются; "confirmed" считаются как обычные.
 */

import { calculateProjectSummary } from "./calculations";
import type { Task, ProjectSummary } from "./types";

export type EstimateMode = "full" | "ai";

/** Поля задачи, нужные для показа оценки (Task и строка таблицы WBS). */
export type EstimateInfo = Pick<
  Task,
  "estimatedHours" | "aiHours" | "normId" | "normTitle" | "normScale" | "estimateRationale" | "normRisk" | "estimateDetails" | "track"
>;

/** Задача без норматива ждёт решения во вкладке «Риски» и не входит в итоги. */
export function isPendingNorm(t: Pick<Task, "normRisk">): boolean {
  return t.normRisk === "pending";
}

/** У задачи есть AI-оценка (старые проекты её не имеют). */
export function hasAiHours(t: Pick<Task, "aiHours">): t is { aiHours: number } {
  return typeof t.aiHours === "number" && Number.isFinite(t.aiHours);
}

/** Часы задачи в выбранном режиме: AI без aiHours — полная оценка (fallback). */
export function taskHours(t: Pick<Task, "estimatedHours" | "aiHours">, mode: EstimateMode): number {
  if (mode === "ai" && hasAiHours(t)) return t.aiHours;
  return t.estimatedHours ?? 0;
}

/** В режиме AI часы взяты из полной оценки, потому что AI-оценки нет. */
export function isAiFallback(t: Pick<Task, "aiHours">, mode: EstimateMode): boolean {
  return mode === "ai" && !hasAiHours(t);
}

// ─── Преобразование дерева перед calculations.ts ──────────────────────────────

type WithTasks<T> = { tasks?: T[] };

export function estimateTask<T extends Task>(t: T, mode: EstimateMode): T {
  if (mode === "full") return t;
  return { ...t, estimatedHours: taskHours(t, mode) };
}

/** История для итогов: без задач, ждущих решения по риску, часы — по режиму. */
export function estimateStory<S extends WithTasks<Task>>(s: S, mode: EstimateMode): S {
  return { ...s, tasks: (s.tasks ?? []).filter((t) => !isPendingNorm(t)).map((t) => estimateTask(t, mode)) };
}

export function estimateEpic<E extends { stories?: WithTasks<Task>[] }>(e: E, mode: EstimateMode): E {
  return { ...e, stories: (e.stories ?? []).map((s) => estimateStory(s, mode)) };
}

export function estimatePhase<P extends { epics?: { stories?: WithTasks<Task>[] }[] }>(p: P, mode: EstimateMode): P {
  return { ...p, epics: (p.epics ?? []).map((e) => estimateEpic(e, mode)) };
}

export function estimateProject<P extends { phases?: { epics?: { stories?: WithTasks<Task>[] }[] }[] }>(
  p: P,
  mode: EstimateMode,
): P {
  return { ...p, phases: (p.phases ?? []).map((ph) => estimatePhase(ph, mode)) };
}

// ─── Сводка ───────────────────────────────────────────────────────────────────

function allTasks(p: { phases?: { epics?: { stories?: WithTasks<Task>[] }[] }[] }): Task[] {
  return (p.phases ?? []).flatMap((ph) => (ph.epics ?? []).flatMap((e) => (e.stories ?? []).flatMap((s) => s.tasks ?? [])));
}

export interface EstimateStats {
  /** Задач без норматива, ждущих решения (не в итогах). */
  pendingCount: number;
  /** Их часы в выбранном режиме — сколько «висит» вне итогов. */
  pendingHours: number;
  /** Задач, учтённых в режиме AI по полной оценке (нет aiHours). */
  aiFallbackCount: number;
}

export function estimateStats(
  p: { phases?: { epics?: { stories?: WithTasks<Task>[] }[] }[] },
  mode: EstimateMode,
): EstimateStats {
  let pendingCount = 0;
  let pendingHours = 0;
  let aiFallbackCount = 0;
  for (const t of allTasks(p)) {
    if (isPendingNorm(t)) {
      pendingCount += 1;
      pendingHours += taskHours(t, mode);
    } else if (isAiFallback(t, mode)) {
      aiFallbackCount += 1;
    }
  }
  return { pendingCount, pendingHours: Math.round(pendingHours * 100) / 100, aiFallbackCount };
}

/**
 * Сводка проекта по выбранной оценке. Счётчики узлов (фаз/…/задач) — по всему
 * дереву, включая задачи без норматива: они видны в WBS, но не в часах и стоимости.
 */
export function summarizeForEstimate(
  project: Parameters<typeof calculateProjectSummary>[0],
  mode: EstimateMode,
): ProjectSummary {
  const full = calculateProjectSummary(project);
  const counted = calculateProjectSummary(estimateProject(project, mode));
  return {
    ...counted,
    phaseCount: full.phaseCount,
    epicCount: full.epicCount,
    storyCount: full.storyCount,
    taskCount: full.taskCount,
  };
}

/** Часы для показа: до двух знаков, без хвостовых нулей. */
export function formatHours(h: number): string {
  return (Math.round(h * 100) / 100).toLocaleString("ru-RU", { maximumFractionDigits: 2 });
}

/** Склонение: plural(3, ["задача", "задачи", "задач"]) → "задачи". */
export function plural(n: number, forms: [string, string, string]): string {
  const m10 = n % 10;
  const m100 = n % 100;
  if (m10 === 1 && m100 !== 11) return forms[0];
  if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return forms[1];
  return forms[2];
}
