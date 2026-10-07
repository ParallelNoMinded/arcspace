import { beforeEach, describe, expect, it, vi } from "vitest";
import type { WBSFlatData } from "../../types";

let server: WBSFlatData;

vi.mock("../../services/wbsFlatApi", () => ({
  getWBSFlat: vi.fn(async () => structuredClone(server)),
  putWBSFlat: vi.fn(async (_id: string, d: WBSFlatData) => {
    server = structuredClone(d);
    return { status: "ok" };
  }),
}));

import * as store from "./wbs-store";
import { wbsFetch } from "./wbs-api";

let pid = 0;
let projectId = "";

beforeEach(async () => {
  projectId = `p${++pid}`;
  server = {
    phases: [{ id: "ph1", projectId, name: "Фаза", orderIndex: 0 }],
    epics: [{ id: "e1", phaseId: "ph1", name: "Эпик", orderIndex: 0 }],
    stories: [
      { id: "s1", epicId: "e1", name: "История 1", orderIndex: 0 },
      { id: "s2", epicId: "e1", name: "История 2", orderIndex: 1 },
    ],
    tasks: [
      { id: "t1", storyId: "s1", name: "A", estimatedHours: 10, roleName: "Бэкенд-разработчик", orderIndex: 0 },
      { id: "t2", storyId: "s1", name: "B", estimatedHours: 2, roleId: "qa", orderIndex: 1 },
    ],
    risks: [],
  };
  await store.load(projectId, true);
  store.setCurrentProject(projectId);
});

describe("wbs-store (семантика API Доли)", () => {
  it("create с orderIndex сдвигает соседей, без него — в конец", async () => {
    await store.createNode(projectId, "task", { parentId: "s1", name: "C", orderIndex: 1, roleId: "qa" });
    await store.createNode(projectId, "task", { parentId: "s1", name: "D" });
    const tasks = server.tasks.filter((t) => t.storyId === "s1").sort((a, b) => a.orderIndex - b.orderIndex);
    expect(tasks.map((t) => t.name)).toEqual(["A", "C", "B", "D"]);
    expect(tasks[1].roleName).toBe("QA-инженер");
  });

  it("delete каскадно удаляет детей и их риски", async () => {
    await store.createRisk(projectId, {
      scopeLevel: "task", taskId: "t1", type: "technical", title: "R", probability: 0.5, impact: "high", multiplier: 1.3,
    });
    await store.deleteNode(projectId, "story", "s1");
    expect(server.tasks).toHaveLength(0);
    expect(server.risks).toHaveLength(0);
    expect(server.stories.map((s) => s.id)).toEqual(["s2"]);
  });

  it("reorder переносит задачу в другую историю", async () => {
    const res = await wbsFetch("/api/tasks/reorder", {
      method: "POST",
      body: JSON.stringify({ ids: ["t2"], newStoryId: "s2" }),
    });
    expect(res.ok).toBe(true);
    expect(server.tasks.find((t) => t.id === "t2")).toMatchObject({ storyId: "s2", orderIndex: 0 });
  });

  it("clone создаёт «Копия — …» с детьми", async () => {
    await wbsFetch("/api/stories/s1/clone", { method: "POST" });
    const copy = server.stories.find((s) => s.name === "Копия — История 1")!;
    expect(copy).toBeTruthy();
    expect(server.tasks.filter((t) => t.storyId === copy.id)).toHaveLength(2);
  });

  it("PUT отбрасывает служебные поля (updatedAt) и null очищает поле", async () => {
    await wbsFetch("/api/tasks/t1", {
      method: "PUT",
      body: JSON.stringify({ description: "x", updatedAt: "2026-01-01" }),
    });
    await wbsFetch("/api/tasks/t1", { method: "PUT", body: JSON.stringify({ description: null }) });
    const t = server.tasks.find((x) => x.id === "t1")!;
    expect("updatedAt" in t).toBe(false);
    expect(t.description).toBeUndefined();
  });

  it("стоимость считается по формуле Доли (риск задачи — множитель)", async () => {
    await store.createRisk(projectId, {
      scopeLevel: "task", taskId: "t1", type: "technical", title: "R", probability: 0.5, impact: "high", multiplier: 1.5,
    });
    const { summary } = await store.getTree(projectId, "P");
    // t1: 10ч × 5300 × 1.5; t2: 2ч × 4000 × 1
    expect(summary.totalHours).toBe(12);
    expect(summary.baseCost).toBe(10 * 5300 + 2 * 4000);
    expect(summary.totalCost).toBe(10 * 5300 * 1.5 + 2 * 4000);
  });

  it("ревизия меняется при загрузке и replace (генерация задач), но не при правках", async () => {
    const r0 = store.getRevision(projectId);
    await store.updateNode(projectId, "task", "t1", { name: "A2" });
    expect(store.getRevision(projectId)).toBe(r0);

    store.replace(projectId, { ...server, tasks: [...server.tasks, { id: "t3", storyId: "s2", name: "Сгенерирована", estimatedHours: 4, orderIndex: 0 }] });
    expect(store.getRevision(projectId)).toBe(r0 + 1);

    await store.load(projectId, true);
    expect(store.getRevision(projectId)).toBe(r0 + 2);
  });
  it("поля оценки (aiHours, обоснование, normRisk) сохраняются и попадают в дерево", async () => {
    await wbsFetch("/api/tasks/t1", {
      method: "PUT",
      body: JSON.stringify({ aiHours: 1.3, normScale: 1.5, estimateRationale: "По нормативу", normRisk: "pending" }),
    });
    const t = server.tasks.find((x) => x.id === "t1")!;
    expect(t).toMatchObject({ aiHours: 1.3, normScale: 1.5, estimateRationale: "По нормативу", normRisk: "pending" });
    const { project } = await store.getTree(projectId, "P");
    const task = project.phases[0].epics[0].stories[0].tasks.find((x) => x.id === "t1")!;
    expect(task).toMatchObject({ aiHours: 1.3, normScale: 1.5, estimateRationale: "По нормативу", normRisk: "pending" });
  });

  it("updateNodes / deleteNodes применяют правку к нескольким задачам одной записью", async () => {
    await store.updateNodes(projectId, "task", ["t1", "t2"], { normRisk: "confirmed" });
    expect(server.tasks.map((t) => t.normRisk)).toEqual(["confirmed", "confirmed"]);
    await store.updateNode(projectId, "task", "t1", { predecessorTaskId: "t2" });
    await store.deleteNodes(projectId, "task", ["t2"]);
    expect(server.tasks.map((t) => t.id)).toEqual(["t1"]);
    expect(server.tasks[0].predecessorTaskId).toBeUndefined();
  });
  it("параллельные правки не теряются (каждая видит результат предыдущей)", async () => {
    await Promise.all([
      store.updateNode(projectId, "task", "t1", { name: "A-параллельно" }),
      store.updateNode(projectId, "task", "t2", { name: "B-параллельно" }),
      store.deleteNode(projectId, "story", "s2"),
    ]);
    const names = server.tasks.map((t) => t.name).sort();
    expect(names).toEqual(["A-параллельно", "B-параллельно"]);
    expect(server.stories.map((s) => s.id)).toEqual(["s1"]);
  });
});
