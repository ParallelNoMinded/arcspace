import { describe, it, expect, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { ThemeProvider } from "./context/ThemeContext";
import App from "./App";

// Регрессия «правки по фидбеку откатываются»: общее сохранение проекта писало
// все схемы из браузера и затирало версии, которые сохранил сервер (модель
// архитектуры, пакет Production). Теперь оно пишет только правленные вручную.

type Call = { method: string; url: string; body: any };
let calls: Call[];
let savedC1: { pumlCode: string; summary: string };

const C1 = "@startuml\nPerson(u, \"Пользователь\")\n@enduml";

beforeEach(() => {
  calls = [];
  savedC1 = { pumlCode: C1, summary: "" };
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
        id: "p1", title: "Портал заявок", author: "a@b.c", requirements: "PRD: портал заявок",
        result: { pumlCode: C1, c1Context: savedC1, c2Containers: { pumlCode: C1, summary: "c2" } },
        updated_at: new Date().toISOString(),
      });
    }
    if (url.includes("/api/projects/p1")) {
      if (method === "PUT" && body?.result?.c1Context) savedC1 = body.result.c1Context;
      return reply({});
    }
    if (url.includes("/api/render-puml")) return reply({ svg: '<svg width="10" height="10"><text>Предпросмотр C1</text></svg>' });
    if (url.includes("/api/me")) return reply({ email: "a@b.c", role: "admin" });
    if (url.includes("/api/fcc/v1/models")) return reply({ data: [] });
    return reply([]);
  }) as typeof fetch;
});

afterEach(() => {
  document.body.innerHTML = "";
});

describe("сохранение проекта", () => {
  it("очищает редактор и предпросмотр C1 и сохраняет пустой код", async () => {
    const project = () => render(
      <MemoryRouter initialEntries={["/p/p1"]}>
        <ThemeProvider><App /></ThemeProvider>
      </MemoryRouter>
    );
    const opened = project();
    await screen.findByLabelText(/Закрыть проект/);
    const editor = opened.container.querySelector<HTMLTextAreaElement>("#code_editor")!;
    expect(editor.value).toBe(C1);
    await screen.findByText("Предпросмотр C1");
    fireEvent.change(editor, { target: { value: "" } });
    expect(editor.value).toBe("");
    await waitFor(() => expect(screen.queryByText("Предпросмотр C1")).toBeNull());

    fireEvent.click(await screen.findByLabelText(/Закрыть проект/));
    await waitFor(() => expect(savedC1.pumlCode).toBe(""));
    opened.unmount();
    const reopened = project();
    await screen.findByLabelText(/Закрыть проект/);
    expect(reopened.container.querySelector<HTMLTextAreaElement>("#code_editor")?.value).toBe("");
  });

  it("при закрытии проекта не перезаписывает схемы, которые не правились вручную", async () => {
    render(
      <MemoryRouter initialEntries={["/p/p1"]}>
        <ThemeProvider>
          <App />
        </ThemeProvider>
      </MemoryRouter>
    );
    fireEvent.click(await screen.findByLabelText(/Закрыть проект/, {}, { timeout: 8000 }));
    await waitFor(() => expect(calls.some((c) => c.method === "PUT" && c.url.includes("/api/projects/p1"))).toBe(true), { timeout: 8000 });
    for (const put of calls.filter((c) => c.method === "PUT" && c.url.includes("/api/projects/p1"))) {
      const result = put.body?.result ?? {};
      for (const key of ["c1Context", "c2Containers", "_c3", "_deploy", "_sequence", "_er", "_api"]) {
        expect(result, `PUT must not carry ${key}`).not.toHaveProperty(key);
      }
    }
  });
});
