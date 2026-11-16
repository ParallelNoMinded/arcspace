import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import type { MLDeliveryResponse } from "./api";

const empty: MLDeliveryResponse = { state: { version: 1, hasDS: false }, rocketChatEnabled: true };
const api = vi.hoisted(() => ({ get: vi.fn(), update: vi.fn(), fetchThread: vi.fn(), artifacts: vi.fn(), startFacts: vi.fn(), startDocs: vi.fn(), saveDoc: vi.fn(), approve: vi.fn(), reopen: vi.fn(), publish: vi.fn(), tasks: vi.fn(), startTasks: vi.fn(), applyTasks: vi.fn(), reviewEstimate: vi.fn() }));
vi.mock("./api", () => ({ mlDeliveryApi: api }));
const wait = vi.hoisted(() => vi.fn());
vi.mock("../../services/api", () => ({ waitForJobResult: wait }));
const wbs = vi.hoisted(() => ({ getWBSFlat: vi.fn(), replace: vi.fn() }));
vi.mock("../../services/wbsFlatApi", () => ({ getWBSFlat: wbs.getWBSFlat }));
vi.mock("../../components/wbs/wbs-store", () => ({ replace: wbs.replace }));

import { MLDeliveryPage } from "./MLDeliveryPage";
import { stripFrontMatter } from "./MarkdownDoc";
import { MLDeliveryFlag, mlBadge, mlFlagText } from "./MLDeliveryFlag";
import { DSRiskPanel, hoursRange } from "./DSRiskPanel";

beforeEach(() => {
  Object.values(api).forEach((f) => f.mockReset());
  wait.mockReset();
  api.get.mockResolvedValue(empty);
  api.artifacts.mockResolvedValue({ facts: [], docs: [] });
  api.tasks.mockResolvedValue({ proposal: null, proposalStale: false, estimate: { after: { at: "", fullHours: 40, aiHours: 10, tasks: 1 } } });
  wbs.getWBSFlat.mockReset(); wbs.replace.mockReset();
});

