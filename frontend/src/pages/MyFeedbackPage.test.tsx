import { describe, it, expect, vi, afterEach } from "vitest";
import { render, screen, cleanup } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { MyFeedbackPage } from "./MyFeedbackPage";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("MyFeedbackPage", () => {
  it("показывает мои обращения со статусом в бэклоге", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response(JSON.stringify({
      items: [{
        id: "f1", author: "dev@raftds.com", kind: "idea", text: "Экспорт в Confluence", page: "/guide/backlog",
        projectId: "", projectTitle: "", hasScreenshot: false, status: "backlog", area: "packages", priority: "high",
        assignee: "lead@raftds.com", adminNote: "", updatedBy: "", createdAt: "2026-10-14T06:00:00Z", updatedAt: "2026-10-14T06:00:00Z",
      }],
    })));
    render(<MemoryRouter><MyFeedbackPage /></MemoryRouter>);

    const item = await screen.findByTestId("my-feedback-item");
    expect(fetchMock.mock.calls[0][0]).toBe("/api/feedback");
    expect(item.textContent).toContain("Экспорт в Confluence");
    expect(item.textContent).toContain("Бэклог");
    expect(item.textContent).toContain("Пакеты");
    expect(item.textContent).toContain("исполнитель: lead@raftds.com");
  });
});
