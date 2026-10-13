import { describe, expect, it, vi } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { StaleBanner } from "./StaleBanner";
import { refreshPlan, staleReason } from "./staleness";

describe("staleness", () => {
  it("plans the refresh in dependency order: model, API, Sequence", () => {
    expect(refreshPlan({ c2: ["passport"], er: ["passport"], api: ["model", "passport"], sequence: ["api"] }).map((s) => s.tab))
      .toEqual(["c2", "api", "sequence"]);
    expect(refreshPlan({ sequence: ["api"] }).map((s) => s.tab)).toEqual(["sequence"]);
    expect(staleReason(["model", "stories"])).toBe("модель архитектуры, истории WBS");
  });

  it("banner lists stale tabs and refreshes them one by one", async () => {
    const order: string[] = [];
    const onRegenerate = vi.fn(async (tab: string) => { order.push(tab); await Promise.resolve(); });
    const onDone = vi.fn();
    render(<StaleBanner stale={{ api: ["model"], sequence: ["api"] }} onRegenerate={onRegenerate} onDone={onDone} />);
    expect(screen.getByText(/API \(модель архитектуры\); Sequence \(контракт API\)/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Обновить устаревшие/ }));
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    expect(order).toEqual(["api", "sequence"]);
  });

  it("renders nothing when all schemas are current", () => {
    const { container } = render(<StaleBanner stale={{}} onRegenerate={() => undefined} />);
    expect(container.textContent).toBe("");
  });
});
