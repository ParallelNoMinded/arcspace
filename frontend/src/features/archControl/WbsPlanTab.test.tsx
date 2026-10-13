import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import type { WBSPlanResponse } from "./types";

const data: WBSPlanResponse = {
  referenceTasks: 2,
  plan: {
    covered: 1, missing: 2, undecided: 1, missingHours: 22,
    areas: [{ area: "Хранилища", items: 1, covered: 0, missingHours: 12 }, { area: "Пайплайны", items: 2, covered: 1, missingHours: 10 }],
    items: [
      { id: "node:store:db", area: "Хранилища", target: "store:db", targetLabel: "PostgreSQL", work: "Развёртывание и настройка хранилища «PostgreSQL»", basis: "§6.3", decided: true, normId: "N-DB", normTitle: "БД", hours: 12 },
      { id: "ctl:ci", area: "Пайплайны", target: "ci", targetLabel: "CI", work: "CI: сборка и проверки", decided: false, normId: "N-CI", hours: 10 },
      { id: "ctl:tests", area: "Пайплайны", target: "tests", targetLabel: "Тесты", work: "Автотесты в пайплайне", decided: true, hours: 0, coveredBy: ["task:T-3"] },
    ],
  },
  calibration: {
    generatedHours: 285, referenceHours: 370, ratio: 1.3, generatedPhases: 1, referencePhases: 4,
    areas: [{ area: "Наблюдаемость", generated: 0, reference: 24, ratio: 0, genTasks: 0, refTasks: 1 }],
    unmatched: [{ phase: "Pilot", name: "Мониторинг и алерты", hours: 24 }], unmatchedHours: 24,
  },
};

const api = vi.hoisted(() => ({ wbsPlan: vi.fn(), applyPlan: vi.fn(), setReference: vi.fn() }));
vi.mock("./api", () => ({ archControlApi: api }));

import { WbsPlanTab } from "./WbsPlanTab";

beforeEach(() => {
  Object.values(api).forEach((f) => f.mockReset());
  api.wbsPlan.mockResolvedValue(data);
});

describe("WbsPlanTab", () => {
  it("shows missing work, undecided controls and calibration", async () => {
    render(<WbsPlanTab projectId="p1" />);
    expect(await screen.findByText("Развёртывание и настройка хранилища «PostgreSQL»")).toBeTruthy();
    expect(screen.getByText("мера не решена")).toBeTruthy();
    expect(screen.queryByText("Автотесты в пайплайне")).toBeNull(); // покрыто — скрыто фильтром
    expect(screen.getByText("Мониторинг и алерты")).toBeTruthy();
    expect(screen.getByText("Фаз: сгенерировано 1, в эталоне 4")).toBeTruthy();
  });

  it("adds selected work to WBS", async () => {
    api.applyPlan.mockResolvedValue({ ...data, added: 1 });
    const onChanged = vi.fn();
    render(<WbsPlanTab projectId="p1" onChanged={onChanged} />);
    fireEvent.click(await screen.findByLabelText("CI: сборка и проверки"));
    fireEvent.click(screen.getByText(/Добавить выбранные/));
    await waitFor(() => expect(api.applyPlan).toHaveBeenCalledWith("p1", ["ctl:ci"]));
    expect(await screen.findByText(/добавлено задач: 1/)).toBeTruthy();
    expect(onChanged).toHaveBeenCalled();
  });
});
