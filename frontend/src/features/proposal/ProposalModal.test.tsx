import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import type { ModelProposal } from "./api";

const proposal: ModelProposal = {
  id: "p1", baseRev: 4, summary: "добавлено 1, убрано 1, изменено 1", feedback: "Добавь API-шлюз", createdAt: "2026-10-13T10:00:00Z",
  changes: [
    { id: "container:gw", kind: "container", op: "added", label: "Шлюз [Kong]", after: "Шлюз [Kong]" },
    { id: "container:api", kind: "container", op: "changed", label: "API [Go 1.26]", before: "API [Go]", after: "API [Go 1.26]", baseline: true },
    { id: "relation:api->cache", kind: "relation", op: "removed", label: "api → cache (RESP)" },
  ],
};

const api = vi.hoisted(() => ({ get: vi.fn(), accept: vi.fn(), reject: vi.fn() }));
vi.mock("./api", () => ({ proposalApi: api }));

import { ProposalModal } from "./ProposalModal";

beforeEach(() => {
  Object.values(api).forEach((f) => f.mockReset());
  api.get.mockResolvedValue(proposal);
});

describe("ProposalModal", () => {
  it("leaves baseline changes unchecked and accepts the selected ones", async () => {
    api.accept.mockResolvedValue({ applied: 2 });
    const onApplied = vi.fn();
    const onClose = vi.fn();
    render(<ProposalModal projectId="p1" onApplied={onApplied} onClose={onClose} />);
    const baseline = await screen.findByLabelText("изменено: API [Go 1.26]") as HTMLInputElement;
    expect(baseline.checked).toBe(false);
    expect((screen.getByLabelText("добавлено: Шлюз [Kong]") as HTMLInputElement).checked).toBe(true);
    expect(screen.getByText("в базе")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Принять выбранные/ }));
    await waitFor(() => expect(api.accept).toHaveBeenCalledWith("p1", ["container:gw", "relation:api->cache"]));
    expect(onApplied).toHaveBeenCalledWith(2);
    expect(onClose).toHaveBeenCalled();
  });

  it("rejects the whole proposal", async () => {
    api.reject.mockResolvedValue({ ok: true });
    const onClose = vi.fn();
    render(<ProposalModal projectId="p1" onApplied={() => undefined} onClose={onClose} />);
    fireEvent.click(await screen.findByRole("button", { name: "Отклонить всё" }));
    await waitFor(() => expect(api.reject).toHaveBeenCalledWith("p1"));
    expect(onClose).toHaveBeenCalled();
  });
});
