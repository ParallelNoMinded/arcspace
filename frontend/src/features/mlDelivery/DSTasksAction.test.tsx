import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import type { MLDeliveryResponse } from "./api";

const api = vi.hoisted(() => ({ get: vi.fn(), tasks: vi.fn(), startTasks: vi.fn(), applyTasks: vi.fn(), reviewEstimate: vi.fn() }));
vi.mock("./api", () => ({ mlDeliveryApi: api }));
const wait = vi.hoisted(() => vi.fn());
vi.mock("../../services/api", () => ({ waitForJobResult: wait }));
const wbs = vi.hoisted(() => ({ getWBSFlat: vi.fn(), replace: vi.fn() }));
vi.mock("../../services/wbsFlatApi", () => ({ getWBSFlat: wbs.getWBSFlat }));
vi.mock("../../components/wbs/wbs-store", () => ({ replace: wbs.replace }));

import { DSTasksAction } from "./DSTasksAction";

const base: MLDeliveryResponse = { state: { version: 1, hasDS: false }, rocketChatEnabled: true };
const noProposal = { proposal: null, proposalStale: false, estimate: { after: { at: "", fullHours: 40, aiHours: 10, tasks: 1 } } };

beforeEach(() => {
  Object.values(api).forEach((f) => f.mockReset());
  wait.mockReset(); wbs.getWBSFlat.mockReset(); wbs.replace.mockReset();
  api.tasks.mockResolvedValue(noProposal);
});

