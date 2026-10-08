import { afterEach, describe, expect, it } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { PrdView, looksLikeMarkdown, renderPrdMarkdown } from "./PrdView";

afterEach(() => { cleanup(); localStorage.clear(); });

const PRD = `# Портал заявок

Сервис для **менеджеров**. Подробнее: [вики](https://wiki.example/prd).

## Фаза 1 — MVP

| Эпик | Истории |
|------|---------|
| Заявки | 3 |

- [x] создание заявки
- [ ] выгрузка в 1С

## Фаза 2 — Пилот

\`\`\`json
{ "sla": "4h" }
\`\`\`

<script>alert(1)</script><img src=x onerror="alert(2)">
`;

describe("renderPrdMarkdown", () => {
  it("рендерит GFM, собирает оглавление и вычищает опасный HTML", () => {
    const { html, toc } = renderPrdMarkdown(PRD);
    expect(toc.map((t) => [t.level, t.text])).toEqual([[1, "Портал заявок"], [2, "Фаза 1 — MVP"], [2, "Фаза 2 — Пилот"]]);
    expect(html).toContain(`id="${toc[1].id}"`);
    expect(html).toContain("<table>");
    expect(html).toContain("<strong>менеджеров</strong>");
    expect(html).toMatch(/<a [^>]*target="_blank"[^>]*rel="noopener noreferrer"|<a [^>]*rel="noopener noreferrer"[^>]*target="_blank"/);
    expect(html).not.toMatch(/<script|onerror|alert\(1\)/);
  });

  it("одинаковые заголовки получают разные якоря", () => {
    const { toc } = renderPrdMarkdown("## Итог\n\n## Итог\n");
    expect(new Set(toc.map((t) => t.id)).size).toBe(2);
  });

  it("распознаёт markdown", () => {
    expect(looksLikeMarkdown(PRD)).toBe(true);
    expect(looksLikeMarkdown("Сервис заявок: пользователь создаёт заявку.")).toBe(false);
  });
});

describe("PrdView", () => {
  it("показывает документ, источник и оглавление; «Текст» — исходник как есть", () => {
    render(<PrdView requirements={PRD} source={{ fileName: "prd-portal.md", uploadedAt: "2026-10-08T10:00:00Z" }} projectName="Портал" />);
    expect(screen.getByRole("heading", { level: 1, name: "Портал заявок" })).toBeTruthy();
    expect(screen.getByText("prd-portal.md")).toBeTruthy();
    expect(screen.getByRole("navigation", { name: "Содержание PRD" }).textContent).toContain("Фаза 2 — Пилот");

    fireEvent.click(screen.getByRole("radio", { name: "Текст" }));
    const pre = screen.getByLabelText("Исходный текст PRD");
    expect(pre.textContent).toBe(PRD);
    expect(screen.queryByRole("heading", { level: 1 })).toBeNull();
    // Режим запоминается.
    cleanup();
    render(<PrdView requirements={PRD} />);
    expect(screen.getByLabelText("Исходный текст PRD")).toBeTruthy();
  });

  it("пустой PRD — понятное сообщение", () => {
    render(<PrdView requirements="  " />);
    expect(screen.getByText("Для этого проекта PRD не сохранён.")).toBeTruthy();
  });
});
