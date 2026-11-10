import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import type { MLDeliveryResponse } from "./api";

const empty: MLDeliveryResponse = { state: { version: 1, hasDS: false }, rocketChatEnabled: true };
const api = vi.hoisted(() => ({ get: vi.fn(), update: vi.fn(), fetchThread: vi.fn(), artifacts: vi.fn(), startFacts: vi.fn(), startDocs: vi.fn(), saveDoc: vi.fn(), approve: vi.fn(), reopen: vi.fn(), publish: vi.fn() }));
vi.mock("./api", () => ({ mlDeliveryApi: api }));
const wait = vi.hoisted(() => vi.fn());
vi.mock("../../services/api", () => ({ waitForJobResult: wait }));

import { MLDeliveryPage } from "./MLDeliveryPage";
import { stripFrontMatter } from "./MarkdownDoc";
import { MLDeliveryFlag, mlFlagText } from "./MLDeliveryFlag";

beforeEach(() => {
  Object.values(api).forEach((f) => f.mockReset());
  wait.mockReset();
  api.get.mockResolvedValue(empty);
  api.artifacts.mockResolvedValue({ facts: [], docs: [] });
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
    api.approve.mockResolvedValue({ ...approved, wikiError: "нет документа с заголовком треда" });
    api.publish.mockResolvedValue({ ...approved, wikiPublished: 2, state: { ...approved.state, wiki: { parentId: "p", parentTitle: "t", publishedAt: "2026-11-09T12:00:00Z", publishedVersion: 1 } } });
    render(<MLDeliveryPage projectId="p1" />);
    fireEvent.click(await screen.findByText("Утвердить документы"));
    expect(await screen.findByText(/в SalesWiki не опубликовано: нет документа/)).toBeTruthy();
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
});
