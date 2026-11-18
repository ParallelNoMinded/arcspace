import { describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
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
import { WBSEditor } from "./WBSEditor";

describe("WBSEditor", () => {
  // Регрессия: «Сгенерировать задачи» кладёт ответ сервера в store.replace, но
  // виды, державшие свою копию дерева, не перечитывали её — сгенерированная WBS
  // не появлялась до перезагрузки страницы.
  async function renderAndReplace(projectId: string, mode: "tree" | "table") {
    server = {
      phases: [{ id: "ph1", projectId, name: "Фаза 1", orderIndex: 0 }],
      epics: [], stories: [], tasks: [], risks: [],
    };
    window.localStorage.setItem("wbs-view-mode", mode);
    render(<WBSEditor projectId={projectId} projectName="P" />);
    expect(await screen.findByText("Фаза 1", {}, { timeout: 5000 })).toBeTruthy();

    await act(async () => {
      store.replace(projectId, {
        ...server,
        phases: [...server.phases!, { id: "ph2", projectId, name: "Фаза 2 (сгенерирована)", orderIndex: 1 }],
      });
    });

    expect(await screen.findByText("Фаза 2 (сгенерирована)", {}, { timeout: 5000 })).toBeTruthy();
  }

  it("Дерево показывает данные, подменённые извне (генерация задач)", async () => {
    await renderAndReplace("editor-tree", "tree");
  });

  it("Таблица показывает данные, подменённые извне (генерация задач)", async () => {
    await renderAndReplace("editor-table", "table");
  });

  // ADR-027: переключатель «Полная / AI», итоги без задач без норматива.
  function estimateServer(projectId: string): WBSFlatData {
    return {
      phases: [{ id: "ph1", projectId, name: "Фаза", orderIndex: 0 }],
      epics: [{ id: "e1", phaseId: "ph1", name: "Эпик", orderIndex: 0 }],
      stories: [{ id: "s1", epicId: "e1", name: "История", orderIndex: 0 }],
      tasks: [
        { id: "t1", storyId: "s1", name: "По нормативу", estimatedHours: 10, aiHours: 2, normId: "N1", roleId: "qa", orderIndex: 0 },
        { id: "t2", storyId: "s1", name: "Без норматива", estimatedHours: 7, aiHours: 1, normRisk: "pending", roleId: "qa", orderIndex: 1 },
        { id: "t3", storyId: "s1", name: "Подтверждена", estimatedHours: 4, aiHours: 0.5, normRisk: "confirmed", roleId: "qa", orderIndex: 2 },
      ],
      risks: [],
    };
  }

  function headerHours(): string {
    return screen.getByText(/^Часов ·/).nextElementSibling?.textContent ?? "";
  }

  it("итоги без задач, ждущих решения по риску; подсказка про вкладку «Риски»", async () => {
    window.localStorage.setItem("wbs-view-mode", "tree");
    window.localStorage.removeItem("wbs-estimate-mode");
    server = estimateServer("editor-est-full");
    render(<WBSEditor projectId="editor-est-full" projectName="P" />);
    expect(await screen.findByText("Без норматива", {}, { timeout: 5000 })).toBeTruthy();
    expect(headerHours()).toBe("14ч"); // 10 + 4, без 7ч pending
    expect(screen.getAllByText("Риск: нет норматива").length).toBeGreaterThan(0);
    expect(screen.getAllByRole("status").find((el) => el.textContent?.includes("без норматива"))).toHaveTextContent("1 задача без норматива ждёт решения во вкладке «Риски» — 7ч не входят в итоги");
  });

  it("переключатель «AI» пересчитывает итоги и запоминается в localStorage", async () => {
    window.localStorage.setItem("wbs-view-mode", "tree");
    window.localStorage.removeItem("wbs-estimate-mode");
    server = estimateServer("editor-est-ai");
    const { unmount } = render(<WBSEditor projectId="editor-est-ai" projectName="P" />);
    expect(await screen.findByText("По нормативу", {}, { timeout: 5000 })).toBeTruthy();
    expect(screen.getByRole("radio", { name: /Полная/ })).toHaveAttribute("aria-checked", "true");

    fireEvent.click(screen.getByRole("radio", { name: /AI/ }));
    expect(window.localStorage.getItem("wbs-estimate-mode")).toBe("ai");
    expect(headerHours()).toBe("2,5ч"); // 2 + 0.5
    unmount();

    render(<WBSEditor projectId="editor-est-ai" projectName="P" />);
    expect(await screen.findByText("По нормативу", {}, { timeout: 5000 })).toBeTruthy();
    expect(screen.getByRole("radio", { name: /AI/ })).toHaveAttribute("aria-checked", "true");
    expect(headerHours()).toBe("2,5ч");
  });
});
