import { describe, it, expect, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, within, act } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { ThemeProvider } from "./context/ThemeContext";
import App from "./App";

type Call = { method: string; url: string; body: any };
let calls: Call[];
const TITLE = "Марс - SEQ 6: платформа планирования миссий и логистики";

beforeEach(() => {
  calls = [];
  Object.defineProperty(window, "matchMedia", {
    value: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
    writable: true,
    configurable: true,
  });
  localStorage.clear();
  global.fetch = (async (input: unknown, init?: RequestInit) => {
    const url = String(input);
    const method = (init?.method ?? "GET").toUpperCase();
    const body = init?.body ? JSON.parse(String(init.body)) : undefined;
    calls.push({ method, url, body });
    const reply = (v: unknown) => ({ ok: true, status: 200, json: async () => v, text: async () => JSON.stringify(v) });
    if (url.includes("/api/projects/p1") && method === "GET") {
      return reply({
        id: "p1", title: TITLE, author: "a@b.c", requirements: "PRD: Марс",
        result: { pumlCode: "@startuml\nA -> B\n@enduml" }, updated_at: new Date().toISOString(),
      });
    }
    if (url.includes("/api/projects/p1")) return reply({});
    if (url.includes("/api/render-puml")) return reply({ svg: "<svg width=\"10\" height=\"10\"></svg>" });
    if (url.includes("/api/me")) return reply({ email: "a@b.c", role: "admin" });
    if (url.includes("/api/fcc/v1/models")) return reply({ data: [] });
    return reply([]);
  }) as typeof fetch;
});

afterEach(() => {
  document.body.innerHTML = "";
});

describe("название проекта", () => {
  it("полностью видно над кнопками схем и переименовывается карандашом", async () => {
    render(
      <MemoryRouter initialEntries={["/p/p1"]}>
        <ThemeProvider>
          <App />
        </ThemeProvider>
      </MemoryRouter>
    );
    const header = await screen.findByTestId("project-title", {}, { timeout: 8000 });
    await waitFor(() => expect(within(header).getByText(TITLE)).toBeTruthy(), { timeout: 8000 });

    fireEvent.click(within(header).getByRole("button", { name: "Переименовать проект" }));
    const input = within(header).getByLabelText("Название проекта");
    fireEvent.change(input, { target: { value: "Марс — финальная оценка" } });
    await act(async () => { fireEvent.keyDown(input, { key: "Enter" }); });

    await waitFor(() => {
      const put = calls.find((c) => c.method === "PUT" && c.url.includes("/api/projects/p1") && c.body?.title);
      expect(put?.body.title).toBe("Марс — финальная оценка");
      expect(put?.body.requirements).toBe("PRD: Марс");
    });
    expect(within(header).getByText("Марс — финальная оценка")).toBeTruthy();
    // Закладка тоже переименована.
    expect(screen.getAllByText("Марс — финальная оценка").length).toBeGreaterThan(1);
  });
});
