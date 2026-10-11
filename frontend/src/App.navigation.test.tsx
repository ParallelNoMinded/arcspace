import { describe, it, expect, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router-dom";
import { ThemeProvider } from "./context/ThemeContext";
import App from "./App";

function LocationProbe() {
  const loc = useLocation();
  return <div data-testid="location">{loc.pathname}</div>;
}

function mockFetch(routes: Record<string, unknown>) {
  global.fetch = (async (url: unknown) => {
    const u = String(url);
    for (const [k, v] of Object.entries(routes)) {
      if (u.includes(k)) {
        const body = JSON.stringify(v);
        return { ok: true, status: 200, json: async () => v, text: async () => body };
      }
    }
    return { ok: true, status: 200, json: async () => [], text: async () => "[]" };
  }) as typeof fetch;
}

beforeEach(() => {
  Object.defineProperty(window, "matchMedia", {
    value: () => ({
      matches: false,
      addEventListener() {},
      removeEventListener() {},
    }),
    writable: true,
    configurable: true,
  });
  localStorage.clear();
  mockFetch({
    "/api/me": { email: "a@b.c", role: "admin" },
    "/api/ai/status": [],
    "/api/projects": [
      {
        id: "p1",
        title: "Test project",
        requirements: "do things",
        author: "a@b.c",
        updated_at: new Date().toISOString(),
      },
    ],
    "/api/fcc/providers": [],
    "/api/vault/keys": [],
    "/api/vault/shared/list": [],
    "/api/fcc/v1/models": { data: [] },
  });
});

afterEach(() => {
  document.body.innerHTML = "";
});

function renderAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <ThemeProvider>
        <App />
        <LocationProbe />
      </ThemeProvider>
    </MemoryRouter>
  );
}

function location() {
  const el = screen.getByTestId("location");
  return el.textContent ?? "";
}

describe("navigation", () => {
it("menu 'Список проектов' switches route and renders the list", async () => {
  const { unmount } = renderAt("/workspace");
  await screen.findByText("Архитектура", {}, { timeout: 8000 });

  fireEvent.click(screen.getByText("Проекты"));
  fireEvent.click(await screen.findByText("Список проектов"));

  await waitFor(() => {
    expect(location()).toBe("/projects");
  });
  // Список виден (загрузка / данные / пусто — но не тишина)
  await screen.findByText(/Test project|Загрузка проектов|Проектов пока нет/, {}, { timeout: 5000 });
  unmount();
});

it("logo click returns to landing", async () => {
  const { unmount } = renderAt("/workspace");
  await screen.findByText("Архитектура", {}, { timeout: 8000 });

  fireEvent.click(screen.getByText("AS"));

  await waitFor(() => {
    expect(location()).toBe("/");
  });
  // Сплит лендинга: сначала сплэш, затем форма PRD.
  fireEvent.click(screen.getByRole("button", { name: "СТАРТ" }));
  // Лендинг виден по характерному плейсхолдеру
  await screen.findByPlaceholderText(/Вставьте PRD/, {}, { timeout: 5000 });
  unmount();
});

it("analyze PRD goes directly to analyzing without provider step", async () => {
  const { unmount } = renderAt("/");
  fireEvent.click(screen.getByRole("button", { name: "СТАРТ" }));
  const area = await screen.findByPlaceholderText(/Вставьте PRD/, {}, { timeout: 5000 });
  fireEvent.change(area, { target: { value: "# Presale: CRM для риелторов" } });

  // Кнопка активна всегда — красного круга запрета нет.
  const submit = screen.getByRole("button", { name: /Анализировать PRD/ });
  expect(submit).toBeEnabled();

  fireEvent.click(submit);
  // Переход на /analyzing — сразу, без экрана выбора провайдера.
  await waitFor(() => {
    expect(location()).toBe("/analyzing");
  });
  unmount();
});

it("analyze works with empty input (backend demo prompt)", async () => {
  const { unmount } = renderAt("/");
  fireEvent.click(screen.getByRole("button", { name: "СТАРТ" }));
  await screen.findByPlaceholderText(/Вставьте PRD/, {}, { timeout: 5000 });

  // Пустое поле — кнопка всё равно активна.
  const submit = screen.getByRole("button", { name: /Анализировать PRD/ });
  expect(submit).toBeEnabled();

  fireEvent.click(submit);
  await waitFor(() => {
    expect(location()).toBe("/analyzing");
  });
  unmount();
});
});
