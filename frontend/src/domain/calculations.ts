import type { WBSFlatData, WBSTask } from "../types";
import { ROLE_MAP } from "./roles";

export function getTaskRate(task: WBSTask): number {
  if (task.customRate != null && task.customRate > 0) return task.customRate;
  const role = task.roleName ? ROLE_MAP.get(task.roleName) : undefined;
  return role?.defaultRate ?? 3000;
}

export function calculateTaskCost(task: WBSTask): number {
  const hours = task.estimatedHours || 0;
  const rate = getTaskRate(task);
  const multiplier = task.riskMultiplier ?? 1.0;
  return Math.round(hours * rate * multiplier);
}

export function calculateTaskCostDisplay(task: WBSTask): string {
  return calculateTaskCost(task).toLocaleString("ru-RU");
}

export interface SummaryTotals {
  totalHours: number;
  totalCost: number;
  phaseCount: number;
  epicCount: number;
  storyCount: number;
  taskCount: number;
}

export function calculateSummary(data: WBSFlatData): SummaryTotals {
  const totalHours = data.tasks.reduce((s, t) => s + (t.estimatedHours || 0), 0);
  const totalCost = data.tasks.reduce((s, t) => s + calculateTaskCost(t), 0);
  return {
    totalHours: Math.round(totalHours * 10) / 10,
    totalCost,
    phaseCount: data.phases.length,
    epicCount: data.epics.length,
    storyCount: data.stories.length,
    taskCount: data.tasks.length,
  };
}

export function generateWBSNumber(phaseIdx: number, epicIdx?: number, storyIdx?: number, taskIdx?: number): string {
  let code = `${phaseIdx + 1}`;
  if (epicIdx != null) code += `.${epicIdx + 1}`;
  if (storyIdx != null) code += `.${storyIdx + 1}`;
  if (taskIdx != null) code += `.${taskIdx + 1}`;
  return code;
}
