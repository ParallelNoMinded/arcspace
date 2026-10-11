import { describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { WBSFlatData } from "../../types";

// Режим Hermes (ADR-030): WBS только для просмотра, генерирует агент.
let server: WBSFlatData;
const generateWithHermes = vi.fn();
const getActiveHermesJob = vi.fn(async (_pid: string): Promise<string | null> => null);
const followHermesJob = vi.fn();

// Hermes — экспериментальная генерация по кнопке (ADR-038): WBS редактируется,
// «только просмотр» — лишь при явном WBS_READONLY.
let wbsConfig = { generator: "builtin", readOnly: false, hermesConfigured: true };
vi.mock("../../services/wbsConfig", () => ({
  getWBSConfig: vi.fn(async () => wbsConfig),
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

describe("WBS и Hermes", () => {
  it("основной флоу как раньше: правка и перегенерация, Hermes — отдельной кнопкой", async () => {
    const pid = "hermes-view";
    server = seed(pid);
    wbsConfig = { generator: "builtin", readOnly: false, hermesConfigured: true };
    window.localStorage.setItem("wbs-view-mode", "tree");
    window.localStorage.setItem("wbs-estimate-mode", "full");
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
    render(<WBSEditor projectId={pid} projectName="P" />);
    expect(await screen.findByText("REST API заявки", {}, { timeout: 5000 })).toBeTruthy();
    expect(screen.queryByTestId("wbs-readonly")).toBeNull();
    expect(await screen.findByRole("button", { name: /Фаза/ })).toBeTruthy();
    expect(screen.getByRole("button", { name: /Перегенерировать задачи/ })).toBeTruthy();

    generateWithHermes.mockImplementation(async (_pid: string, onProgress: (m: string) => void) => {
      onProgress("Разобрал PRD: 1 фаза, 1 эпик, 2 истории");
      const d = seed(pid);
      d.stories.push({ id: "st2", epicId: "ep1", name: "Статус заявки", orderIndex: 1 });
      d.tasks.push({ id: "AIT-0001", storyId: "st1", name: "Сгенерировать CRUD заявки", estimatedHours: 3, aiHours: 3, track: "ai", roleName: "backend", orderIndex: 0 });
      return d;
    });
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: /Сгенерировать через Hermes/ })); });
    expect(confirm).toHaveBeenCalled();
    expect(generateWithHermes).toHaveBeenCalledWith(pid, expect.any(Function));
    await waitFor(() => expect(screen.getByText(/Hermes сгенерировал WBS: 2 истории/)).toBeTruthy());
    expect(await screen.findByText("Статус заявки")).toBeTruthy();
    confirm.mockRestore();
  });

  it("Hermes не настроен — кнопки нет", async () => {
    const pid = "no-hermes";
    server = seed(pid);
    wbsConfig = { generator: "builtin", readOnly: false, hermesConfigured: false };
    window.localStorage.setItem("wbs-view-mode", "tree");
    render(<WBSEditor projectId={pid} projectName="P" />);
    expect(await screen.findByText("REST API заявки", {}, { timeout: 5000 })).toBeTruthy();
    expect(screen.getByRole("button", { name: /Перегенерировать задачи/ })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Hermes/ })).toBeNull();
    wbsConfig = { generator: "builtin", readOnly: false, hermesConfigured: true };
  });

  it("WBS_READONLY: «Риски» без кнопок решений — решения в Доле", async () => {
    const pid = "hermes-risks";
    server = seed(pid);
    wbsConfig = { generator: "builtin", readOnly: true, hermesConfigured: true };
    render(<NormRiskPanel projectId={pid} />);
    expect(await screen.findByTestId("norm-risk-TSK-0002")).toBeTruthy();
    await waitFor(() => expect(screen.getByText(/Решения по ним принимаются в «Доле»/)).toBeTruthy());
    expect(screen.queryByRole("button", { name: /Подтвердить/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /Отклонить/ })).toBeNull();
    expect(screen.queryByRole("button", { name: /К нормативу/ })).toBeNull();
  });

  it("подключается к уже идущей генерации Hermes и показывает WBS", async () => {
    const pid = "hermes-auto";
    wbsConfig = { generator: "builtin", readOnly: false, hermesConfigured: true };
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

  it("нет личного рантайма — сообщение и личный кабинет", async () => {
    const pid = "no-runtime";
    server = seed(pid);
    wbsConfig = { generator: "builtin", readOnly: false, hermesConfigured: true };
    window.localStorage.setItem("wbs-view-mode", "tree");
    vi.spyOn(window, "confirm").mockReturnValue(true);
    generateWithHermes.mockImplementation(async () => {
      throw Object.assign(new Error("подключите свой рантайм Hermes"), { code: "hermes_runtime_required" });
    });
    const opened = vi.fn();
    window.addEventListener("arcspace:open-account", opened);
    render(<WBSEditor projectId={pid} projectName="P" />);
    const btn = await screen.findByRole("button", { name: /Сгенерировать через Hermes/ }, { timeout: 5000 });
    await act(async () => { fireEvent.click(btn); });
    await waitFor(() => expect(opened).toHaveBeenCalled());
    expect(screen.getByText(/подключите Claude или ChatGPT в личном кабинете/)).toBeTruthy();
    window.removeEventListener("arcspace:open-account", opened);
  });
});
