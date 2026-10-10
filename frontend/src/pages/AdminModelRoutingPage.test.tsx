import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AdminModelRoutingPage } from "./AdminModelRoutingPage";

afterEach(() => { cleanup(); vi.restoreAllMocks(); });

const keys = [
  { owner: "", provider: "openrouter", keyModel: "openrouter/free", last4: "18d6", shared: false, baseUrl: "https://openrouter.ai/api/v1", available: true },
  { owner: "", provider: "claude-haiku", keyModel: "claude-haiku-5-5", last4: "-WPR", shared: true, baseUrl: "https://api.anthropic.com/v1", available: true },
  { owner: "", provider: "ghost", keyModel: "x", last4: "0000", shared: false, available: false },
];
const groups = (hermes?: object) => [
  { id: "diagrams", title: "Генерация схем", description: "C1–C4…", ready: false },
  { id: "hermes", title: "Hermes", description: "WBS агентом", ready: !!hermes, keyHint: hermes ? "…-WPR" : undefined, route: hermes },
];

describe("Модели для задач", () => {
  it("выбор ключа и модели, проверка, сохранение и сброс", async () => {
    const calls: { url: string; method: string; body?: string }[] = [];
    let saved: object | undefined;
    global.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      const method = init?.method ?? "GET";
      calls.push({ url, method, body: init?.body as string | undefined });
      const reply = (v: unknown) => ({ ok: true, status: 200, json: async () => v }) as Response;
      if (url.startsWith("/api/admin/model-routing/models")) return reply({ models: ["claude-haiku-5-5", "claude-sonnet-5-5"] });
      if (url === "/api/admin/model-routing/hermes/test") return reply({ ok: true, model: "claude-haiku-5-5", latencyMs: 820, reply: "Готов" });
      if (url === "/api/admin/model-routing/hermes" && method === "PUT") {
        saved = { ...JSON.parse(init!.body as string), updatedBy: "a@b.c" };
        return reply({ groups: groups(saved), keys });
      }
      if (url === "/api/admin/model-routing/hermes" && method === "DELETE") { saved = undefined; return reply({ groups: groups(), keys }); }
      return reply({ groups: groups(saved), keys });
    }) as typeof fetch;
    vi.spyOn(window, "confirm").mockReturnValue(true);

    render(<AdminModelRoutingPage onBack={() => {}} />);
    const card = await screen.findByTestId("route-hermes");
    expect(within(card).getByTestId("route-current").textContent).toBe("По умолчанию");

    fireEvent.click(within(card).getByRole("button", { name: "Изменить" }));
    const keySel = within(card).getByLabelText("Ключ: Hermes") as HTMLSelectElement;
    const ghost = Array.from(keySel.options).find((o) => o.textContent?.startsWith("ghost"));
    expect(ghost?.disabled).toBe(true);
    fireEvent.change(keySel, { target: { value: "|claude-haiku|claude-haiku-5-5" } });
    await waitFor(() => expect(within(card).getByText(/доступно 2/)).toBeTruthy());
    expect(calls.find((c) => c.url.startsWith("/api/admin/model-routing/models"))?.url).toContain("provider=claude-haiku");
    const modelInput = within(card).getByLabelText("Модель: Hermes") as HTMLInputElement;
    expect(modelInput.value).toBe("claude-haiku-5-5");

    await act(async () => { fireEvent.click(within(card).getByRole("button", { name: /Проверить/ })); });
    expect(within(card).getByTestId("route-test").textContent).toContain("«Готов»");
    expect(JSON.parse(calls.find((c) => c.url.endsWith("/hermes/test"))!.body!)).toEqual({ owner: "", provider: "claude-haiku", keyModel: "claude-haiku-5-5", model: "claude-haiku-5-5" });

    await act(async () => { fireEvent.click(within(card).getByRole("button", { name: /Сохранить/ })); });
    const current = await within(screen.getByTestId("route-hermes")).findByTestId("route-current");
    expect(current.textContent).toContain("claude-haiku-5-5");
    expect(current.textContent).toContain("claude-haiku · глобальный ••••-WPR");
    expect(current.textContent).toContain("работает");

    fireEvent.click(within(screen.getByTestId("route-hermes")).getByRole("button", { name: "Изменить" }));
    await act(async () => { fireEvent.click(within(screen.getByTestId("route-hermes")).getByRole("button", { name: /По умолчанию/ })); });
    expect(calls.some((c) => c.method === "DELETE" && c.url.endsWith("/hermes"))).toBe(true);
    await waitFor(() => expect(within(screen.getByTestId("route-hermes")).getByTestId("route-current").textContent).toBe("По умолчанию"));
  });
});
