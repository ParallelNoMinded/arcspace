import { describe, it, expect, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, within } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { ThemeProvider } from "./context/ThemeContext";
import App from "./App";

const PRD = "# Марс — PRD\n\n## Фаза 1\n\n- [ ] модуль планирования\n";

beforeEach(() => {
  Object.defineProperty(window, "matchMedia", {
    value: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
    writable: true,
    configurable: true,
  });
  localStorage.clear();
  global.fetch = (async (input: unknown, init?: RequestInit) => {
    const url = String(input);
    const method = (init?.method ?? "GET").toUpperCase();
    const reply = (v: unknown) => ({ ok: true, status: 200, json: async () => v, text: async () => JSON.stringify(v) });
    if (url.includes("/api/projects/p1") && method === "GET") {
      return reply({
        id: "p1", title: "Марс", author: "a@b.c", requirements: PRD,
        result: { pumlCode: "@startuml\nA -> B\n@enduml", prdSource: { fileName: "mars-prd.md", uploadedAt: "2026-10-08T09:00:00Z" } },
        updated_at: new Date().toISOString(),
      });
    }
    if (url.includes("/api/render-puml")) return reply({ svg: "<svg width=\"10\" height=\"10\"></svg>" });
    if (url.includes("/api/me")) return reply({ email: "a@b.c", role: "admin" });
    if (url.includes("/api/fcc/v1/models")) return reply({ data: [] });
    return reply([]);
  }) as typeof fetch;
});

afterEach(() => {
  document.body.innerHTML = "";
});

describe("раздел PRD", () => {
  it("из Проектов открывает PRD проекта в отдельном окне", async () => {
    render(
      <MemoryRouter initialEntries={["/p/p1"]}>
        <ThemeProvider>
          <App />
        </ThemeProvider>
      </MemoryRouter>
    );
    await waitFor(() => expect(screen.getByTestId("project-title").textContent).toContain("Марс"), { timeout: 8000 });
    fireEvent.click(screen.getByRole("button", { name: "Проекты" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: "PRD" }));

    const view = await screen.findByTestId("prd-view");
    expect(within(view).getByRole("heading", { level: 1, name: "Марс — PRD" })).toBeTruthy();
    expect(within(view).getByText("mars-prd.md")).toBeTruthy();

    // Закрыть окно (Escape).
    fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.queryByTestId("prd-view")).toBeNull();
  });
});
