import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, within, cleanup } from "@testing-library/react";
import { useAuth } from "../hooks/useAuth";
import { LandingNav } from "./LandingNav";

vi.mock("../hooks/useAuth", () => ({
  useAuth: vi.fn(),
}));

const mockedAuth = vi.mocked(useAuth);

function renderNav() {
  return render(
    <LandingNav
      onNavigateSection={() => {}}
      onOpenAccess={() => {}}
      onOpenFriction={() => {}}
      onGoToProjects={() => {}}
      onOpenModelPresets={() => {}}
      onOpenFeedbackAdmin={() => {}}
    />
  );
}

const openMenu = async (label: string) => {
  fireEvent.click(screen.getByRole("button", { name: label }));
  return screen.findByRole("menu");
};

// На странице загрузки PRD проекта ещё нет: пунктов, привязанных к проекту
// (схемы, WBS, риски, PRD, консистентность), в меню быть не должно.
function expectNoProjectItems() {
  expect(screen.queryByRole("button", { name: "Архитектура" })).toBeNull();
  for (const [menuLabel, items] of [["Расчет", ["WBS", "Риски"]], ["Проекты", ["PRD", "Консистентность"]]] as const) {
    fireEvent.click(screen.getByRole("button", { name: menuLabel }));
    const menu = screen.getByRole("menu");
    for (const item of items) expect(within(menu).queryByRole("menuitem", { name: item })).toBeNull();
    fireEvent.keyDown(document, { key: "Escape" });
    cleanup();
    renderNav();
  }
}

describe("LandingNav для админа", () => {
  beforeEach(() => {
    mockedAuth.mockReturnValue({ auth: { email: "a@x.y", role: "admin" }, isAdmin: true, loading: false });
  });

  it("все дропдауны открываются со всеми пунктами", async () => {
    renderNav();
    const cases: [string, string[]][] = [
      ["Расчет", ["Friction", "Нормативы", "GPU калькулятор"]],
      ["Чат", ["Чат", "Skills", "MCP", "Мои модели"]],
      ["Проекты", ["Список проектов", "Калибровка Hermes"]],
      ["Мониторинг", ["Дашборды", "AI Jobs"]],
      ["Администрирование", ["Доступы", "Подбор модели", "Бэклог обращений"]],
    ];
    for (const [menuLabel, items] of cases) {
      const menu = await openMenu(menuLabel);
      for (const item of items) {
        expect(within(menu).getByRole("menuitem", { name: item })).toBeTruthy();
      }
      fireEvent.keyDown(document, { key: "Escape" });
      cleanup();
      renderNav();
    }
    expectNoProjectItems();
  });
});

describe("LandingNav для разработчика (ADR-044)", () => {
  beforeEach(() => {
    mockedAuth.mockReturnValue({ auth: { email: "d@x.y", role: "developer" }, isAdmin: false, loading: false });
  });

  it("рабочие пункты открыты, Мониторинг и Администрирование скрыты", async () => {
    renderNav();
    const cases: [string, string[]][] = [
      ["Расчет", ["Friction", "Нормативы", "GPU калькулятор"]],
      ["Чат", ["Чат", "Skills", "MCP", "Мои модели"]],
      ["Проекты", ["Список проектов", "Калибровка Hermes"]],
    ];
    for (const [menuLabel, items] of cases) {
      const menu = await openMenu(menuLabel);
      for (const item of items) {
        expect(within(menu).getByRole("menuitem", { name: item })).toBeTruthy();
      }
      fireEvent.keyDown(document, { key: "Escape" });
      cleanup();
      renderNav();
    }
    expect(screen.queryByRole("button", { name: "Мониторинг" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Администрирование" })).toBeNull();
    expectNoProjectItems();
  });
});
