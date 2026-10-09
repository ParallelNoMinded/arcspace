import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { CalibrationRun } from "../services/calibrationApi";

vi.mock("../services/api", () => ({
  listProjects: vi.fn(async () => [{ id: "p1", title: "Портал заявок", author: "", requirements: "", created_at: "", updated_at: "" }]),
  streamJob: vi.fn(async function* () { /* поток не нужен */ }),
}));

const done: CalibrationRun = {
  id: "r1", projectId: "p1", projectTitle: "Портал заявок", author: "a@b.c", fileName: "v2.csv", expertProjectName: "Портал V2", track: "full",
  status: "done", jobId: "j1", createdAt: "2026-10-09T10:00:00Z", updatedAt: "2026-10-09T10:05:00Z",
  comparison: {
    track: "full",
    metrics: { arcHours: 124.5, expertHours: 90, deltaPercent: 38.3, arcTasks: 34, expertTasks: 41, arcStories: 10, expertStories: 12, matchedStories: 9, matchedTasks: 20, recall: 0.49, precision: 0.59, pairMape: 62.5, pairMedianRatio: 1.5, arcMedianHours: 4, expertMedianHours: 2, arcTasksPerStory: 3.4, expertTasksPerStory: 3.4 },
    byRole: [{ name: "QA-инженер", arcHours: 20, expertHours: 30, arcTasks: 9, expertTasks: 15 }],
    byEpic: [], pairs: [{ epic: "Заявки", story: "Создание заявки", arcTask: "REST API заявки", arcHours: 8, expertTask: "API заявки", expertHours: 4, similarity: 0.6 }],
    added: [{ epic: "Заявки", story: "Создание заявки", task: "Проверить создание заявки", role: "QA-инженер", hours: 2 }], removed: [],
  },
  report: "## Итог\n\nArcSpace завышает часы на **38%**: задачи крупнее экспертных в 1,5 раза.",
  proposalStats: { pending: 2, accepted: 0, rejected: 0 },
  usage: { input_tokens: 410_000, output_tokens: 12_000, total_tokens: 422_000, cache_read_tokens: 300_000 },
  proposals: [
    { id: "pr1", runId: "r1", action: "add", section: "lessons", text: "Проверку каждой истории с логикой выносить отдельной задачей QA на 1–2 ч",
      evidence: "эксперты добавили 6 QA-задач", confidence: "low", baseVersion: 1, status: "pending", createdAt: "2026-10-09T10:05:00Z" },
    { id: "pr2", runId: "r1", action: "update", ruleId: "R2", section: "benchmarks", text: "3–4 задачи полной разработки на историю",
      baseText: "Около 2–3 задач полной разработки на историю.", evidence: "у экспертов 3,4 задачи на историю", confidence: "medium",
      baseVersion: 1, status: "pending", createdAt: "2026-10-09T10:05:00Z" },
  ],
};

const guideV1 = {
  version: 1, author: "system", comment: "Начальная версия", createdAt: "2026-10-01T10:00:00Z",
  rules: [{ id: "R2", section: "benchmarks", text: "Около 2–3 задач полной разработки на историю.", confirmations: 1, confidence: "low" }],
};
const guideV2 = { ...guideV1, version: 2, author: "a@b.c", comment: "Изменено правило R2", rules: [{ ...guideV1.rules[0], text: "3–4 задачи на историю", confirmations: 2 }] };
const reply = (v: unknown, status = 200) => ({ ok: status < 300, status, json: async () => v }) as Response;

afterEach(() => { cleanup(); vi.restoreAllMocks(); });

