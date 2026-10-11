import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { HermesRuntimePanel } from "./AccountModal";

afterEach(() => { cleanup(); vi.restoreAllMocks(); });

const models = { claude: ["claude-sonnet-4-6", "claude-opus-4-8"], codex: ["gpt-5.6-terra", "gpt-5.5"] };
const disconnected = { available: true, connected: false, models };
const connected = (kind: string, model: string) => ({
  available: true, connected: true, models,
  runtime: { kind, model, profile: "u-1", connectedAt: "2026-10-10T09:00:00Z", updatedAt: "2026-10-10T09:00:00Z" },
});
const reply = (v: unknown, status = 200) => ({ ok: status < 300, status, json: async () => v }) as Response;

describe("Рантайм Hermes", () => {
  it("Claude: ссылка входа, код со страницы Anthropic, подключение, проверка и отключение", async () => {
    const calls: { url: string; method: string; body?: string }[] = [];
    let state: object = disconnected;
    global.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      const method = init?.method ?? "GET";
      calls.push({ url, method, body: init?.body as string | undefined });
      if (url.endsWith("/claude/start")) return reply({ authorizeUrl: "https://claude.ai/oauth/authorize?x=1" });
      if (url.endsWith("/claude/finish")) { state = connected("claude", JSON.parse(init!.body as string).model); return reply(state); }
      if (url.endsWith("/check")) return reply({ ok: true, seconds: "6.2", reply: "Готов", model: "claude-opus-4-8" });
      if (method === "DELETE") { state = disconnected; return reply(state); }
      return reply(state);
    }) as typeof fetch;
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    vi.spyOn(window, "confirm").mockReturnValue(true);

    render(<HermesRuntimePanel />);
    const claudeBtn = await screen.findByRole("button", { name: /Войти через Claude/ }, { timeout: 5000 });
    await act(async () => { fireEvent.click(claudeBtn); });
    expect(open).toHaveBeenCalledWith("https://claude.ai/oauth/authorize?x=1", "_blank", "noopener");
    const flow = screen.getByTestId("claude-flow");
    fireEvent.change(within(flow).getByLabelText("Модель при подключении"), { target: { value: "claude-opus-4-8" } });
    fireEvent.change(within(flow).getByLabelText("Код Anthropic"), { target: { value: " abc#state " } });
    await act(async () => { fireEvent.click(within(flow).getByRole("button", { name: /Подключить/ })); });
    expect(JSON.parse(calls.find((c) => c.url.endsWith("/claude/finish"))!.body!)).toEqual({ code: "abc#state", model: "claude-opus-4-8" });
    const card = await screen.findByTestId("runtime-connected");
    expect(card.textContent).toContain("Claude (подписка Pro/Max)");
    expect((within(card).getByLabelText("Модель Hermes") as HTMLSelectElement).value).toBe("claude-opus-4-8");

    await act(async () => { fireEvent.click(within(card).getByRole("button", { name: /Проверить/ })); });
    expect(screen.getByTestId("runtime-check").textContent).toBe("Hermes ответил за 6.2 с: «Готов»");
    await act(async () => { fireEvent.click(within(card).getByRole("button", { name: /Отключить/ })); });
    expect(calls.some((c) => c.method === "DELETE")).toBe(true);
    expect(await screen.findByRole("button", { name: /Войти через ChatGPT/ })).toBeTruthy();
  });

  it("ChatGPT: код устройства и опрос до подключения", async () => {
    let polls = 0;
    global.fetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith("/codex/start")) return reply({ userCode: "WXYZ-9876", verificationUrl: "https://auth.openai.com/codex/device", interval: 3 });
      if (url.endsWith("/codex/poll")) { polls++; return reply(polls < 2 ? { status: "pending" } : connected("codex", "gpt-5.6-terra")); }
      return reply(disconnected);
    }) as typeof fetch;

    render(<HermesRuntimePanel />);
    const codexBtn = await screen.findByRole("button", { name: /Войти через ChatGPT/ }, { timeout: 5000 });
    await act(async () => { fireEvent.click(codexBtn); });
    expect(screen.getByTestId("codex-code").textContent).toBe("WXYZ-9876");
    expect(screen.getByRole("link", { name: /auth.openai.com\/codex\/device/ })).toBeTruthy();
    await waitFor(() => expect(polls).toBe(1), { timeout: 5000 });
    expect(screen.queryByTestId("runtime-connected")).toBeNull();
    await waitFor(() => expect(screen.getByTestId("runtime-connected").textContent).toContain("ChatGPT / Codex"), { timeout: 5000 });
  }, 15000);

  it("рантаймы не настроены на сервере — кнопки неактивны", async () => {
    global.fetch = vi.fn(async () => reply({ ...disconnected, available: false, reason: "Hermes или том профилей не настроены на сервере" })) as typeof fetch;
    render(<HermesRuntimePanel />);
    expect(await screen.findByText(/не настроены на сервере/)).toBeTruthy();
    expect((screen.getByRole("button", { name: /Войти через Claude/ }) as HTMLButtonElement).disabled).toBe(true);
  });
});
