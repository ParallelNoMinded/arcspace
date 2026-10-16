import { describe, expect, it, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { CHAPTERS, chapterBySlug } from "./chapters";
import { renderGuide, slugify } from "./markdown";
import { GuidePage } from "./GuidePage";

describe("guide content", () => {
  it("has unique slugs and a title in every chapter; plans live only in the backlog", () => {
    expect(new Set(CHAPTERS.map((c) => c.slug)).size).toBe(CHAPTERS.length);
    for (const c of CHAPTERS) {
      const { title, headings } = renderGuide(c.md);
      expect(title, c.slug).not.toBe("");
      expect(headings.map((h) => h.text), c.slug).not.toContain("Как будет");
    }
    const backlog = renderGuide(chapterBySlug("backlog").md).headings.map((h) => h.text);
    expect(backlog).toContain("Входящие от пользователей");
    expect(chapterBySlug("roadmap").slug).toBe("backlog");
  });

  it("renders headings with anchors", () => {
    const { html, headings } = renderGuide("# Заголовок\n\n## Как сейчас\n\nтекст\n\n### Детали\n\n## Как сейчас\n");
    expect(headings.map((h) => h.id)).toEqual(["как-сейчас", "детали", "как-сейчас-1"]);
    expect(html).toContain('<h2 id="как-сейчас">');
    expect(slugify("Архитектура → Схемы")).toBe("архитектура-схемы");
  });
});

describe("GuidePage", () => {
  const renderAt = (path: string) =>
    render(
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/guide" element={<GuidePage />} />
          <Route path="/guide/:slug" element={<GuidePage />} />
        </Routes>
      </MemoryRouter>,
    );

  it("opens the first chapter, navigates via the sidebar and shows the page outline", () => {
    renderAt("/guide");
    expect(screen.getByRole("heading", { level: 1, name: "Что такое ArcSpace" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Архитектура → Схемы" }));
    expect(screen.getByRole("heading", { level: 1, name: "Архитектура → Схемы" })).toBeTruthy();
    const outline = screen.getByRole("complementary", { name: "На этой странице" });
    expect(outline.textContent).toContain("Одна модель — все схемы");
  });

  it("searches across chapters", () => {
    renderAt("/guide/overview");
    fireEvent.change(screen.getByLabelText("Поиск по руководству"), { target: { value: "repowise" } });
    const results = screen.getByRole("listbox", { name: "Результаты поиска" });
    expect(results.textContent).toContain("Сверка дизайна с кодом");
    fireEvent.click(screen.getAllByRole("option")[0]);
    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("«Пройти обучение» открывает тур", () => {
    const open = vi.fn();
    window.addEventListener("arcspace:open-onboarding", open);
    renderAt("/guide/onboarding");
    expect(screen.getByRole("heading", { level: 1, name: "Первый вход и обучение" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Пройти обучение/ }));
    expect(open).toHaveBeenCalledTimes(1);
    window.removeEventListener("arcspace:open-onboarding", open);
  });
});
