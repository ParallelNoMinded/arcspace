import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import type { MLDeliveryResponse } from "./api";

const empty: MLDeliveryResponse = { state: { version: 1, hasDS: false }, rocketChatEnabled: true };
const api = vi.hoisted(() => ({ get: vi.fn(), update: vi.fn(), fetchThread: vi.fn() }));
vi.mock("./api", () => ({ mlDeliveryApi: api }));

import { MLDeliveryPage } from "./MLDeliveryPage";

beforeEach(() => {
  Object.values(api).forEach((f) => f.mockReset());
  api.get.mockResolvedValue(empty);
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
});
