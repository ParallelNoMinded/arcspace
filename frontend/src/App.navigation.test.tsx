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

// Название и архитектор обязательны для запуска анализа.
function fillRequired(name = "CRM для риелторов") {
  fireEvent.change(screen.getByPlaceholderText(/Название проекта/), { target: { value: name } });
  fireEvent.change(screen.getByPlaceholderText(/Имя архитектора/), { target: { value: "Андрей" } });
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

it("Назад in the workspace returns to the previously opened section", async () => {
  const { unmount } = renderAt("/workspace");
  await screen.findByText("Архитектура", {}, { timeout: 8000 });

  fireEvent.click(screen.getByText("Расчет"));
  fireEvent.click(await screen.findByText("Нормативы"));
  await screen.findByPlaceholderText(/Поиск по ID/, {}, { timeout: 5000 });
  fireEvent.click(screen.getAllByText("Чат")[0]);
  fireEvent.click(await screen.findByText("Skills"));
  await waitFor(() => expect(screen.queryByPlaceholderText(/Поиск по ID/)).toBeNull());
  const back = await screen.findByRole("button", { name: /Назад/ });
  fireEvent.click(back);
  // Skills -> Нормативы (предыдущий раздел), не жёстко заданный «Чат».
  await screen.findByPlaceholderText(/Поиск по ID/, {}, { timeout: 5000 });
  expect(location()).toBe("/workspace");
  unmount();
});

it("analyze PRD with text goes to model tiles", async () => {
  const { unmount } = renderAt("/");
  fireEvent.click(screen.getByRole("button", { name: "СТАРТ" }));
  const area = await screen.findByPlaceholderText(/Вставьте PRD/, {}, { timeout: 5000 });
  fireEvent.change(area, { target: { value: "# Presale: CRM для риелторов" } });
  fillRequired();

  // Кнопка активна всегда — красного круга запрета нет.
  const submit = screen.getByRole("button", { name: /Анализировать PRD/ });
  expect(submit).toBeEnabled();

  fireEvent.click(submit);
  // Переход на страницу выбора модели (4 плашки).
  await waitFor(() => {
    expect(location()).toBe("/model-presets");
  });
  await screen.findByText("Для RnD / POC", {}, { timeout: 5000 });
  await screen.findByText("Для MVP", {}, { timeout: 5000 });
  await screen.findByText("Для Production", {}, { timeout: 5000 });
  await screen.findByText("Мои модели", {}, { timeout: 5000 });
  unmount();
});

it("empty PRD shows notice modal instead of navigation", async () => {
  const { unmount } = renderAt("/");
  fireEvent.click(screen.getByRole("button", { name: "СТАРТ" }));
  await screen.findByPlaceholderText(/Вставьте PRD/, {}, { timeout: 5000 });

  // Пустое поле — кнопка активна, но показывает окно-подсказку.
  const submit = screen.getByRole("button", { name: /Анализировать PRD/ });
  expect(submit).toBeEnabled();

  fireEvent.click(submit);
  await screen.findByText("Загрузите PRD или вставьте текст", {}, { timeout: 5000 });
  expect(location()).toBe("/");
  unmount();
});

it("missing project name and architect are highlighted, no navigation", async () => {
  const { unmount } = renderAt("/");
  fireEvent.click(screen.getByRole("button", { name: "СТАРТ" }));
  const area = await screen.findByPlaceholderText(/Вставьте PRD/, {}, { timeout: 5000 });
  fireEvent.change(area, { target: { value: "# Presale: CRM для риелторов" } });
  fireEvent.click(screen.getByRole("button", { name: /Анализировать PRD/ }));
  await screen.findByText("Укажите название проекта");
  screen.getByText("Укажите имя архитектора");
  expect(location()).toBe("/");
  unmount();
});

it("duplicate project name is rejected with a versioned suggestion", async () => {
  const { unmount } = renderAt("/");
  fireEvent.click(screen.getByRole("button", { name: "СТАРТ" }));
  const area = await screen.findByPlaceholderText(/Вставьте PRD/, {}, { timeout: 5000 });
  fireEvent.change(area, { target: { value: "# Presale: CRM для риелторов" } });
  fillRequired("test PROJECT");
  fireEvent.click(screen.getByRole("button", { name: /Анализировать PRD/ }));
  fireEvent.click(await screen.findByRole("button", { name: /Назвать «test PROJECT v2»/ }));
  expect(screen.getByPlaceholderText(/Название проекта/)).toHaveValue("test PROJECT v2");
  expect(location()).toBe("/");
  fireEvent.click(screen.getByRole("button", { name: /Анализировать PRD/ }));
  await waitFor(() => {
    expect(location()).toBe("/model-presets");
  });
  unmount();
});

it("preset tile is picked, Анализировать starts analysis", async () => {
  global.fetch = (async (url: unknown) => {
    const u = String(url);
    const body = (v: unknown) => {
      const s = JSON.stringify(v);
      return { ok: true, status: 200, json: async () => v, text: async () => s };
    };
    if (u.includes("/api/me")) return body({ email: "a@b.c", role: "admin" });
    if (u.includes("/api/analysis-presets")) {
      return body({ presets: [{ slot: "rnd", provider: "zen", model: "m" }] });
    }
    return body([]);
  }) as typeof fetch;

  const { unmount } = renderAt("/");
  fireEvent.click(screen.getByRole("button", { name: "СТАРТ" }));
  const area = await screen.findByPlaceholderText(/Вставьте PRD/, {}, { timeout: 5000 });
  fireEvent.change(area, { target: { value: "# Presale: CRM для риелторов" } });
  fillRequired();
  fireEvent.click(screen.getByRole("button", { name: /Анализировать PRD/ }));
  await waitFor(() => {
    expect(location()).toBe("/model-presets");
  });
  await screen.findByText("Для RnD / POC", {}, { timeout: 5000 });

  // Клик по плашке только выбирает её (галочка), анализ — кнопкой.
  fireEvent.click(screen.getByText("Для RnD / POC"));
  expect(location()).toBe("/model-presets");
  await screen.findByTestId("pick-mark");
  fireEvent.click(screen.getByRole("button", { name: /Анализировать/ }));
  // Навигация на /analyzing происходит синхронно до первого ответа стрима.
  await waitFor(() => {
    expect(location()).toBe("/analyzing");
  });
  unmount();
});
});
