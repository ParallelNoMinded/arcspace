import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import type { CodeDrift } from "./types";

const drift: CodeDrift = {
  matched: [{ design: "container:api", code: "e2", name: "API-сервис", codeName: "API Service" }],
  findings: [{ class: "implementation_drift", severity: "high", dim: "Контейнеры", message: "В коде есть «Redis Cache» (Redis), которого нет в схемах: недокументированный дрейф реализации" }],
  designOps: 3, codeOps: 3, matchedOps: 2, hasModel: true, hasOpenapi: true, codeOnly: 1, notInCode: 1, designTotal: 4,
  source: "repowise", commit: "abc123", uploadedAt: "2026-10-13T08:00:00Z",
};

const api = vi.hoisted(() => ({ codeDrift: vi.fn(), uploadCodeModel: vi.fn() }));
vi.mock("./api", () => ({ archControlApi: api }));

import { CodeDriftTab } from "./CodeDriftTab";

beforeEach(() => {
  Object.values(api).forEach((f) => f.mockReset());
});

describe("CodeDriftTab", () => {
  it("asks for the code model when none is uploaded", async () => {
    api.codeDrift.mockResolvedValue(null);
    render(<CodeDriftTab projectId="p1" />);
    expect(await screen.findByText(/Модель кода ещё не загружена/)).toBeTruthy();
    expect((screen.getByRole("button", { name: /Сверить с дизайном/ }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("shows matches and code-only findings, uploads a new model", async () => {
    api.codeDrift.mockResolvedValue(drift);
    api.uploadCodeModel.mockResolvedValue(drift);
    const onChanged = vi.fn();
    render(<CodeDriftTab projectId="p1" onChanged={onChanged} />);
    expect(await screen.findByText("API Service")).toBeTruthy();
    expect(screen.getByText(/Redis Cache/)).toBeTruthy();
    expect(screen.getByText("2 из 3 · в коде 3")).toBeTruthy();

    const file = new File(['workspace { model { a = softwareSystem "A" } }'], "model.dsl");
    fireEvent.change(screen.getByLabelText("Structurizr DSL"), { target: { files: [file] } });
    await screen.findByText("model.dsl");
    fireEvent.click(screen.getByRole("button", { name: /Сверить с дизайном/ }));
    await waitFor(() => expect(api.uploadCodeModel).toHaveBeenCalledWith("p1", expect.objectContaining({ source: "repowise", structurizr: expect.stringContaining("softwareSystem") })));
    expect(onChanged).toHaveBeenCalled();
  });
});
