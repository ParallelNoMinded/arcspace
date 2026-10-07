import { describe, expect, it } from "vitest";
import { calculateStoryTotals } from "./calculations";
import { estimateStats, estimateStory, plural, summarizeForEstimate, taskHours } from "./estimate";
import type { Role, WBSProject, WBSTask } from "./types";

const role: Role = { id: "be", name: "Backend", defaultRate: 1000, unit: "hour", isActive: true };

function task(id: string, patch: Partial<WBSTask>): WBSTask {
  return { id, storyId: "s1", name: id, roleId: "be", estimatedHours: 10, riskMultiplier: 1, orderIndex: 0, role, risks: [], ...patch };
}

function project(tasks: WBSTask[]): WBSProject {
  return {
    id: "p", name: "P", currency: "RUB", risks: [],
    phases: [{
      id: "ph", projectId: "p", name: "Ф", orderIndex: 0, risks: [],
      epics: [{
        id: "e", phaseId: "ph", name: "Э", orderIndex: 0, risks: [],
        stories: [{ id: "s1", epicId: "e", name: "И", orderIndex: 0, risks: [], tasks }],
      }],
    }],
  };
}

const normed = task("t1", { estimatedHours: 10, aiHours: 2, normId: "N-1", orderIndex: 0 });
const pending = task("t2", { estimatedHours: 6, aiHours: 1, normRisk: "pending", orderIndex: 1 });
const confirmed = task("t3", { estimatedHours: 4, aiHours: 0.5, normRisk: "confirmed", orderIndex: 2 });
const legacy = task("t4", { estimatedHours: 3, orderIndex: 3 }); // старый проект: без aiHours

describe("оценка по нормированию (ADR-027)", () => {
  it("итоги не включают задачи без норматива (pending), подтверждённые — включают", () => {
    const s = summarizeForEstimate(project([normed, pending, confirmed, legacy]), "full");
    expect(s.totalHours).toBe(10 + 4 + 3);
    expect(s.baseCost).toBe((10 + 4 + 3) * 1000);
    expect(s.totalCost).toBe((10 + 4 + 3) * 1000);
    // Счётчики — по всему дереву: задача без норматива видна в WBS.
    expect(s.taskCount).toBe(4);
  });

  it("режим AI считает по aiHours, без aiHours — по полной оценке", () => {
    const s = summarizeForEstimate(project([normed, pending, confirmed, legacy]), "ai");
    expect(s.totalHours).toBe(2 + 0.5 + 3);
    expect(s.totalCost).toBe((2 + 0.5 + 3) * 1000);
    expect(taskHours(normed, "ai")).toBe(2);
    expect(taskHours(legacy, "ai")).toBe(3);
    expect(taskHours(normed, "full")).toBe(10);
  });

  it("формулы Доли не меняются: история считается по преобразованному дереву", () => {
    const story = project([normed, pending]).phases[0].epics[0].stories[0];
    expect(calculateStoryTotals(story).totalHours).toBe(16); // исходные формулы: все задачи
    expect(calculateStoryTotals(estimateStory(story, "full")).totalHours).toBe(10);
    expect(calculateStoryTotals(estimateStory(story, "ai")).totalHours).toBe(2);
    expect(story.tasks).toHaveLength(2); // исходное дерево не мутируется
  });

  it("статистика: ждущие решения и fallback без AI-оценки", () => {
    expect(estimateStats(project([normed, pending, confirmed, legacy]), "full")).toEqual({ pendingCount: 1, pendingHours: 6, aiFallbackCount: 0 });
    expect(estimateStats(project([normed, pending, confirmed, legacy]), "ai")).toEqual({ pendingCount: 1, pendingHours: 1, aiFallbackCount: 1 });
  });

  it("склонение", () => {
    expect(plural(1, ["задача", "задачи", "задач"])).toBe("задача");
    expect(plural(3, ["задача", "задачи", "задач"])).toBe("задачи");
    expect(plural(11, ["задача", "задачи", "задач"])).toBe("задач");
    expect(plural(22, ["задача", "задачи", "задач"])).toBe("задачи");
  });
});
