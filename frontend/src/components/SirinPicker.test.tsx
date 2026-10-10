import type React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { Landing } from "./Landing";
import { ThemeProvider } from "../context/ThemeContext";

vi.mock("../hooks/useParticleAnimation", () => ({ useParticleAnimation: () => ({ rings: [], stars: [], phase: 0, forwardCount: 0, reverseCount: 0, innerCount: 0, speedMultiplier: 1 }) }));
vi.mock("../context/ThemeContext", () => ({
  ThemeProvider: ({ children }: { children: React.ReactNode }) => children,
  useTheme: () => ({ theme: "dark", toggleTheme: () => {} }),
}));

afterEach(() => { cleanup(); vi.restoreAllMocks(); });

const doc = {
  documentId: "d1", title: "PRD: Портал заявок", url: "https://saleswiki.example/doc/portal-d1", revision: 3,
  updatedAt: "2026-10-10T12:00:00Z", syncedAt: "2026-10-10T12:05:00Z", chars: 1200,
};

describe("Из Сирин", () => {
  it("обновить список, выбрать PRD — текст, название проекта и источник с ревизией", async () => {
    let synced = false;
    const calls: string[] = [];
    global.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      calls.push(`${init?.method ?? "GET"} ${url}`);
      const reply = (v: unknown) => ({ ok: true, status: 200, json: async () => v }) as Response;
      if (url === "/api/sirin") return reply({ enabled: true, url: "https://saleswiki.example", since: "2026-10-09", lastSync: synced ? "2026-10-10T12:05:00Z" : null });
      if (url === "/api/sirin/documents") return reply({ since: "2026-10-09", documents: synced ? [doc] : [] });
      if (url === "/api/sirin/sync") { synced = true; return reply({ since: "2026-10-09", created: 1, updated: 0, unchanged: 0 }); }
      if (url === "/api/sirin/documents/d1") {
        return reply({ document: { ...doc, text: "# Портал заявок\n\nТребования…" }, projectTitle: "Портал заявок",
          source: { system: "sirin", documentId: "d1", title: doc.title, url: doc.url, revision: 3, revisionId: "rev-3", uploadedAt: "2026-10-10T12:06:00Z" } });
      }
      return reply({});
    }) as typeof fetch;

    const onRequirementsChange = vi.fn();
    const onPrdSourceChange = vi.fn();
    const onProjectNameChange = vi.fn();
    const onFileNameChange = vi.fn();
    render(
      <ThemeProvider>
        <Landing requirementsInput="" onRequirementsChange={onRequirementsChange} onAnalyze={() => {}}
          onPrdSourceChange={onPrdSourceChange} onProjectNameChange={onProjectNameChange} onFileNameChange={onFileNameChange}
          onNavigateSection={() => {}} onOpenFriction={() => {}} onGoToProjects={() => {}} />
      </ThemeProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Поехали!" }));
    fireEvent.click(screen.getByRole("button", { name: /Загрузите PRD/ }));
    fireEvent.click(screen.getByRole("button", { name: /Из Сирин/ }));
    const picker = await screen.findByTestId("sirin-picker");
    await waitFor(() => expect(picker.textContent).toContain("нажмите «Обновить»"));
    expect(picker.textContent).toContain("9 октября 2026");

    await act(async () => { fireEvent.click(within(picker).getByRole("button", { name: /Обновить/ })); });
    expect(calls).toContain("POST /api/sirin/sync");
    expect(await within(picker).findByText("Добавлено: 1, обновлено: 0")).toBeTruthy();
    expect(within(picker).getByText(/ревизия 3/).textContent).toMatch(/1\s200 симв\./);

    fireEvent.change(within(picker).getByLabelText("Поиск PRD"), { target: { value: "склад" } });
    expect(within(picker).getByText("Ничего не найдено.")).toBeTruthy();
    fireEvent.change(within(picker).getByLabelText("Поиск PRD"), { target: { value: "портал" } });

    await act(async () => { fireEvent.click(within(picker).getByRole("button", { name: /PRD: Портал заявок/ })); });
    await waitFor(() => expect(screen.queryByTestId("sirin-picker")).toBeNull());
    expect(onRequirementsChange).toHaveBeenCalledWith("# Портал заявок\n\nТребования…");
    expect(onPrdSourceChange).toHaveBeenCalledWith(expect.objectContaining({ system: "sirin", documentId: "d1", revision: 3, revisionId: "rev-3" }));
    expect(onProjectNameChange).toHaveBeenCalledWith("Портал заявок");
    expect(onFileNameChange).toHaveBeenCalledWith(null);
    expect(screen.getByText("Сирин: PRD: Портал заявок · ревизия 3")).toBeTruthy();

    // Убрать PRD — сбрасывается и источник.
    fireEvent.click(screen.getByRole("button", { name: "Убрать PRD" }));
    expect(onPrdSourceChange).toHaveBeenLastCalledWith(null);
  });
});
