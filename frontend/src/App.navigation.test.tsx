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
  fireEvent.click(screen.getByRole("button", { name: "Поехали!" }));
  // Лендинг виден по характерному плейсхолдеру
  await screen.findByPlaceholderText(/Вставьте PRD/, {}, { timeout: 5000 });
  unmount();
});
});
