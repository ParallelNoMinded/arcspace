import { describe, it, expect, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { ThemeProvider } from "./context/ThemeContext";
import App from "./App";

// Замечание клиента: C3/Deploy/Seq/ER/API «не строятся». Проект, открытый по
// ссылке /p/:id (или из списка), не заполнял requirementsInput — генерация
// вкладок уходила без PRD, а результат не сохранялся (устаревшее замыкание).

type Call = { method: string; url: string; body: any };
let calls: Call[];
// Схема, уже сохранённая сервером (генерация закончилась, пока пользователь был не на вкладке).
let serverC3: { pumlCode: string; summary: string } | undefined;
let projectGets = 0;

const C1 = "@startuml\nPerson(u, \"Пользователь\")\n@enduml";
const C3 = "@startuml\nComponent(api, \"API\", \"Go\")\n@enduml";

beforeEach(() => {
  calls = [];
  serverC3 = undefined;
  projectGets = 0;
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
      projectGets++;
      // Первое открытие — без C3; дальше — то, что успел сохранить сервер.
      const withC3 = projectGets > 1 && serverC3 ? { _c3: serverC3 } : {};
      return reply({
        id: "p1", title: "Портал заявок", author: "a@b.c", requirements: "PRD: портал заявок",
        result: { pumlCode: C1, c1Context: { pumlCode: C1, summary: "c1" }, ...withC3 },
        updated_at: new Date().toISOString(),
      });
    }
    if (url.includes("/api/projects/p1")) return reply({});
    if (url.includes("/api/diagram/c3")) return reply({ jobId: "j-c3", position: 1, status: "queued" });
    if (url.includes("/api/jobs/j-c3")) return reply({ id: "j-c3", status: "done", result: { pumlCode: C3, summary: "c3" } });
    if (url.includes("/api/render-puml")) return reply({ svg: "<svg width=\"10\" height=\"10\"></svg>" });
    if (url.includes("/api/me")) return reply({ email: "a@b.c", role: "admin" });
    if (url.includes("/api/fcc/v1/models")) return reply({ data: [] });
    return reply([]);
  }) as typeof fetch;
});

afterEach(() => {
  document.body.innerHTML = "";
});

describe("генерация вкладок схем в открытом проекте", () => {
  it("C3 генерируется по PRD проекта и сохраняется в проект", async () => {
    render(
      <MemoryRouter initialEntries={["/p/p1"]}>
        <ThemeProvider>
          <App />
        </ThemeProvider>
      </MemoryRouter>
    );
    await waitFor(() => expect(calls.some((c) => c.method === "GET" && c.url.includes("/api/projects/p1"))).toBe(true), { timeout: 8000 });
    // Вкладка без схемы — окно выбора модели, затем генерация.
    fireEvent.click(await screen.findByRole("tab", { name: "+ C3" }, { timeout: 8000 }));
    fireEvent.click(await screen.findByRole("button", { name: "Сгенерировать" }, { timeout: 8000 }));

    await waitFor(() => {
      const req = calls.find((c) => c.url.includes("/api/diagram/c3"));
      expect(req?.body.requirements).toBe("PRD: портал заявок");
      expect(req?.body.projectId).toBe("p1");
    }, { timeout: 8000 });

    await waitFor(() => {
      const save = calls.find((c) => c.method === "PUT" && c.url.includes("/api/projects/p1") && c.body?.result?._c3);
      expect(save?.body.result._c3.pumlCode).toBe(C3);
      // PUT перезаписывает requirements — частичное сохранение их не теряет.
      expect(save?.body.requirements).toBe("PRD: портал заявок");
    }, { timeout: 8000 });
  });

  it("схему, уже сохранённую сервером, не генерирует заново", async () => {
    serverC3 = { pumlCode: C3, summary: "c3 с сервера" };
    render(
      <MemoryRouter initialEntries={["/p/p1"]}>
        <ThemeProvider>
          <App />
        </ThemeProvider>
      </MemoryRouter>
    );
    await waitFor(() => expect(projectGets).toBeGreaterThan(0), { timeout: 8000 });
    fireEvent.click(await screen.findByRole("tab", { name: "+ C3" }, { timeout: 8000 }));
    await waitFor(() => expect(projectGets).toBeGreaterThan(1), { timeout: 8000 });
    // Схема уже на сервере — окно выбора модели не нужно.
    expect(screen.queryByRole("dialog", { name: /Генерация C3/ })).toBeNull();
    await waitFor(() => expect(calls.some((c) => c.url.includes("/api/render-puml") && String(c.body?.code ?? "").includes("Component(api"))).toBe(true), { timeout: 8000 });
    expect(calls.some((c) => c.url.includes("/api/diagram/"))).toBe(false);
  });
});
