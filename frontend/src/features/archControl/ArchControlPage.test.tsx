import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import type { GraphResponse, Passport } from "./types";

const passport: Passport = {
  version: 1, runs: 3, createdAt: "2026-10-12T00:00:00Z",
  facts: [{ id: "F01", dim: "platform", key: "Облачный провайдер", value: "Cloud.ru", status: "proposed", origin: "rules", citation: { section: "§7.1", line: 851 } }],
  gaps: [{
    id: "G1", dim: "stores", title: "Поиск по базе знаний", status: "open", escalate: true,
    alternatives: [
      { id: "a", name: "Managed RAG Cloud.ru", hoursDelta: -18, votes: 3, recommended: true },
      { id: "b", name: "PostgreSQL + pgvector", hoursDelta: 14, votes: 2 },
      { id: "c", name: "Qdrant в кластере", hoursDelta: 22, votes: 0, prdConflict: "Лишнее хранилище" },
    ],
  }],
};

const graph: GraphResponse = {
  graph: { nodes: [{ id: "story:s1", kind: "story", label: "Утверждение оценки" }], edges: [] },
  findings: [{ class: "prd_violation", severity: "critical", dim: "Платформа", message: "Облако в Deploy не совпадает с PRD" }],
  latestRev: 3, baselineRev: 0,
};

const api = vi.hoisted(() => ({
  graph: vi.fn(), passport: vi.fn(), revisions: vi.fn(), decide: vi.fn(), setFact: vi.fn(),
  reopen: vi.fn(), snapshot: vi.fn(), setBaseline: vi.fn(), extractPassport: vi.fn(), diff: vi.fn(),
  recordDecision: vi.fn(), revokeDecision: vi.fn(),
}));
vi.mock("./api", () => ({ archControlApi: api }));
const ml = vi.hoisted(() => ({ get: vi.fn() }));
vi.mock("../mlDelivery/api", () => ({ mlDeliveryApi: ml }));
vi.mock("../../components/ModelPickerModal", () => ({ ModelPickerModal: () => null }));

import { ArchControlPage } from "./ArchControlPage";

beforeEach(() => {
  ml.get.mockReset();
  ml.get.mockResolvedValue({ state: { version: 1, hasDS: false }, rocketChatEnabled: true });
  Object.values(api).forEach((f) => f.mockReset());
  api.graph.mockResolvedValue(graph);
  api.passport.mockResolvedValue(passport);
  api.revisions.mockResolvedValue([]);
});

describe("ArchControlPage", () => {
  it("shows the decision queue with the escalated gap and the closed gate", async () => {
    render(<ArchControlPage projectId="p1" />);
    expect(await screen.findByText("Пробел G1: Поиск по базе знаний")).toBeTruthy();
    expect(screen.getByText("Облако в Deploy не совпадает с PRD")).toBeTruthy();
    expect(screen.getByText("заблокирован")).toBeTruthy();
  });

  it("decides a gap with the chosen alternative", async () => {
    const decided: Passport = { ...passport, gaps: [{ ...passport.gaps[0], status: "decided", chosen: "b", decisionId: "ADR-P1" }] };
    api.decide.mockImplementation(async () => {
      api.passport.mockResolvedValue(decided); // экран перечитывает паспорт после решения
      return decided;
    });
    render(<ArchControlPage projectId="p1" />);
    fireEvent.click(await screen.findByRole("tab", { name: /Паспорт PRD/ }));
    expect(screen.getAllByRole("radio")).toHaveLength(3);
    expect(screen.getByText("конфликт с PRD")).toBeTruthy();
    fireEvent.click(screen.getByRole("radio", { name: /PostgreSQL \+ pgvector/ }));
    fireEvent.click(screen.getByRole("button", { name: /Зафиксировать выбор/ }));
    await waitFor(() => expect(api.decide).toHaveBeenCalledWith("p1", "G1", "b", ""));
    expect(await screen.findByText(/решено · ADR-P1/)).toBeTruthy();
  });

  it("fixes a finding in its schema and records a decision for a hallucination", async () => {
    api.graph.mockResolvedValue({
      ...graph,
      graph: { nodes: [{ id: "container:gw", kind: "container", label: "API Gateway" }], edges: [] },
      findings: [
        { class: "prd_violation", severity: "critical", dim: "Платформа", message: "Облако в Deploy не совпадает с PRD", tab: "deploy" },
        { class: "hallucination", severity: "low", dim: "Контейнеры", message: "Контейнер «API Gateway» без источника в PRD или решении", nodes: ["container:gw"] },
      ],
    });
    api.recordDecision.mockResolvedValue(passport);
    const onFix = vi.fn();
    render(<ArchControlPage projectId="p1" onFix={onFix} />);
    fireEvent.click(await screen.findByRole("tab", { name: /Дрейфы/ }));
    fireEvent.click(screen.getByRole("button", { name: /Починить в DEPLOY/ }));
    expect(onFix).toHaveBeenCalledWith("deploy", expect.stringContaining("Облако в Deploy не совпадает с PRD"));

    fireEvent.click(screen.getAllByRole("button", { name: /Оформить решением/ })[1]);
    expect((screen.getByDisplayValue("Принять «API Gateway»") as HTMLInputElement).value).toBe("Принять «API Gateway»");
    fireEvent.click(screen.getByRole("button", { name: /Записать в паспорт/ }));
    await waitFor(() => expect(api.recordDecision).toHaveBeenCalledWith("p1", expect.objectContaining({
      choice: "Принять «API Gateway»", dim: "Контейнеры", nodes: ["container:gw"],
    })));
  });

  it("offers to build the passport when there is none", async () => {
    api.passport.mockResolvedValue(null);
    render(<ArchControlPage projectId="p1" />);
    expect(await screen.findByText(/Паспорт PRD ещё не построен/)).toBeTruthy();
  });

  it("reminds about unchecked ML Delivery and opens its section", async () => {
    ml.get.mockResolvedValue({ state: { version: 1, hasDS: true, docsStatus: "draft" }, rocketChatEnabled: true });
    const open = vi.fn();
    render(<ArchControlPage projectId="p1" onOpenMLDelivery={open} />);
    expect(await screen.findByText("ML Delivery Pipeline не проверен DS")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "открыть" }));
    expect(open).toHaveBeenCalled();
  });

  it("shows no ML Delivery reminder for projects without a DS part", async () => {
    render(<ArchControlPage projectId="p1" />);
    await screen.findByText(/Ждёт вашего решения/);
    expect(screen.queryByText(/ML Delivery/)).toBeNull();
  });
});
