import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";

vi.mock("../../services/api", () => ({
  getProject: vi.fn(async () => ({
    result: {
      wbsGeneration: {
        source: "hermes", model: "anthropic/claude-sonnet-5.5", submittedAt: "2026-10-09T10:00:00Z", guideVersion: 4,
        usage: { input_tokens: 1_150_000, output_tokens: 60_000, total_tokens: 1_210_000, cache_read_tokens: 900_000 },
        consistency: { score: 92, verdict: "pass", otherFindings: 1, wbsFindings: [{ message: "Таблица ERD не упомянута в задачах WBS", location: "erd: audit_logs" }] },
      },
    },
  })),
}));

afterEach(cleanup);

describe("HermesGenerationNote", () => {
  it("модель, версия руководства и токены", async () => {
    const { HermesGenerationNote } = await import("./HermesGenerationNote");
    render(<HermesGenerationNote projectId="p1" refreshKey={0} />);
    const usage = await screen.findByTestId("hermes-usage");
    expect(usage.textContent).toBe("1,2 млн токенов");
    expect(usage.getAttribute("title")).toBe("Токены Hermes: вход 1,2 млн (из кэша 900 тыс.), выход 60 тыс.");
    const note = screen.getByTestId("hermes-generation").textContent ?? "";
    expect(note).toContain("claude-sonnet-5.5");
    expect(note).toContain("руководство v4");
    const cons = screen.getByTestId("hermes-consistency");
    expect(cons.textContent).toBe("консистентность 92");
    expect(cons.getAttribute("title")).toContain("• Таблица ERD не упомянута в задачах WBS — erd: audit_logs");
    expect(cons.getAttribute("title")).toContain("Замечаний к схемам и спеке: 1");
  });
});
