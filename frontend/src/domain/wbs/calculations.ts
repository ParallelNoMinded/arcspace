/**
 * Расчёт стоимости WBS — перенос из project-estimator (Доля), src/domain/calculations.ts.
 * Формулы должны совпадать с Долей один-в-один.
 *
 *   TaskCost = estimatedHours × effectiveRate × riskMultiplier
 *   effectiveRate = task.customRate ?? role.defaultRate
 *
 * Агрегация снизу вверх: Task → Story → Epic → Phase → Project.
 * Риски, привязанные к узлу, дают множитель через deriveRiskMultiplier (max);
 * task.riskMultiplier — fallback для задач без рисков. Часы — всегда «сырые»,
 * множитель риска влияет только на стоимость.
 */

import type {
  Task,
  Story,
  Epic,
  Phase,
  Project,
  Role,
  TaskCostResult,
  StoryTotals,
  EpicTotals,
  PhaseTotals,
  ProjectSummary,
  RoleBreakdownEntry,
} from "./types";

type RiskLike = { multiplier: number };
type TaskWithRole = Task & { role: Role };
type StoryWithTasks = Story & { tasks: TaskWithRole[]; risks?: RiskLike[] };
type EpicWithStories = Epic & { stories: StoryWithTasks[]; risks?: RiskLike[] };
type PhaseWithEpics = Phase & { epics: EpicWithStories[]; risks?: RiskLike[] };

// ─── Task ─────────────────────────────────────────────────────────────────────

export function calculateTaskCost(task: TaskWithRole): TaskCostResult {
  const rate = task.customRate ?? task.role.defaultRate;
  const baseCost = task.estimatedHours * rate;
  const riskMultiplier = (task.risks?.length ?? 0) > 0
    ? deriveRiskMultiplier(task.risks!.map((r) => r.multiplier))
    : task.riskMultiplier;
  const adjustedCost = baseCost * riskMultiplier;

  return {
    taskId: task.id,
    taskName: task.name,
    roleId: task.role.id,
    roleName: task.role.name,
    hours: task.estimatedHours,
    rate,
    baseCost,
    riskMultiplier,
    adjustedCost,
  };
}

// ─── Story ────────────────────────────────────────────────────────────────────

export function calculateStoryTotals(story: StoryWithTasks): StoryTotals {
  const taskBreakdown = (story.tasks as TaskWithRole[])
    .slice()
    .sort((a, b) => a.orderIndex - b.orderIndex)
    .map(calculateTaskCost);

  const storyRiskMultiplier = deriveRiskMultiplier((story.risks ?? []).map((r) => r.multiplier));
  const baseCost = sum(taskBreakdown.map((t) => t.baseCost));
  const taskTotalCost = sum(taskBreakdown.map((t) => t.adjustedCost));

  return {
    storyId: story.id,
    storyName: story.name,
    totalHours: sum(taskBreakdown.map((t) => t.hours)),
    baseCost,
    totalCost: round2(taskTotalCost * storyRiskMultiplier),
    riskMultiplier: storyRiskMultiplier,
    taskBreakdown,
  };
}

// ─── Epic ─────────────────────────────────────────────────────────────────────

export function calculateEpicTotals(epic: EpicWithStories): EpicTotals {
  const storyBreakdown = (epic.stories as StoryWithTasks[])
    .slice()
    .sort((a, b) => a.orderIndex - b.orderIndex)
    .map(calculateStoryTotals);

  const epicRiskMultiplier = deriveRiskMultiplier((epic.risks ?? []).map((r) => r.multiplier));
  const storyTotalCost = sum(storyBreakdown.map((s) => s.totalCost));

  return {
    epicId: epic.id,
    epicName: epic.name,
    totalHours: sum(storyBreakdown.map((s) => s.totalHours)),
    baseCost: sum(storyBreakdown.map((s) => s.baseCost)),
    totalCost: round2(storyTotalCost * epicRiskMultiplier),
    riskMultiplier: epicRiskMultiplier,
    storyBreakdown,
  };
}

// ─── Phase ────────────────────────────────────────────────────────────────────

export function calculatePhaseTotals(phase: PhaseWithEpics): PhaseTotals {
  const epicBreakdown = (phase.epics as EpicWithStories[])
    .slice()
    .sort((a, b) => a.orderIndex - b.orderIndex)
    .map(calculateEpicTotals);

  const phaseRiskMultiplier = deriveRiskMultiplier((phase.risks ?? []).map((r) => r.multiplier));
  const epicTotalCost = sum(epicBreakdown.map((e) => e.totalCost));

  return {
    phaseId: phase.id,
    phaseName: phase.name,
    totalHours: sum(epicBreakdown.map((e) => e.totalHours)),
    baseCost: sum(epicBreakdown.map((e) => e.baseCost)),
    totalCost: round2(epicTotalCost * phaseRiskMultiplier),
    epicBreakdown,
  };
}

