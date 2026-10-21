import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import type { Alert, LLMCall, LLMStat } from "./api";

const alerts: Alert[] = [
  { id: 1, key: "drift:p1:critical", ruleId: "drift", severity: "critical", title: "«Skillbox»: 2 критичных расхождений", link: "project:p1:control",
    status: "firing", firedAt: "2026-10-13T08:00:00Z", lastSeenAt: "2026-10-13T08:10:00Z" },
  { id: 2, key: "llm_latency:glm-5", ruleId: "llm_latency", severity: "medium", title: "Модель glm-5 отвечает медленно", link: "monitoring:llm",
    status: "firing", firedAt: "2026-10-13T08:00:00Z", lastSeenAt: "2026-10-13T08:10:00Z", ackBy: "lead@x" },
];

const api = vi.hoisted(() => ({ alerts: vi.fn(), ack: vi.fn(), llmCalls: vi.fn(), llmStats: vi.fn(), llmSpend: vi.fn(), prices: vi.fn(), setPrice: vi.fn(), resetPrice: vi.fn() }));
vi.mock("./api", async (orig) => ({ ...(await orig<typeof import("./api")>()), monitoringApi: api }));

import { AlertsBell } from "./AlertsBell";
import { LlmCallsPanel } from "./LlmCallsPanel";
import { ModelPricesPanel } from "./ModelPricesPanel";

beforeEach(() => {
  Object.values(api).forEach((f) => f.mockReset());
  api.alerts.mockResolvedValue(alerts);
  api.ack.mockResolvedValue({ ok: true });
});

describe("AlertsBell", () => {
  it("counts unacknowledged alerts, acks and opens links", async () => {
    const onOpen = vi.fn();
    render(<AlertsBell onOpen={onOpen} onShowAll={() => undefined} />);
    const bell = await screen.findByLabelText("Алерты: 1 новых");
    fireEvent.click(bell);
    expect(screen.getByText("подтвердил lead@x")).toBeTruthy();
    fireEvent.click(screen.getByText("подтвердить"));
    await waitFor(() => expect(api.ack).toHaveBeenCalledWith(1));
    fireEvent.click(screen.getAllByText("открыть")[0]);
    expect(onOpen).toHaveBeenCalledWith("project:p1:control");
  });
});

describe("LlmCallsPanel", () => {
  it("shows stats and the call log with prompt version", async () => {
    const stats: LLMStat[] = [{ model: "glm-5", purpose: "arch_model", calls: 10, errors: 4, avgMs: 20000, p95Ms: 90000, tokens: 12000, costUsd: 1.5 }];
    const calls: LLMCall[] = [{ at: "2026-10-13T08:00:00Z", provider: "p", model: "glm-5", purpose: "arch_model", promptVersion: "core-v2",
      outcome: "error", error: "upstream 500", durationMs: 1200, promptTokens: 10, completionTokens: 0, costUsd: 0, user: "arch@x", projectId: "p1" }];
    api.llmStats.mockResolvedValue(stats);
    api.llmCalls.mockResolvedValue(calls);
    api.llmSpend.mockResolvedValue([{ key: "p1", calls: 7, tokens: 9000, costUsd: 1.2, zeroCost: 0 }, { key: "", calls: 3, tokens: 3000, costUsd: 0.3, zeroCost: 2 }]);
    render(<LlmCallsPanel phoenixUrl="http://phoenix" />);
    expect(await screen.findByText("core-v2")).toBeTruthy();
    expect(screen.getByText("upstream 500")).toBeTruthy();
    expect(screen.getByText("вызовов 10 · ошибок 4 · $1.50")).toBeTruthy();
    fireEvent.click(screen.getByLabelText("только ошибки"));
    await waitFor(() => expect(api.llmCalls).toHaveBeenLastCalledWith({ hours: 24, outcome: "error", limit: 200 }));
  });

  it("shows spend by project and switches the dimension", async () => {
    api.llmStats.mockResolvedValue([]);
    api.llmCalls.mockResolvedValue([]);
    api.llmSpend.mockResolvedValue([{ key: "p1", calls: 7, tokens: 9000, costUsd: 1.2, zeroCost: 0 }, { key: "", calls: 3, tokens: 3000, costUsd: 0.3, zeroCost: 2 }]);
    render(<LlmCallsPanel />);
    expect(await screen.findByText("p1")).toBeTruthy();
    expect(screen.getByText("без атрибуции")).toBeTruthy();
    expect(api.llmSpend).toHaveBeenLastCalledWith("project", 24);
    fireEvent.click(screen.getByText("пользователям"));
    await waitFor(() => expect(api.llmSpend).toHaveBeenLastCalledWith("user", 24));
  });
});

describe("ModelPricesPanel", () => {
  it("prices an unpriced model and resets an admin price", async () => {
    api.prices.mockResolvedValue({
      prices: [
        { model: "openai/gpt-4o", promptUsdPerM: 2.5, completionUsdPerM: 10, source: "default" },
        { model: "acme/m", promptUsdPerM: 1, completionUsdPerM: 2, source: "admin", updatedBy: "a@x" },
      ],
      unpriced: [{ model: "glm-5", calls: 12, tokens: 34000 }],
    });
    api.setPrice.mockResolvedValue({});
    api.resetPrice.mockResolvedValue({});
    render(<ModelPricesPanel />);
    fireEvent.click(await screen.findByText("задать цену"));
    expect((screen.getByLabelText("Модель") as HTMLInputElement).value).toBe("glm-5");
    fireEvent.change(screen.getByLabelText("Цена входа"), { target: { value: "0,6" } });
    fireEvent.click(screen.getByText("Сохранить"));
    expect(await screen.findByText(/обе цены/)).toBeTruthy();
    expect(api.setPrice).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText("Цена выхода"), { target: { value: "2.2" } });
    fireEvent.click(screen.getByText("Сохранить"));
    await waitFor(() => expect(api.setPrice).toHaveBeenCalledWith("glm-5", 0.6, 2.2));
    expect(screen.getAllByText("сбросить")).toHaveLength(1);
    fireEvent.click(screen.getByText("сбросить"));
    await waitFor(() => expect(api.resetPrice).toHaveBeenCalledWith("acme/m"));
  });
});
