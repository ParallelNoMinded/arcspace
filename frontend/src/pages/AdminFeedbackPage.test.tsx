import { describe, it, expect, vi, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, cleanup, within } from "@testing-library/react";
import { useAuth } from "../hooks/useAuth";
import { AdminFeedbackPage } from "./AdminFeedbackPage";

vi.mock("../hooks/useAuth", () => ({ useAuth: vi.fn() }));
const mockedAuth = vi.mocked(useAuth);

const item = {
  id: "f1", author: "dev@raftds.com", kind: "bug", text: "Кнопка не работает", page: "/p/x",
  projectId: "x", projectTitle: "Демо", hasScreenshot: true, status: "new", adminNote: "",
  updatedBy: "", createdAt: "2026-10-14T06:00:00Z", updatedAt: "2026-10-14T06:00:00Z",
};

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("AdminFeedbackPage", () => {
  it("не-админу раздел недоступен", () => {
    mockedAuth.mockReturnValue({ auth: { email: "d", role: "developer" }, isAdmin: false, loading: false });
    const fetchMock = vi.spyOn(globalThis, "fetch");
    render(<AdminFeedbackPage onBack={() => {}} />);
    expect(screen.getByText(/только администраторам/)).toBeTruthy();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("список новых, смена статуса убирает карточку и пересчитывает счётчики", async () => {
    mockedAuth.mockReturnValue({ auth: { email: "a", role: "admin" }, isAdmin: true, loading: false });
    const fetchMock = vi.spyOn(globalThis, "fetch").mockImplementation(async (url, init) => {
      if (init?.method === "PATCH") {
        return new Response(JSON.stringify({ ...item, status: "in_progress", updatedBy: "a" }));
      }
      expect(String(url)).toBe("/api/admin/feedback?status=new");
      return new Response(JSON.stringify({ items: [item], counts: { new: 1, in_progress: 0, done: 2, rejected: 0 } }));
    });
    render(<AdminFeedbackPage onBack={() => {}} />);

    const card = await screen.findByTestId("feedback-item");
    expect(within(card).getByText("Кнопка не работает")).toBeTruthy();
    expect(within(card).getByRole("link", { name: "Демо" }).getAttribute("href")).toBe("/p/x");
    expect(screen.getByRole("tab", { name: "Новое · 1" })).toBeTruthy();

    fireEvent.change(within(card).getByLabelText("Статус"), { target: { value: "in_progress" } });
    await waitFor(() => expect(screen.queryByTestId("feedback-item")).toBeNull());
    expect(screen.getByRole("tab", { name: "В работе · 1" })).toBeTruthy();
    expect(screen.getByRole("tab", { name: "Все · 3" })).toBeTruthy();
    const patch = fetchMock.mock.calls.find(([, i]) => i?.method === "PATCH");
    expect(patch?.[0]).toBe("/api/admin/feedback/f1");
    expect(JSON.parse(String(patch?.[1]?.body))).toEqual({ status: "in_progress" });
  });
});
