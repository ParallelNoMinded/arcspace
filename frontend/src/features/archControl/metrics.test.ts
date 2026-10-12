import { describe, expect, it } from "vitest";
import { driftMatrix, matrixRows, traceRows, trustIndex } from "./metrics";
import type { Change, Finding, Graph, Passport } from "./types";

const findings: Finding[] = [
  { class: "prd_violation", severity: "critical", dim: "Платформа", message: "Yandex вместо Cloud.ru" },
  { class: "hallucination", severity: "low", dim: "Контейнеры", message: "Gateway без источника" },
  { class: "cross_view", severity: "high", dim: "Операции API", message: "Sequence вызывает путь вне API" },
];
const changes: Change[] = [
  { op: "added", nodeId: "store:rag", dim: "Хранилища", normal: true, reason: "decision:ADR-P1" },
  { op: "removed", nodeId: "container:gateway", dim: "Контейнеры", normal: false },
];
const passport: Passport = {
  version: 1, runs: 3, createdAt: "", facts: [],
  gaps: [
    { id: "G1", dim: "stores", title: "RAG", status: "open", escalate: true, alternatives: [] },
    { id: "G2", dim: "pipelines", title: "IaC", status: "decided", alternatives: [] },
  ],
};

describe("driftMatrix", () => {
  it("places findings and baseline changes into cells", () => {
    const m = driftMatrix(findings, changes);
    expect(m["Платформа"].prd).toEqual({ abnormal: 1, normal: 0, worst: "critical" });
    expect(m["Контейнеры"].source.abnormal).toBe(1);
    expect(m["Контейнеры"].baseline).toEqual({ abnormal: 1, normal: 0, worst: "high" });
    expect(m["Хранилища"].baseline).toEqual({ abnormal: 0, normal: 1, worst: null });
    expect(matrixRows(m)[0]).toBe("Платформа");
  });
});

describe("trustIndex", () => {
  it("closes the gate on critical findings and escalated gaps", () => {
    const t = trustIndex(findings, changes, passport);
    expect(t.gateOpen).toBe(false);
    expect(t.critical).toBe(1);
    expect(t.openGaps).toBe(1);
    expect(t.escalatedGaps).toBe(1);
    expect(t.score).toBeLessThan(100);
  });
  it("opens the gate when nothing blocks", () => {
    const t = trustIndex([], [], { ...passport, gaps: [] });
    expect(t).toMatchObject({ score: 100, gateOpen: true });
  });
  it("penalises a missing passport", () => {
    expect(trustIndex([], [], null).gateOpen).toBe(false);
  });
});

describe("traceRows", () => {
  it("follows story → operation and story → task → element", () => {
    const g: Graph = {
      nodes: [
        { id: "story:s1", kind: "story", label: "Утверждение" },
        { id: "story:s2", kind: "story", label: "Выгрузка" },
        { id: "operation:POST /approve", kind: "operation", label: "POST /approve" },
        { id: "task:t1", kind: "task", label: "Эндпоинт", props: { hours: "6" } },
        { id: "container:api", kind: "container", label: "API" },
      ],
      edges: [
        { from: "operation:POST /approve", to: "story:s1", kind: "implements" },
        { from: "story:s1", to: "task:t1", kind: "contains" },
        { from: "task:t1", to: "container:api", kind: "realizes" },
      ],
    };
    const rows = traceRows(g);
    expect(rows[0].story.id).toBe("story:s2");
    expect(rows[0].gap).toBe(true);
    const s1 = rows.find((r) => r.story.id === "story:s1")!;
    expect(s1).toMatchObject({ tasks: 1, hours: 6, gap: false });
    expect(s1.elements.map((e) => e.id)).toEqual(["container:api"]);
  });
});