describe("DSTasksAction", () => {
  it("does not apply a proposal from an older document revision", async () => {
    api.get.mockResolvedValue({ ...base, state: { version: 1, hasDS: true, docsVersion: 2, docsStatus: "approved" } });
    api.tasks.mockResolvedValue({ ...noProposal, proposalStale: true, proposal: { changes: [{ kind: "remove", key: "remove:old", before: { name: "Старая задача", hours: 8 } }] } });
    render(<DSTasksAction projectId="p1" />);
    fireEvent.click((await screen.findByText("DS-задачи")).closest("button")!);
    fireEvent.click(await screen.findByLabelText("Применить remove:old"));
    expect(screen.getByText(/Применить выбранное/).closest("button")).toBeDisabled();
    expect(api.applyTasks).not.toHaveBeenCalled();
  });
  it("hides the apply button when there is nothing to choose and rounds hours", async () => {
    api.get.mockResolvedValue({ state: { hasDS: true, docsStatus: "approved" } });
    api.tasks.mockResolvedValue({ proposal: { changes: [] }, proposalStale: false,
      estimate: { before: { at: "", fullHours: 0, aiHours: 0, tasks: 0 }, after: { at: "", fullHours: 532, aiHours: 166.29999999999995, tasks: 3 } } });
    render(<DSTasksAction projectId="p1" />);
    fireEvent.click((await screen.findByText("DS-задачи")).closest("button")!);
    expect(await screen.findByText(/разница: полная \+532, AI \+166\.3\)/)).toBeTruthy();
    expect(screen.queryByText(/Применить выбранное/)).toBeNull();
  });
  it("is hidden without a DS part and disabled until the documents are approved", async () => {
    api.get.mockResolvedValue(base);
    const none = render(<DSTasksAction projectId="p1" />);
    await waitFor(() => expect(api.get).toHaveBeenCalled());
    expect(none.container.textContent).toBe("");
    none.unmount();

    api.get.mockResolvedValue({ ...base, state: { version: 1, hasDS: true, docsVersion: 1, docsStatus: "draft" } });
    render(<DSTasksAction projectId="p1" />);
    const btn = (await screen.findByText("DS-задачи")).closest("button") as HTMLButtonElement;
    expect(btn.disabled).toBe(true);
  });

  it("adds tasks to the WBS by itself, shows the summary and applies only the decisions the DS ticked", async () => {
    const st = { version: 1, hasDS: true, docsVersion: 1, docsStatus: "approved" as const };
    const pending = { kind: "remove" as const, key: "remove:TSK-0012", before: { id: "TSK-0012", storyId: "S1", name: "Устарело", hours: 4, mlRef: "06 §1" } };
    const manual = { kind: "change" as const, key: "change:TSK-0010", manual: true, before: { id: "TSK-0010", storyId: "S1", name: "Золотой набор", hours: 16, mlRef: "05 §3" }, task: { name: "Золотой набор", hours: 20, mlRef: "05 §3" } };
    const estimate = { before: { at: "", fullHours: 40, aiHours: 10, tasks: 1 }, after: { at: "", fullHours: 52, aiHours: 22, tasks: 3 } };
    api.get.mockResolvedValue({ ...base, state: st });
    api.tasks.mockResolvedValueOnce(noProposal).mockResolvedValue({ proposal: { basis: "approved", docsVersion: 1, createdAt: "", changes: [manual, pending],
      skipped: [{ name: "Настройка индекса", duplicateOf: "Настройка Managed RAG" }], removed: [{ name: "Создание эталонного набора", duplicateOf: "Эталонный набор вопросов и ответов" }] }, proposalStale: false, estimate });
    api.startTasks.mockResolvedValue({ jobId: "jt" });
    wait.mockResolvedValue({ added: 2, changed: 1, removedDuplicates: 1, skipped: 1, pending: 2 });
    api.applyTasks.mockResolvedValue({ applied: 1, state: st, estimate });
    wbs.getWBSFlat.mockResolvedValue({ phases: [], epics: [], stories: [], tasks: [], risks: [] });

    render(<DSTasksAction projectId="p1" />);
    fireEvent.click((await screen.findByText("DS-задачи")).closest("button")!);
    fireEvent.click(await screen.findByText("Добавить DS-задачи по документам"));
    expect(await screen.findByText(/Добавлено задач: 2, обновлено: 1, пропущено дублей: 1, убрано дублей: 1, ждут вашего решения: 2/)).toBeTruthy();
    expect(api.applyTasks).not.toHaveBeenCalled();
    await waitFor(() => expect(wbs.replace).toHaveBeenCalledWith("p1", expect.objectContaining({ tasks: [] })));
    expect(screen.getByText(/Не добавлено как дубли: 1/)).toBeTruthy();
    expect(screen.getByText(/Убрано как дубли уже добавленных задач: 1/)).toBeTruthy();
    expect(screen.getByText(/правилась вручную/)).toBeTruthy();
    expect(screen.getByText(/разница: полная \+12, AI \+12/)).toBeTruthy();

    const apply = screen.getByText(/Применить выбранное/).closest("button") as HTMLButtonElement;
    expect(apply.disabled).toBe(true);
    fireEvent.click(screen.getByLabelText("Применить remove:TSK-0012"));
    fireEvent.click(apply);
    await waitFor(() => expect(api.applyTasks).toHaveBeenCalledWith("p1", ["remove:TSK-0012"]));
  });

  it("DS marks the estimate as reviewed", async () => {
    const applied = { version: 1, hasDS: true, docsVersion: 1, docsStatus: "approved" as const, dsTasks: { appliedAt: "2026-11-16T10:00:00Z", basis: "approved" as const } };
    api.get.mockResolvedValueOnce({ ...base, state: applied })
      .mockResolvedValue({ ...base, state: { ...applied, estimateReview: { by: "ds@x", at: "2026-11-16T11:00:00Z", version: 1 } } });
    api.reviewEstimate.mockResolvedValue(base);
    wbs.getWBSFlat.mockResolvedValue({ phases: [], epics: [], stories: [], tasks: [], risks: [] });
    render(<DSTasksAction projectId="p1" />);
    fireEvent.click((await screen.findByText("DS-задачи")).closest("button")!);
    expect(await screen.findByText("Оценка DS-части не проверена DS")).toBeTruthy();
    fireEvent.click(screen.getByText("Оценка DS-части проверена"));
    await waitFor(() => expect(api.reviewEstimate).toHaveBeenCalledWith("p1", true));
    expect(await screen.findByText(/Оценка DS-части проверена: ds@x/)).toBeTruthy();
  });
});
