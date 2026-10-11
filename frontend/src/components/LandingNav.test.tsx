import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent, within } from "@testing-library/react";
import { LandingNav } from "./LandingNav";

vi.mock("../hooks/useAuth", () => ({
  useAuth: () => ({ auth: { email: "admin@x.y", role: "admin" }, isAdmin: true, loading: false }),
}));

vi.mock("../pages/DashboardPage", () => ({
  C4_TABS: [
    { id: "c1", label: "C1", description: "d1" },
    { id: "c2", label: "C2", description: "d2" },
  ],
}));

// Полнота меню для админа: ни один пункт не должен потеряться
// (регрессия: пустые/обрезанные списки выглядят как «пропавшие элементы»).
describe("LandingNav для админа", () => {
  const openMenu = async (label: string) => {
    fireEvent.click(screen.getByRole("button", { name: label }));
    const menu = await screen.findByRole("menu");
    return menu;
  };

  it("все дропдауны открываются со всеми пунктами", async () => {
    render(
      <LandingNav
        onNavigateSection={() => {}}
        onOpenAccess={() => {}}
        onOpenPrd={() => {}}
        onOpenFriction={() => {}}
        onGoToProjects={() => {}}
      />
    );
    const cases: [string, string[]][] = [
      ["Архитектура", ["C1", "C2"]],
      ["Расчет", ["WBS", "Риски", "Friction", "Нормативы", "GPU калькулятор"]],
      ["Чат", ["Чат", "Skills", "MCP", "Providers"]],
      ["Проекты", ["Список проектов", "Калибровка Hermes", "PRD"]],
      ["Мониторинг", ["Дашборды", "AI Jobs", "Консистентность"]],
      ["Администрирование", ["Доступы", "Ключи пользователей", "Модели для задач"]],
    ];
    for (const [menuLabel, items] of cases) {
      const menu = await openMenu(menuLabel);
      for (const item of items) {
        expect(within(menu).getByRole("menuitem", { name: item })).toBeTruthy();
      }
      fireEvent.keyDown(document, { key: "Escape" });
    }
  });
});
