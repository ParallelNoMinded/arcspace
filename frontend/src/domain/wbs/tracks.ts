/**
 * Треки задач WBS (ADR-029): у полной разработки и у AI-разработки свои наборы
 * задач под общими фазами, эпиками и историями. Задача AI-трека помечена
 * track = "ai", её estimatedHours — часы AI-разработки. Режим «AI» показывает
 * задачи AI-трека; пока он не сгенерирован — задачи полной разработки с их
 * AI-оценкой (как до появления треков).
 */

import type { EstimateMode } from "./estimate";

export type TaskTrack = "full" | "ai";

export function isAiTask(t: { track?: string | null }): boolean {
  return t.track === "ai";
}

export function taskTrack(t: { track?: string | null }): TaskTrack {
  return isAiTask(t) ? "ai" : "full";
}

export function hasAiTrack(tasks: { track?: string | null }[]): boolean {
  return tasks.some(isAiTask);
}

/** Чьи задачи показывает режим оценки. */
export function trackForMode(tasks: { track?: string | null }[], mode: EstimateMode): TaskTrack {
  return mode === "ai" && hasAiTrack(tasks) ? "ai" : "full";
}

/** Задачи, видимые в режиме оценки. */
export function tasksForMode<T extends { track?: string | null }>(tasks: T[], mode: EstimateMode): T[] {
  const track = trackForMode(tasks, mode);
  return tasks.filter((t) => taskTrack(t) === track);
}

export const TRACK_LABEL: Record<TaskTrack, string> = { full: "Полная разработка", ai: "AI-разработка" };
