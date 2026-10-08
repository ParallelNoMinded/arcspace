import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import type { WBSFlatData } from "../../types";

// Стоимость работ скрыта (domain/financials.ts): в WBS видны только часы.
let server: WBSFlatData;

vi.mock("../../services/wbsFlatApi", () => ({
  getWBSFlat: vi.fn(async () => structuredClone(server)),
  putWBSFlat: vi.fn(async (_id: string, d: WBSFlatData) => {
    server = structuredClone(d);
    return { status: "ok" };
  }),
}));

import { WBSEditor } from "./WBSEditor";

const MONEY = /₽|руб|Стоимость|Ставк|Бюджет|База\b|Итого/;

describe("WBS без стоимости", () => {
  it("дерево, шапка и диалог задачи не показывают деньги и ставки", async () => {
    const projectId = "fin-hidden";
    server = {
      phases: [{ id: "ph1", projectId, name: "MVP", orderIndex: 0 }],
      epics: [{ id: "ep1", phaseId: "ph1", name: "Заявки", orderIndex: 0 }],
      stories: [{ id: "st1", epicId: "ep1", name: "Создание заявки", orderIndex: 0 }],
      tasks: [{ id: "T1", storyId: "st1", name: "REST API заявки", estimatedHours: 16, aiHours: 2, normId: "N1", roleName: "backend", riskMultiplier: 1.3, orderIndex: 0 }],
      risks: [],
    };
    window.localStorage.setItem("wbs-view-mode", "tree");
    const { container } = render(<WBSEditor projectId={projectId} projectName="P" />);
    expect(await screen.findByText("REST API заявки", {}, { timeout: 5000 })).toBeTruthy();
    // Часы видны, денег нет.
    expect(container.textContent).toMatch(/16\s*ч/);
    expect(container.textContent).not.toMatch(MONEY);

    fireEvent.click(screen.getAllByTitle("Редактировать").at(-1)!);
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByDisplayValue("REST API заявки")).toBeTruthy();
    expect(dialog.textContent).not.toMatch(/₽|Стоимость|Ставк|Бюджет/);
  });
});
