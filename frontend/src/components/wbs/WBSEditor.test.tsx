import { describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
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
    expect(await screen.findByText("Фаза 1")).toBeTruthy();

    await act(async () => {
      store.replace(projectId, {
        ...server,
        phases: [...server.phases!, { id: "ph2", projectId, name: "Фаза 2 (сгенерирована)", orderIndex: 1 }],
      });
    });

    expect(await screen.findByText("Фаза 2 (сгенерирована)")).toBeTruthy();
  }

  it("Дерево показывает данные, подменённые извне (генерация задач)", async () => {
    await renderAndReplace("editor-tree", "tree");
  });

  it("Таблица показывает данные, подменённые извне (генерация задач)", async () => {
    await renderAndReplace("editor-table", "table");
  });
});
