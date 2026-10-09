import { describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { WBSFlatData } from "../../types";

// Режим Hermes (ADR-030): WBS только для просмотра, генерирует агент.
let server: WBSFlatData;
const generateWithHermes = vi.fn();
const getActiveHermesJob = vi.fn(async (_pid: string): Promise<string | null> => null);
const followHermesJob = vi.fn();

vi.mock("../../services/wbsConfig", () => ({
  getWBSConfig: vi.fn(async () => ({ generator: "hermes", readOnly: true, hermesConfigured: true })),
}));
vi.mock("../../services/wbsFlatApi", () => ({
  getWBSFlat: vi.fn(async () => structuredClone(server)),
  putWBSFlat: vi.fn(async () => ({ status: "ok" })),
  generateWithHermes: (...args: unknown[]) => generateWithHermes(...args),
  getActiveHermesJob: (pid: string) => getActiveHermesJob(pid),
  followHermesJob: (...args: unknown[]) => followHermesJob(...args),
}));

import { WBSEditor } from "./WBSEditor";
import { NormRiskPanel } from "../NormRiskPanel";

function seed(projectId: string): WBSFlatData {
  return {
    phases: [{ id: "ph1", projectId, name: "MVP", orderIndex: 0 }],
    epics: [{ id: "ep1", phaseId: "ph1", name: "Заявки", orderIndex: 0 }],
    stories: [{ id: "st1", epicId: "ep1", name: "Создание заявки", orderIndex: 0 }],
    tasks: [
      { id: "TSK-0001", storyId: "st1", name: "REST API заявки", estimatedHours: 16, aiHours: 2, normId: "N1", roleName: "backend", orderIndex: 0 },
      { id: "TSK-0002", storyId: "st1", name: "Выгрузка в 1С", estimatedHours: 8, normRisk: "pending", roleName: "backend", orderIndex: 1 },
    ],
    risks: [],
  };
}

describe("WBS в режиме Hermes", () => {
  it("только просмотр: нет правки, есть плашка и генерация через Hermes", async () => {
    const pid = "hermes-view";
    server = seed(pid);
    window.localStorage.setItem("wbs-view-mode", "tree");
    window.localStorage.setItem("wbs-estimate-mode", "full");
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
    render(<WBSEditor projectId={pid} projectName="P" />);
    expect(await screen.findByText("REST API заявки", {}, { timeout: 5000 })).toBeTruthy();
    expect(await screen.findByTestId("wbs-readonly")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Фаза/ })).toBeNull();
    expect(screen.queryByTitle("Редактировать")).toBeNull();
    expect(screen.queryByTitle("Удалить задачу")).toBeNull();
    expect(screen.queryByTitle("Перетащить")).toBeNull();
    expect(screen.queryByRole("button", { name: /Перегенерировать задачи/ })).toBeNull();

    generateWithHermes.mockImplementation(async (_pid: string, onProgress: (m: string) => void) => {
      onProgress("Разобрал PRD: 1 фаза, 1 эпик, 2 истории");
      const d = seed(pid);
      d.stories.push({ id: "st2", epicId: "ep1", name: "Статус заявки", orderIndex: 1 });
      d.tasks.push({ id: "AIT-0001", storyId: "st1", name: "Сгенерировать CRUD заявки", estimatedHours: 3, aiHours: 3, track: "ai", roleName: "backend", orderIndex: 0 });
      return d;
    });
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: /Сгенерировать WBS \(Hermes\)/ })); });
    expect(confirm).toHaveBeenCalled();
    expect(generateWithHermes).toHaveBeenCalledWith(pid, expect.any(Function));
    await waitFor(() => expect(screen.getByText(/Hermes сгенерировал WBS: 2 истории/)).toBeTruthy());
    expect(await screen.findByText("Статус заявки")).toBeTruthy();
    confirm.mockRestore();
  });

  it("«Риски» без кнопок решений — решения в Доле", async () => {
    const pid = "hermes-risks";
    server = seed(pid);
    render(<NormRiskPanel projectId={pid} />);
    expect(await screen.findByTestId("norm-risk-TSK-0002")).toBeTruthy();
    await waitFor(() => expect(screen.getByText(/Решения по ним принимаются в «Доле»/)).toBeTruthy());
    expect(screen.queryByRole("button", { name: /Подтвердить/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Отклонить/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /К нормативу/ })).toBeNull();
  });

  it("после анализа подключается к идущей генерации Hermes и показывает WBS", async () => {
    const pid = "hermes-auto";
    server = { phases: [], epics: [], stories: [], tasks: [], risks: [] };
    window.localStorage.setItem("wbs-view-mode", "tree");
    getActiveHermesJob.mockImplementation(async (p: string) => (p === pid ? "job-h1" : null));
    let finish: (d: WBSFlatData) => void = () => {};
    followHermesJob.mockImplementation((_job: string, onProgress: (m: string) => void) => {
      onProgress("Читаю PRD");
      return new Promise<WBSFlatData>((resolve) => { finish = resolve; });
    });
    render(<WBSEditor projectId={pid} projectName="P" />);
    expect(await screen.findByText("Hermes: Читаю PRD", {}, { timeout: 5000 })).toBeTruthy();
    expect(followHermesJob).toHaveBeenCalledWith("job-h1", expect.any(Function));
    expect(screen.getByRole("button", { name: /Hermes работает/ })).toHaveProperty("disabled", true);
    await act(async () => { finish(seed(pid)); });
    expect(await screen.findByText("REST API заявки")).toBeTruthy();
    expect(screen.getByText(/Hermes сгенерировал WBS: 1 история/)).toBeTruthy();
  });
});