/** Project-owned ceiling rates (внутренние проекты Доли). Missing or invalid values are explicitly zero. */
export function internalRoleRate(rates: unknown, roleId: string): number {
  if (!rates || typeof rates !== "object" || Array.isArray(rates)) return 0;
  const value = (rates as Record<string, unknown>)[roleId];
  return typeof value === "number" && Number.isFinite(value) && value >= 0 ? value : 0;
}

// ─── Project ──────────────────────────────────────────────────────────────────

export function calculateProjectSummary(
  project: Project & { phases: PhaseWithEpics[]; risks?: RiskLike[] }
): ProjectSummary {
  const phaseBreakdown = (project.phases as PhaseWithEpics[])
    .slice()
    .sort((a, b) => a.orderIndex - b.orderIndex)
    .map(calculatePhaseTotals);

  const roleBreakdown = calculateRoleBreakdown(phaseBreakdown);

  let epicCount = 0;
  let storyCount = 0;
  let taskCount = 0;
  for (const phase of project.phases) {
    epicCount += phase.epics.length;
    for (const epic of phase.epics) {
      storyCount += epic.stories.length;
      for (const story of epic.stories) {
        taskCount += story.tasks.length;
      }
    }
  }

  const phaseTotalCost = sum(phaseBreakdown.map((p) => p.totalCost));
  const projectRiskMultiplier = deriveRiskMultiplier((project.risks ?? []).map((r) => r.multiplier));

  return {
    projectId: project.id,
    projectName: project.name,
    currency: project.currency,
    totalHours: sum(phaseBreakdown.map((p) => p.totalHours)),
    baseCost: sum(phaseBreakdown.map((p) => p.baseCost)),
    totalCost: round2(phaseTotalCost * projectRiskMultiplier),
    phaseBreakdown,
    roleBreakdown,
    phaseCount: project.phases.length,
    epicCount,
    storyCount,
    taskCount,
  };
}

// ─── Role breakdown ───────────────────────────────────────────────────────────

export function calculateRoleBreakdown(phaseBreakdown: PhaseTotals[]): RoleBreakdownEntry[] {
  const map = new Map<string, RoleBreakdownEntry>();

  for (const phase of phaseBreakdown) {
    for (const epic of phase.epicBreakdown) {
      for (const story of epic.storyBreakdown) {
        for (const task of story.taskBreakdown) {
          const existing = map.get(task.roleId);
          if (existing) {
            existing.totalHours += task.hours;
            existing.totalCost += task.adjustedCost;
            existing.taskCount += 1;
          } else {
            map.set(task.roleId, {
              roleId: task.roleId,
              roleName: task.roleName,
              totalHours: task.hours,
              totalCost: task.adjustedCost,
              taskCount: 1,
            });
          }
        }
      }
    }
  }

  return Array.from(map.values()).sort((a, b) => b.totalCost - a.totalCost);
}

// ─── Risk multiplier ──────────────────────────────────────────────────────────

export function deriveRiskMultiplier(
  riskMultipliers: number[],
  strategy: "max" | "bounded-product" = "max"
): number {
  if (riskMultipliers.length === 0) return 1.0;

  if (strategy === "max") {
    return Math.max(...riskMultipliers);
  }

  // bounded-product: cap at 2.0 to prevent runaway estimates
  const product = riskMultipliers.reduce((acc, m) => acc * m, 1.0);
  return Math.min(product, 2.0);
}

// ─── WBS code generation ──────────────────────────────────────────────────────

export function generateWBSCode(
  phaseIndex: number,
  epicIndex?: number,
  storyIndex?: number,
  taskIndex?: number
): string {
  const parts: number[] = [phaseIndex + 1];
  if (epicIndex !== undefined) parts.push(epicIndex + 1);
  if (storyIndex !== undefined) parts.push(storyIndex + 1);
  if (taskIndex !== undefined) parts.push(taskIndex + 1);
  return parts.join(".");
}

// ─── Utilities ────────────────────────────────────────────────────────────────

function sum(values: number[]): number {
  return values.reduce((acc, v) => acc + v, 0);
}

export function round2(n: number): number {
  return Math.round(n * 100) / 100;
}

export function formatCurrency(amount: number, currency = "RUB"): string {
  const locale = currency === "RUB" ? "ru-RU" : "en-US";
  return new Intl.NumberFormat(locale, {
    style: "currency",
    currency,
    maximumFractionDigits: 0,
  }).format(amount);
}
