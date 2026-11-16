import { describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { WBSFlatData } from "../../types";

// Наборы задач полной и AI-разработки (ADR-029) в хранилище и редакторе WBS.
let server: WBSFlatData;
const generateTasks = vi.fn();

vi.mock("../../services/wbsFlatApi", () => ({
  getWBSFlat: vi.fn(async () => structuredClone(server)),
  putWBSFlat: vi.fn(async (_id: string, d: WBSFlatData) => {
    server = structuredClone(d);
    return { status: "ok" };
  }),
  generateTasks: (...args: unknown[]) => generateTasks(...args),
}));

import * as store from "./wbs-store";
import { WBSEditor } from "./WBSEditor";
import { buildNormLinkPatch } from "../NormLinkDialog";

function seed(projectId: string, withAi = true): WBSFlatData {
  return {
    phases: [{ id: "ph1", projectId, name: "MVP", orderIndex: 0 }],
    epics: [{ id: "ep1", phaseId: "ph1", name: "Заявки", orderIndex: 0 }],
    stories: [{ id: "st1", epicId: "ep1", name: "Создание заявки", orderIndex: 0 }],
    tasks: [
      { id: "TSK-0001", storyId: "st1", name: "REST API заявки (вручную)", estimatedHours: 16, aiHours: 2, normId: "N1", roleName: "backend", orderIndex: 0 },
      { id: "TSK-0002", storyId: "st1", name: "Форма заявки (вручную)", estimatedHours: 8, aiHours: 1, normId: "N2", roleName: "frontend", orderIndex: 1 },
      ...(withAi ? [{ id: "AIT-0001", storyId: "st1", name: "Сгенерировать CRUD и форму заявки", estimatedHours: 5, aiHours: 5, normId: "N1", roleName: "backend", orderIndex: 2, track: "ai" as const }] : []),
    ],
    risks: [],
  };
}

describe("wbs-store: треки", () => {
  it("дерево по режиму, новые задачи — в текущий трек, часы AI-задачи синхронны", async () => {
    const pid = "tracks-store";
    server = seed(pid);
    const full = await store.getTree(pid, "P", true, "full");
    expect(full.project.phases[0].epics[0].stories[0].tasks.map((t) => t.id)).toEqual(["TSK-0001", "TSK-0002"]);
    const ai = store.buildTree(pid, "P", store.getFlat(pid), "ai");
    const aiTasks = ai.project.phases[0].epics[0].stories[0].tasks;
    expect(aiTasks.map((t) => t.id)).toEqual(["AIT-0001"]);
    expect(aiTasks[0].aiHours).toBe(5);

    store.setCreateTrack(pid, "ai");
    const { id } = await store.createNode(pid, "task", { parentId: "st1", name: "Ревью сгенерированного кода", estimatedHours: 1.5 });
    const created = store.getFlat(pid).tasks.find((t) => t.id === id)!;
    expect(created.track).toBe("ai");
    expect(created.aiHours).toBe(1.5);

    await store.updateNode(pid, "task", "AIT-0001", { estimatedHours: 7 });
    expect(store.getFlat(pid).tasks.find((t) => t.id === "AIT-0001")!.aiHours).toBe(7);
    // Полная задача: AI-часы не трогаются.
    await store.updateNode(pid, "task", "TSK-0001", { estimatedHours: 20 });
    expect(store.getFlat(pid).tasks.find((t) => t.id === "TSK-0001")!.aiHours).toBe(2);
  });
});

describe("WBSEditor: треки", () => {
  it("«AI» показывает AI-набор и итог по нему; «Полная» — полный набор", async () => {
    const pid = "tracks-editor";
    server = seed(pid);
    window.localStorage.setItem("wbs-view-mode", "tree");
    window.localStorage.setItem("wbs-estimate-mode", "full");
    render(<WBSEditor projectId={pid} projectName="P" />);
    expect(await screen.findByText("REST API заявки (вручную)", {}, { timeout: 5000 })).toBeTruthy();
    expect(screen.queryByText("Сгенерировать CRUD и форму заявки")).toBeNull();

    fireEvent.click(screen.getByRole("radio", { name: /^AI/ }));
    expect(await screen.findByText("Сгенерировать CRUD и форму заявки")).toBeTruthy();
    expect(screen.queryByText("REST API заявки (вручную)")).toBeNull();
    expect(screen.queryByTestId("ai-track-missing")).toBeNull();
    expect(document.body.textContent).toMatch(/Часов · AI\s*5\s*ч/);
  });

  it("без AI-набора — подсказка; меню перегенерации передаёт трек", async () => {
    const pid = "tracks-generate";
    server = seed(pid, false);
    window.localStorage.setItem("wbs-view-mode", "tree");
    window.localStorage.setItem("wbs-estimate-mode", "ai");
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
    generateTasks.mockImplementation(async () => {
      const d = seed(pid, true);
      return d;
    });
    render(<WBSEditor projectId={pid} projectName="P" />);
    expect(await screen.findByTestId("ai-track-missing", {}, { timeout: 5000 })).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: /Перегенерировать задачи/ }));
    await act(async () => { fireEvent.click(screen.getByRole("menuitem", { name: /AI-разработка/ })); });
    // Перед генерацией — окно выбора модели (по умолчанию — null).
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: "Сгенерировать" })); });
    expect(generateTasks).toHaveBeenCalledWith(pid, "ai", null, undefined);
    expect(confirm).not.toHaveBeenCalled(); // AI-задач не было — заменять нечего
    await waitFor(() => expect(screen.queryByTestId("ai-track-missing")).toBeNull());
    expect(await screen.findByText("Сгенерировать CRUD и форму заявки")).toBeTruthy();
    confirm.mockRestore();
  });
});

