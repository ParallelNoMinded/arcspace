import { describe, expect, it } from "vitest";
import { formatTokens, usageDetails, usageLabel } from "./hermesUsage";

describe("hermesUsage", () => {
  it("форматирует токены", () => {
    expect(formatTokens(950)).toBe("950");
    expect(formatTokens(12_340)).toBe("12,3 тыс.");
    expect(formatTokens(1_234_567)).toBe("1,2 млн");
  });

  it("подпись и подробности", () => {
    const u = { input_tokens: 1_150_000, output_tokens: 60_000, total_tokens: 1_210_000, cache_read_tokens: 900_000 };
    expect(usageLabel(u)).toBe("1,2 млн токенов");
    expect(usageDetails(u)).toBe("Токены Hermes: вход 1,2 млн (из кэша 900 тыс.), выход 60 тыс.");
    expect(usageLabel({ input_tokens: 1000, output_tokens: 500 })).toBe("1,5 тыс. токенов");
    expect(usageLabel(undefined)).toBe("");
    expect(usageLabel({})).toBe("");
  });
});