describe("CalibrationPage", () => {
  it("загрузка CSV: метрики сразу, отчёт Hermes и предложения", async () => {
    const calls: string[] = [];
    global.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      calls.push(`${init?.method ?? "GET"} ${url}`);
      if (url === "/api/calibration/runs" && init?.method === "POST") return reply(done);
      if (url.startsWith("/api/calibration/runs?") || url === "/api/calibration/runs") return reply([]);
      if (url === "/api/calibration/runs/r1") return reply(done);
      return reply({});
    }) as typeof fetch;

    const { CalibrationPage } = await import("./CalibrationPage");
    render(<CalibrationPage />);
    const select = await screen.findByLabelText("Проект");
    await waitFor(() => expect(within(select).getByText("Портал заявок")).toBeTruthy());
    fireEvent.change(select, { target: { value: "p1" } });
    const file = new File(["wbs_code,level\n"], "v2.csv", { type: "text/csv" });
    fireEvent.change(screen.getByLabelText("CSV из Доли"), { target: { files: [file] } });
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: /Сравнить и обучить Hermes/ })); });

    expect(calls).toContain("POST /api/calibration/runs");
    const metrics = await screen.findByLabelText("Метрики");
    expect(metrics.textContent).toContain("124,5 / 90");
    expect(metrics.textContent).toContain("+38,3% к экспертам");
    expect(screen.getByTestId("calibration-usage").textContent).toBe("Hermes: 422 тыс. токенов");
    const report = screen.getByLabelText("Отчёт Hermes");
    expect(within(report).getByRole("heading", { name: "Итог" })).toBeTruthy();
    const proposals = screen.getByLabelText("Предложения к руководству");
    expect(proposals.textContent).toContain("ждут решения: 2");
    expect(proposals.textContent).toContain("Проверку каждой истории с логикой выносить отдельной задачей QA");
    expect(proposals.textContent).toContain("было");
    fireEvent.click(screen.getByRole("tab", { name: /Добавили эксперты/ }));
    expect(screen.getByText("Проверить создание заявки")).toBeTruthy();
  });

  it("предложение: правка формулировки и принятие, отклонение с причиной", async () => {
    const calls: { url: string; body?: string }[] = [];
    global.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      calls.push({ url: `${init?.method ?? "GET"} ${url}`, body: init?.body as string | undefined });
      if (url.startsWith("/api/calibration/runs?") || url === "/api/calibration/runs") return reply([{ ...done, proposals: undefined }]);
      if (url === "/api/calibration/runs/r1") return reply(done);
      if (url === "/api/calibration/proposals/pr2/accept") {
        return reply({ proposal: { ...done.proposals![1], status: "accepted", appliedVersion: 2, appliedText: "3–5 задач на историю", decidedBy: "a@b.c", decidedAt: "2026-10-09T11:00:00Z" }, guide: guideV2 });
      }
      if (url === "/api/calibration/proposals/pr1/reject") {
        return reply({ proposal: { ...done.proposals![0], status: "rejected", decisionNote: "QA уже в задачах", decidedBy: "a@b.c", decidedAt: "2026-10-09T11:00:00Z" }, guide: guideV2 });
      }
      return reply({});
    }) as typeof fetch;

    const { CalibrationPage } = await import("./CalibrationPage");
    render(<CalibrationPage />);
    fireEvent.click(await screen.findByRole("button", { name: /Портал заявок/ }));
    const cards = await screen.findAllByTestId("proposal");

    fireEvent.click(within(cards[1]).getByRole("button", { name: /Поправить/ }));
    fireEvent.change(within(cards[1]).getByLabelText("Формулировка правила"), { target: { value: "3–5 задач на историю" } });
    await act(async () => { fireEvent.click(within(cards[1]).getByRole("button", { name: /Принять с правкой/ })); });
    const accept = calls.find((c) => c.url === "POST /api/calibration/proposals/pr2/accept");
    expect(JSON.parse(accept!.body!)).toEqual({ text: "3–5 задач на историю" });
    await waitFor(() => expect(screen.getAllByTestId("proposal")[1].dataset.status).toBe("accepted"));
    expect(screen.getAllByTestId("proposal")[1].textContent).toContain("Принято · версия 2");

    fireEvent.click(within(screen.getAllByTestId("proposal")[0]).getByRole("button", { name: /Отклонить/ }));
    fireEvent.change(screen.getByLabelText("Причина отклонения"), { target: { value: "QA уже в задачах" } });
    await act(async () => { fireEvent.click(within(screen.getAllByTestId("proposal")[0]).getByRole("button", { name: /Отклонить/ })); });
    const reject = calls.find((c) => c.url === "POST /api/calibration/proposals/pr1/reject");
    expect(JSON.parse(reject!.body!)).toEqual({ note: "QA уже в задачах" });
    await waitFor(() => expect(screen.getAllByTestId("proposal")[0].textContent).toContain("Причина: QA уже в задачах"));
    expect(screen.getByLabelText("Предложения к руководству").textContent).not.toContain("ждут решения");
  });

  it("руководство: версии и откат", async () => {
    const calls: string[] = [];
    let current = guideV2;
    global.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      calls.push(`${init?.method ?? "GET"} ${url}`);
      if (url.startsWith("/api/calibration/runs")) return reply([]);
      if (url === "/api/estimation-guide") {
        const versions = [current, guideV2, guideV1].filter((v, i, a) => a.findIndex((x) => x.version === v.version) === i)
          .map((v) => ({ version: v.version, author: v.author, comment: v.comment, ruleCount: v.rules.length, createdAt: v.createdAt }));
        return reply({ current, versions });
      }
      if (url === "/api/estimation-guide/versions/1") return reply(guideV1);
      if (url === "/api/estimation-guide/rollback") {
        current = { ...guideV1, version: 3, comment: "Откат к версии 1", author: "a@b.c" };
        return reply(current);
      }
      return reply({});
    }) as typeof fetch;
    vi.spyOn(window, "confirm").mockReturnValue(true);

    const { CalibrationPage } = await import("./CalibrationPage");
    render(<CalibrationPage />);
    fireEvent.click(screen.getByRole("tab", { name: /Руководство по оценке/ }));
    const rules = await screen.findByLabelText("Правила руководства");
    expect(rules.textContent).toContain("Версия 2");
    expect(rules.textContent).toContain("3–4 задачи на историю");
    expect(within(rules).queryByRole("button", { name: /Откатить/ })).toBeNull();

    fireEvent.click(within(screen.getByLabelText("История версий")).getByRole("button", { name: /v1/ }));
    await waitFor(() => expect(screen.getByLabelText("Правила руководства").textContent).toContain("Около 2–3 задач"));
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: /Откатить к этой версии/ })); });
    expect(calls).toContain("POST /api/estimation-guide/rollback");
    await waitFor(() => expect(screen.getByLabelText("Правила руководства").textContent).toContain("Версия 3"));
    expect(screen.getByLabelText("История версий").textContent).toContain("Откат к версии 1");
  });
});
