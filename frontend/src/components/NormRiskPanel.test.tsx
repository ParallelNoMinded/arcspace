import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, renderHook, screen, waitFor, within } from "@testing-library/react";
import type { NormItem, WBSFlatData } from "../types";

let server: WBSFlatData;

vi.mock("../services/wbsFlatApi", () => ({
  getWBSFlat: vi.fn(async () => structuredClone(server)),
  putWBSFlat: vi.fn(async (_id: string, d: WBSFlatData) => {
    server = structuredClone(d);
    return { status: "ok" };
  }),
}));

import * as store from "./wbs/wbs-store";
import { NormRiskPanel, usePendingNormRiskCount } from "./NormRiskPanel";

function seed(projectId: string): WBSFlatData {
  return {
    phases: [{ id: "ph1", projectId, name: "Разработка", orderIndex: 0 }],
    epics: [{ id: "ep1", phaseId: "ph1", name: "Интеграция с 1С", orderIndex: 0 }],
    stories: [{ id: "st1", epicId: "ep1", name: "Обмен справочниками", orderIndex: 0 }],
    tasks: [
      { id: "T1", storyId: "st1", name: "REST API заявки", estimatedHours: 16, aiHours: 2, normId: "N1", orderIndex: 0, roleName: "backend" },
      { id: "T2", storyId: "st1", name: "Синхронизация с 1С", estimatedHours: 12, aiHours: 1.5, normRisk: "pending", estimateRationale: "Норматива на OData нет — экспертная оценка", orderIndex: 1 },
      { id: "T3", storyId: "st1", name: "Выгрузка в 1С", estimatedHours: 10, aiHours: 1.25, normRisk: "pending", orderIndex: 2 },
      { id: "T4", storyId: "st1", name: "Мониторинг обмена", estimatedHours: 6, normRisk: "confirmed", orderIndex: 3 },
    ],
    risks: [],
  };
}

let n = 0;
let projectId: string;