describe("MLDeliveryPage", () => {
  it("sets the DS flag", async () => {
    api.update.mockResolvedValue({ ...empty, state: { version: 1, hasDS: true } });
    render(<MLDeliveryPage projectId="p1" />);
    fireEvent.click(await screen.findByLabelText("В проекте есть DS-часть"));
    await waitFor(() => expect(api.update).toHaveBeenCalledWith("p1", { hasDS: true }));
  });

  it("saves the link, then loads the thread and shows the result", async () => {
    const link = "https://chat.raftds.com/channel/Opportunities?msg=abcdefghij0123456";
    api.update.mockResolvedValue({ ...empty, state: { version: 1, hasDS: false, threadUrl: link } });
    api.fetchThread.mockResolvedValue({
      ...empty,
      state: { version: 1, hasDS: false, threadUrl: link, threadTitle: "Урал-Цинк", threadMessages: 251, threadFetchedAt: "2026-11-09T10:00:00Z" },
    });
    render(<MLDeliveryPage projectId="p1" />);
    const load = (await screen.findByText("Загрузить тред")).closest("button")!;
    expect((load as HTMLButtonElement).disabled).toBe(true); // ссылки ещё нет
    fireEvent.change(screen.getByLabelText("Ссылка на тред"), { target: { value: link } });
    fireEvent.click(screen.getByText("Сохранить"));
    await waitFor(() => expect(api.update).toHaveBeenCalledWith("p1", { threadUrl: link }));
    await waitFor(() => expect((load as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(load);
    expect(await screen.findByText(/сообщений: 251/)).toBeTruthy();
  });

  it("warns when Rocket Chat is not configured and shows API errors", async () => {
    api.get.mockResolvedValue({ ...empty, rocketChatEnabled: false });
    render(<MLDeliveryPage projectId="p1" />);
    expect(await screen.findByText(/Rocket Chat не настроен/)).toBeTruthy();
    api.update.mockRejectedValue(new Error("нужна ссылка на сообщение"));
    fireEvent.change(screen.getByLabelText("Ссылка на тред"), { target: { value: "bad" } });
    fireEvent.click(screen.getByText("Сохранить"));
    expect(await screen.findByText("нужна ссылка на сообщение")).toBeTruthy();
  });

  const withFacts: MLDeliveryResponse = { ...empty, state: { version: 1, hasDS: true, factsCount: 2, docsVersion: 1, docsStatus: "draft", openTbd: 1 } };
  const doc = { num: "01", title: "PRD", markdown: "# 01\nТекст [F1]", tbd: [{ doc: "01", question: "Кто владелец?", owner: "BDM", impact: "часы не оцениваются" }], generatedAt: "2026-11-09T10:00:00Z" };

  it("collects facts through a background job and refreshes the state", async () => {
    api.startFacts.mockResolvedValue({ jobId: "j1" });
    wait.mockResolvedValue({});
    api.get.mockResolvedValueOnce(empty).mockResolvedValue(withFacts);
    render(<MLDeliveryPage projectId="p1" />);
    fireEvent.click(await screen.findByText("Собрать факты"));
    await waitFor(() => expect(wait).toHaveBeenCalledWith("j1"));
    expect(await screen.findByText(/Фактов: 2/)).toBeTruthy();
  });

  it("shows job failure but still refreshes partial documents", async () => {
    api.get.mockResolvedValue(withFacts);
    api.artifacts.mockResolvedValue({ facts: [], docs: [doc] });
    api.startDocs.mockResolvedValue({ jobId: "j2" });
    wait.mockRejectedValue(new Error("сохранено документов: 1, повторите создание"));
    render(<MLDeliveryPage projectId="p1" />);
    fireEvent.click(await screen.findByText("Создать все документы"));
    expect(await screen.findByText(/повторите создание/)).toBeTruthy();
    expect(screen.getByText("01 PRD")).toBeTruthy();
  });

  it("regenerates only selected docs, edits one and approves", async () => {
    api.get.mockResolvedValue(withFacts);
    api.artifacts.mockResolvedValue({ facts: [], docs: [doc] });
    api.startDocs.mockResolvedValue({ jobId: "j3" });
    wait.mockResolvedValue({});
    api.saveDoc.mockResolvedValue({ state: withFacts.state, docs: [doc] });
    api.approve.mockResolvedValue({ ...withFacts, state: { ...withFacts.state, docsStatus: "approved", approval: { by: "a@b", at: "2026-11-09T11:00:00Z", version: 1 } } });
    render(<MLDeliveryPage projectId="p1" />);
    fireEvent.click(await screen.findByLabelText("Выбрать 01"));
    fireEvent.click(screen.getByText(/Пересоздать выбранные/));
    await waitFor(() => expect(api.startDocs).toHaveBeenCalledWith("p1", ["01"]));
    fireEvent.click(await screen.findByText("01 PRD"));
    expect(await screen.findByText(/Кто владелец\?/)).toBeTruthy();
    fireEvent.click(screen.getByText("Править"));
    fireEvent.change(screen.getByLabelText("Текст документа"), { target: { value: "# новый" } });
    fireEvent.click(screen.getAllByText("Сохранить").at(-1)!); // кнопка редактора, не поле ссылки
    await waitFor(() => expect(api.saveDoc).toHaveBeenCalledWith("p1", "01", "# новый"));
    fireEvent.click(await screen.findByText("Утвердить документы"));
    expect(await screen.findByText(/Утверждено: a@b/)).toBeTruthy();
  });

  it("hides the YAML front matter in the rendered view only", () => {
    expect(stripFrontMatter("---\ntags:\n  - ml\nstatus: draft\n---\n\n# 05 Plan\n")).toBe("# 05 Plan\n");
    expect(stripFrontMatter("# Без шапки\n---\nтекст")).toBe("# Без шапки\n---\nтекст");
  });

  it("reports a failed wiki publication after approval and republishes with a parent link", async () => {
    const approved = { ...withFacts, state: { ...withFacts.state, docsStatus: "approved" as const, approval: { by: "a@b", at: "2026-11-09T11:00:00Z", version: 1 } } };
    api.get.mockResolvedValue(withFacts);
    api.artifacts.mockResolvedValue({ facts: [], docs: [doc] });
    api.approve.mockResolvedValue({ ...approved, wikiError: "нет документа с заголовком треда", passportFacts: 3 });
    api.publish.mockResolvedValue({ ...approved, wikiPublished: 2, state: { ...approved.state, wiki: { parentId: "p", parentTitle: "t", publishedAt: "2026-11-09T12:00:00Z", publishedVersion: 1 } } });
    render(<MLDeliveryPage projectId="p1" />);
    fireEvent.click(await screen.findByText("Утвердить документы"));
    expect(await screen.findByText(/в SalesWiki не опубликовано: нет документа/)).toBeTruthy();
    expect(screen.getByText(/В паспорт PRD добавлено предложенных фактов из треда: 3/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Ссылка на родителя в SalesWiki"), { target: { value: "https://w/doc/x-abc" } });
    fireEvent.click(screen.getByText("В SalesWiki"));
    await waitFor(() => expect(api.publish).toHaveBeenCalledWith("p1", "https://w/doc/x-abc"));
    expect(await screen.findByText(/Опубликовано в SalesWiki: 2/)).toBeTruthy();
    expect(await screen.findByText(/В SalesWiki: версия 1/)).toBeTruthy();
  });

  it("shows the stale banner for a project carried over from an older PRD", async () => {
    api.get.mockResolvedValue({ ...empty, state: { version: 1, hasDS: true, docsVersion: 2, docsStatus: "draft", stale: true } });
    render(<MLDeliveryPage projectId="p1" />);
    expect(await screen.findByText(/Перенесено из прошлой версии PRD/)).toBeTruthy();
  });

  it("flag: shown for unchecked and stale DS projects, hidden for approved, non-DS and API errors", async () => {
    expect(mlFlagText("approved")).toBe("");
    api.get.mockResolvedValue({ ...empty, state: { version: 1, hasDS: true, docsStatus: "draft" } });
    const { unmount } = render(<MLDeliveryFlag projectId="p1" />);
    expect(await screen.findByText("ML Delivery не проверен DS")).toBeTruthy();
    unmount();
    api.get.mockResolvedValue({ ...empty, state: { version: 1, hasDS: true, docsStatus: "draft", stale: true } });
    const second = render(<MLDeliveryFlag projectId="p1" />);
    expect(await screen.findByText(/нужна повторная проверка DS/)).toBeTruthy();
    second.unmount();
    for (const res of [{ ...empty, state: { version: 1, hasDS: true, docsStatus: "approved" } }, empty]) {
      api.get.mockResolvedValue(res);
      const r = render(<MLDeliveryFlag projectId="p1" />);
      await waitFor(() => expect(api.get).toHaveBeenCalled());
      expect(r.container.textContent).toBe("");
      r.unmount();
    }
    api.get.mockRejectedValue(new Error("x"));
    const failed = render(<MLDeliveryFlag projectId="p1" />);
    await waitFor(() => expect(api.get).toHaveBeenCalled());
    expect(failed.container.textContent).toBe("");
  });

  it("prepares DS tasks, applies the selected ones, refreshes the WBS store and shows before/after", async () => {
    const st = { version: 1, hasDS: true, docsVersion: 1, docsStatus: "draft" as const };
    const proposal = { basis: "draft" as const, docsVersion: 1, createdAt: "2026-11-16T10:00:00Z", changes: [
      { kind: "add" as const, key: "add:0", task: { name: "Guardrails", hours: 12, role: "ML-инженер", mlRef: "02 §5", storyId: "S1", rationale: "из 02" } },
      { kind: "change" as const, key: "change:TSK-0010", manual: true, before: { id: "TSK-0010", storyId: "S1", name: "Золотой набор", hours: 16, mlRef: "05 §3" }, task: { name: "Золотой набор", hours: 20, mlRef: "05 §3" } },
    ] };
    api.get.mockResolvedValue({ ...empty, state: st });
    api.tasks.mockResolvedValueOnce({ proposal: null, proposalStale: false, estimate: { after: { at: "", fullHours: 40, aiHours: 10, tasks: 1 } } })
      .mockResolvedValueOnce({ proposal, proposalStale: false, estimate: { after: { at: "", fullHours: 40, aiHours: 10, tasks: 1 } } })
      .mockResolvedValue({ proposal: { ...proposal, changes: [proposal.changes[1]] }, proposalStale: false,
        estimate: { before: { at: "", fullHours: 40, aiHours: 10, tasks: 1 }, after: { at: "", fullHours: 52, aiHours: 22, tasks: 2 } } });
    api.startTasks.mockResolvedValue({ jobId: "jt" });
    wait.mockResolvedValue({});
    api.applyTasks.mockResolvedValue({ applied: 1, state: { ...st, dsTasks: { basis: "draft" } }, estimate: {} });
    wbs.getWBSFlat.mockResolvedValue({ phases: [], epics: [], stories: [], tasks: [], risks: [] });

    render(<MLDeliveryPage projectId="p1" />);
    fireEvent.click(await screen.findByText("Обновить DS-задачи по документам"));
    expect(await screen.findByText(/Guardrails/)).toBeTruthy();
    expect(screen.getByText(/правилась вручную/)).toBeTruthy();
    const apply = screen.getByText(/Применить выбранное/).closest("button") as HTMLButtonElement;
    expect(apply.disabled).toBe(true); // пока ничего не отмечено, в WBS ничего не уйдёт
    fireEvent.click(screen.getByLabelText("Применить add:0"));
    fireEvent.click(apply);
    await waitFor(() => expect(api.applyTasks).toHaveBeenCalledWith("p1", ["add:0"]));
    await waitFor(() => expect(wbs.replace).toHaveBeenCalledWith("p1", expect.objectContaining({ tasks: [] })));
    expect(await screen.findByText(/разница: полная \+12, AI \+12/)).toBeTruthy();
  });

  it("risk panel: lists open TBD with a summed hours range, hidden without DS part or questions", async () => {
    expect(hoursRange("сайзинг, +8–16 ч")).toEqual([8, 16]);
    expect(hoursRange("20 ч на разметку")).toEqual([20, 20]);
    expect(hoursRange("влияет на срок")).toBeNull();
    const tbd = (question: string, impact: string) => ({ doc: "05", question, owner: "DS Lead", impact });
    api.get.mockResolvedValue({ ...empty, state: { version: 1, hasDS: true, docsStatus: "draft" } });
    api.artifacts.mockResolvedValue({ facts: [], docs: [
      { num: "05", title: "Evaluation Plan", generatedAt: "", tbd: [tbd("Какой знаменатель?", "+8–16 ч"), tbd("Кто размечает?", "до 10 ч"), tbd("Где датасет?", "срок")] },
      { num: "07", title: "Security", na: true, generatedAt: "", tbd: [tbd("не должен считаться", "99 ч")] },
    ] });
    const { unmount } = render(<DSRiskPanel projectId="p1" />);
    expect(await screen.findByText("Какой знаменатель?")).toBeTruthy();
    expect(screen.getByText(/Влияние на часы: 18–26 ч \(по 2 из 3\)/)).toBeTruthy();
    expect(screen.getByText(/документы ML Delivery не утверждены DS/)).toBeTruthy();
    expect(screen.queryByText("не должен считаться")).toBeNull();
    unmount();
    api.get.mockResolvedValue(empty);
    const none = render(<DSRiskPanel projectId="p1" />);
    await waitFor(() => expect(api.get).toHaveBeenCalled());
    expect(none.container.textContent).toBe("");
  });

  it("DS marks the estimate as reviewed; the flag follows the same order as the server badge", async () => {
    const applied = { version: 1, hasDS: true, docsVersion: 1, docsStatus: "approved" as const, dsTasks: { appliedAt: "2026-11-16T10:00:00Z", basis: "approved" as const } };
    expect(mlBadge(applied)).toBe("estimate");
    expect(mlBadge({ ...applied, estimateReview: { by: "ds@x", at: "", version: 1 } })).toBe("approved");
    expect(mlBadge({ ...applied, stale: true })).toBe("stale");
    expect(mlBadge({ ...applied, docsStatus: "draft" })).toBe("unchecked");
    expect(mlFlagText("estimate")).toBe("Оценка DS-части не проверена");

    api.get.mockResolvedValue({ ...empty, state: applied });
    api.reviewEstimate.mockResolvedValue({ ...empty, state: { ...applied, estimateReview: { by: "ds@x", at: "2026-11-16T11:00:00Z", version: 1 } } });
    render(<MLDeliveryPage projectId="p1" />);
    expect(await screen.findByText("Оценка DS-части не проверена DS")).toBeTruthy();
    fireEvent.click(screen.getByText("Оценка DS-части проверена"));
    await waitFor(() => expect(api.reviewEstimate).toHaveBeenCalledWith("p1", true));
    expect(await screen.findByText(/Оценка DS-части проверена: ds@x/)).toBeTruthy();
  });
});