describe("WBSEditor: точечная перегенерация", () => {
  it("выбранная история уходит в scope, остальное не передаётся; выбор сбрасывается после генерации", async () => {
    const pid = "tracks-scope";
    server = seed(pid, false);
    window.localStorage.setItem("wbs-view-mode", "tree");
    window.localStorage.setItem("wbs-estimate-mode", "full");
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
    generateTasks.mockReset();
    generateTasks.mockImplementation(async () => seed(pid, false));
    render(<WBSEditor projectId={pid} projectName="P" />);
    expect(await screen.findByText("REST API заявки (вручную)", {}, { timeout: 5000 })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Пересоздать выбранное/ })).toBeNull();

    fireEvent.click(screen.getByLabelText("Выбрать «Создание заявки» для перегенерации"));
    fireEvent.click(screen.getByLabelText("Выбрать «Форма заявки (вручную)» для перегенерации"));
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: /Пересоздать выбранное \(2\)/ })); });
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: "Сгенерировать" })); });
    expect(generateTasks).toHaveBeenCalledWith(pid, "full", null, { epics: [], stories: ["st1"], tasks: ["TSK-0002"] });
    await waitFor(() => expect(screen.queryByRole("button", { name: /Пересоздать выбранное/ })).toBeNull());
    confirm.mockRestore();
  });
});

describe("привязка к нормативу", () => {
  it("у задачи AI-набора часы — AI-оценка норматива", () => {
    const norm = { id: "API-01", title: "REST API ресурса", category: "", difficultyLevel: "", baseHours: 16, vibecodingHours: 4, dor: "", dod: "", risksBlockers: "", scaleDescription: "", supportHoursMonthly: 0, sheetName: "", dodItems: [], dorItems: [] };
    const aiTask = { id: "AIT-1", storyId: "s", name: "x", estimatedHours: 3, orderIndex: 0, track: "ai" as const };
    expect(buildNormLinkPatch(aiTask as never, norm, 1.5, "").estimatedHours).toBe(6);
    const fullTask = { ...aiTask, id: "TSK-1", track: undefined };
    expect(buildNormLinkPatch(fullTask as never, norm, 1.5, "").estimatedHours).toBe(24);
  });
});