beforeEach(() => {
  projectId = `norm-risk-${++n}`;
  server = seed(projectId);
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("NormRiskPanel", () => {
  it("показывает работы без норматива с путём, часами и обоснованием", async () => {
    render(<NormRiskPanel projectId={projectId} />);
    const card = await screen.findByTestId("norm-risk-T2");
    expect(within(card).getByText("Синхронизация с 1С")).toBeTruthy();
    expect(within(card).getByText("12 ч")).toBeTruthy();
    expect(within(card).getByText("1,5 ч")).toBeTruthy();
    expect(within(card).getByText(/Норматива на OData нет/)).toBeTruthy();
    expect(screen.getByTestId("norm-risk-T3")).toBeTruthy();
    expect(screen.queryByTestId("norm-risk-T1")).toBeNull();
    expect(screen.queryByTestId("norm-risk-T4")).toBeNull(); // подтверждённые свёрнуты
    expect(screen.getAllByText("Обмен справочниками").length).toBeGreaterThan(0);
    expect(screen.getByTestId("norm-risk-count").textContent).toContain("2");
  });

  it("«Подтвердить» ставит normRisk = confirmed и сохраняет WBS", async () => {
    render(<NormRiskPanel projectId={projectId} />);
    const card = await screen.findByTestId("norm-risk-T2");
    await act(async () => { fireEvent.click(within(card).getByText("Подтвердить")); });
    await waitFor(() => expect(server.tasks!.find((t) => t.id === "T2")!.normRisk).toBe("confirmed"));
    expect(store.getFlat(projectId).tasks.find((t) => t.id === "T2")!.normRisk).toBe("confirmed");
    expect(screen.queryByTestId("norm-risk-T2")).toBeNull();
  });

  it("«Отклонить» после подтверждения удаляет задачу из WBS", async () => {
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(true);
    render(<NormRiskPanel projectId={projectId} />);
    const card = await screen.findByTestId("norm-risk-T3");
    await act(async () => { fireEvent.click(within(card).getByText("Отклонить")); });
    expect(confirmSpy).toHaveBeenCalled();
    await waitFor(() => expect(server.tasks!.some((t) => t.id === "T3")).toBe(false));
    expect(screen.queryByTestId("norm-risk-T3")).toBeNull();
  });

  it("«Отклонить» без подтверждения ничего не удаляет", async () => {
    vi.spyOn(window, "confirm").mockReturnValue(false);
    render(<NormRiskPanel projectId={projectId} />);
    const card = await screen.findByTestId("norm-risk-T3");
    fireEvent.click(within(card).getByText("Отклонить"));
    expect(store.getFlat(projectId).tasks.some((t) => t.id === "T3")).toBe(true);
  });

  it("массовые действия и возврат подтверждённого в риски", async () => {
    vi.spyOn(window, "confirm").mockReturnValue(true);
    render(<NormRiskPanel projectId={projectId} />);
    await screen.findByTestId("norm-risk-T2");
    await act(async () => { fireEvent.click(screen.getByText("Подтвердить все")); });
    await waitFor(() => expect(server.tasks!.filter((t) => t.normRisk === "confirmed").map((t) => t.id).sort()).toEqual(["T2", "T3", "T4"]));
    expect(screen.getByText(/решений не требуется/)).toBeTruthy();

    fireEvent.click(screen.getByText("Подтверждённые риски"));
    const card = screen.getByTestId("norm-risk-T4");
    await act(async () => { fireEvent.click(within(card).getByText("Вернуть в риски")); });
    await waitFor(() => expect(server.tasks!.find((t) => t.id === "T4")!.normRisk).toBe("pending"));
  });

  it("«Отклонить все» удаляет все ожидающие задачи", async () => {
    vi.spyOn(window, "confirm").mockReturnValue(true);
    render(<NormRiskPanel projectId={projectId} />);
    await screen.findByTestId("norm-risk-T2");
    await act(async () => { fireEvent.click(screen.getByText("Отклонить все")); });
    await waitFor(() => expect(server.tasks!.map((t) => t.id)).toEqual(["T1", "T4"]));
  });

  it("счётчик для бейджа вкладки следит за хранилищем", async () => {
    const { result } = renderHook(() => usePendingNormRiskCount(projectId));
    await waitFor(() => expect(result.current).toBe(2));
    await act(async () => { await store.updateNode(projectId, "task", "T2", { normRisk: "confirmed" }); });
    expect(result.current).toBe(1);
  });

  it("не грузит WBS для несохранённого проекта", () => {
    render(<NormRiskPanel projectId="saving..." />);
    expect(screen.getByText(/Проект ещё не сохранён/)).toBeTruthy();
  });
});

function norm(p: Partial<NormItem> & Pick<NormItem, "id" | "title" | "baseHours">): NormItem {
  return {
    category: "", difficultyLevel: "", vibecodingHours: 0, dor: "", dod: "", risksBlockers: "", scaleDescription: "",
    supportHoursMonthly: 0, sheetName: "", dodItems: [], dorItems: [], ...p,
  };
}

const NORMS: NormItem[] = [
  norm({ id: "INT-07", title: "Интеграция с 1С: синхронизация справочников", category: "Integration", baseHours: 20, vibecodingHours: 2.5,
    scalingCoefficients: [{ multiplier: 1.5, description: "6–10 справочников", sortOrder: 1 }] }),
  norm({ id: "UI-01", title: "Экран списка", category: "Frontend", baseHours: 8 }),
];

describe("NormRiskPanel — привязка к нормативу", () => {
  it("подсказывает похожий норматив и пересчитывает часы по нормативу × коэффициент", async () => {
    render(<NormRiskPanel projectId={projectId} norms={NORMS} />);
    const card = await screen.findByTestId("norm-risk-T2");
    fireEvent.click(within(card).getByText("К нормативу"));

    const dialog = await screen.findByRole("dialog");
    // Лучшая подсказка выбрана сразу.
    expect(within(within(dialog).getByLabelText("Похожие нормативы")).getByText(/синхронизация справочников/)).toBeTruthy();
    expect(within(dialog).getByLabelText("Предпросмотр оценки").textContent).toContain("20 ч × 1 = 20 ч");

    fireEvent.click(within(dialog).getByRole("radio", { name: /× 1,5/ }));
    expect(within(dialog).getByLabelText("Предпросмотр оценки").textContent).toContain("= 30 ч");

    await act(async () => { fireEvent.click(within(dialog).getByRole("button", { name: /Привязать$/ })); });
    await waitFor(() => {
      const t = server.tasks!.find((x) => x.id === "T2")!;
      expect(t.normRisk).toBeUndefined();
      expect(t).toMatchObject({ normId: "INT-07", normScale: 1.5, estimatedHours: 30, aiHours: 3.8 });
      expect(t.estimateRationale).toContain("INT-07");
      expect(t.estimateRationale).toMatch(/при разборе рисков\.$/);
    });
    expect(screen.queryByTestId("norm-risk-T2")).toBeNull();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("поиск по каталогу и норматив без своих коэффициентов", async () => {
    render(<NormRiskPanel projectId={projectId} norms={NORMS} />);
    const card = await screen.findByTestId("norm-risk-T3");
    fireEvent.click(within(card).getByText("К нормативу"));
    const dialog = await screen.findByRole("dialog");
    fireEvent.change(within(dialog).getByLabelText("Поиск норматива"), { target: { value: "ui-01" } });
    const catalog = within(dialog).getByLabelText("Каталог нормативов");
    fireEvent.click(within(catalog).getByText("Экран списка"));
    fireEvent.change(within(dialog).getByLabelText("Коэффициент"), { target: { value: "1.33" } });
    expect(within(dialog).getByLabelText("Предпросмотр оценки").textContent).toContain("8 ч × 1,35 = 10,8 ч");

    fireEvent.click(within(dialog).getByText("Отмена"));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(server.tasks!.find((t) => t.id === "T3")!.normRisk).toBe("pending");
  });

  it("без каталога предупреждает и не даёт привязать", async () => {
    render(<NormRiskPanel projectId={projectId} />);
    const card = await screen.findByTestId("norm-risk-T2");
    fireEvent.click(within(card).getByText("К нормативу"));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByRole("alert").textContent).toMatch(/Каталог нормативов недоступен/);
    expect((within(dialog).getByRole("button", { name: /Привязать$/ }) as HTMLButtonElement).disabled).toBe(true);
  });
});
