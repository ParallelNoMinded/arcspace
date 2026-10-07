import { describe, expect, it } from "vitest";
import { fitBreakdown, normHours, searchNorms, snapNormScale, suggestNorms } from "./norm-link";

const api = {
  id: "API-01", title: "REST API ресурса", category: "Backend", baseHours: 16, vibecodingHours: 2, scaleDescription: "",
  scalingCoefficients: [{ multiplier: 0.5, description: "", sortOrder: 1 }, { multiplier: 1.5, description: "", sortOrder: 2 }, { multiplier: 2, description: "", sortOrder: 3 }],
};
const ui = { id: "UI-01", title: "Экран списка", category: "Frontend", baseHours: 8, vibecodingHours: 0, scaleDescription: "", scalingCoefficients: [] };
const sync = { id: "INT-07", title: "Интеграция с 1С: синхронизация справочников", category: "Integration", baseHours: 20, vibecodingHours: 2.5, scaleDescription: "до 5 справочников", scalingCoefficients: [] };

describe("norm-link — те же правила, что у бэкенда (wbs_estimates.go)", () => {
  it("snapNormScale совпадает с TestSnapNormScale", () => {
    expect(snapNormScale(1.4, api)).toBe(1.5);
    expect(snapNormScale(1.1, api)).toBe(1);
    expect(snapNormScale(7, api)).toBe(2);
    expect(snapNormScale(0, api)).toBe(1);
    expect(snapNormScale(1.33, ui)).toBe(1.35);
    expect(snapNormScale(10, ui)).toBe(4);
    expect(snapNormScale(0.1, ui)).toBe(0.25);
  });

  it("normHours: полная = base × k, AI = vibecoding × k (иначе base × 0.125)", () => {
    expect(normHours(api, 1.5)).toEqual({ full: 24, ai: 3 });
    expect(normHours(ui, 1)).toEqual({ full: 8, ai: 1 });
  });

  it("fitBreakdown приводит разбивку к новым часам с сохранением пропорций", () => {
    const fitted = fitBreakdown({ breakdown: [{ work: "A", hours: 3 }, { work: "B", hours: 6 }, { work: "C", hours: 3 }] }, 20)!;
    const sum = fitted.breakdown!.reduce((a, it) => a + it.hours, 0);
    expect(sum).toBe(20);
    expect(fitted.breakdownAdjusted).toBe(true);
    expect(fitted.breakdown![1].hours).toBeGreaterThan(fitted.breakdown![0].hours);
    // Уже сходящаяся — без изменений.
    expect(fitBreakdown({ breakdown: [{ work: "A", hours: 4 }] }, 4)).toEqual({ breakdown: [{ work: "A", hours: 4 }] });
    expect(fitBreakdown(null, 5)).toBeNull();
  });

  it("suggestNorms находит норматив по смыслу задачи, searchNorms — по id/названию/категории", () => {
    const s = suggestNorms("Синхронизация справочников с 1С через OData", [api, ui, sync]);
    expect(s[0].norm.id).toBe("INT-07");
    expect(suggestNorms("", [api])).toEqual([]);
    expect(searchNorms("api-0", [api, ui, sync]).map((n) => n.id)).toEqual(["API-01"]);
    expect(searchNorms("frontend", [api, ui, sync]).map((n) => n.id)).toEqual(["UI-01"]);
    expect(searchNorms("", [api, ui]).length).toBe(2);
  });
});
