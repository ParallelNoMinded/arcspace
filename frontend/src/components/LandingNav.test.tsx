import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, within, cleanup } from "@testing-library/react";
import { useAuth } from "../hooks/useAuth";
import { LandingNav } from "./LandingNav";

vi.mock("../hooks/useAuth", () => ({
  useAuth: vi.fn(),
}));

vi.mock("../pages/DashboardPage", () => ({
  C4_TABS: [
    { id: "c1", label: "C1", description: "d1" },
    { id: "c2", label: "C2", description: "d2" },
  ],
}));

const mockedAuth = vi.mocked(useAuth);

function renderNav() {
  return render(
    <LandingNav
      onNavigateSection={() => {}}
      onOpenAccess={() => {}}
      onOpenPrd={() => {}}
      onOpenFriction={() => {}}
      onGoToProjects={() => {}}
      onOpenModelPresets={() => {}}
    />
  );
}

const openMenu = async (label: string) => {
  fireEvent.click(screen.getByRole("button", { name: label }));
  return screen.findByRole("menu");
};

describe("LandingNav для админа", () => {
  beforeEach(() => {
    mockedAuth.mockReturnValue({ auth: { email: "a@x.y", role: "admin" }, isAdmin: true, loading: false });
  });

  it("все дропдауны открываются со всеми пунктами", async () => {
    renderNav();
    const cases: [string, string[]][] = [
      ["Архитектура", ["C1", "C2"]],
      ["Расчет", ["WBS", "Риски", "Friction", "Нормативы", "GPU калькулятор"]],
      ["Чат", ["Чат", "Skills", "MCP", "Мои модели"]],
      ["Проекты", ["Список проектов", "Калибровка Hermes", "PRD", "Консистентность"]],
      ["Мониторинг", ["Дашборды", "AI Jobs"]],
      ["Администрирование", ["Доступы", "Подбор модели"]],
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
  });
});

describe("LandingNav для разработчика (ADR-044)", () => {
  beforeEach(() => {
    mockedAuth.mockReturnValue({ auth: { email: "d@x.y", role: "developer" }, isAdmin: false, loading: false });
  });

  it("рабочие пункты открыты, Мониторинг и Администрирование скрыты", async () => {
    renderNav();
    const cases: [string, string[]][] = [
      ["Архитектура", ["C1", "C2"]],
      ["Расчет", ["WBS", "Риски", "Friction", "Нормативы", "GPU калькулятор"]],
      ["Чат", ["Чат", "Skills", "MCP", "Мои модели"]],
      ["Проекты", ["Список проектов", "Калибровка Hermes", "PRD", "Консистентность"]],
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
  });
});
