import { describe, it, expect, vi } from "vitest";
import JSZip from "jszip";
import { DOC_PACKAGES } from "../domain/docPackages";

vi.mock("./api", () => ({
  renderPuml: vi.fn(async () => "<svg/>"),
  checkConsistency: vi.fn(async () => ({ score: 92, verdict: "pass", findings: [{ category: "naming", severity: "low", message: "имя расходится" }] })),
  fetchGenerationRuns: vi.fn(async () => []),
}));

vi.mock("../features/archControl/api", () => ({
  archControlApi: {
    view: vi.fn(async (_: string, kind: string) => ({ kind, title: kind, puml: `@startuml\n' ${kind}\n@enduml`, summary: "задано 1 из 2", controls: [] })),
  },
}));

import { buildDocPackage, packageFileName } from "./docPackage";

const wbs = {
  phases: [{ id: "ph1", name: "Фаза", orderIndex: 0 }],
  epics: [{ id: "e1", phaseId: "ph1", name: "Эпик", orderIndex: 0 }],
  stories: [{ id: "s1", epicId: "e1", name: "История", orderIndex: 0 }],
  tasks: [{ id: "t1", storyId: "s1", name: "Задача", estimatedHours: 8, orderIndex: 0 }],
} as never;

const diagrams = Object.fromEntries(
  ["c1", "c2", "c3", "deploy", "sequence", "er"].map((t) => [t, { pumlCode: `@startuml\n' ${t}\n@enduml`, summary: "" }]),
);

async function files(blob: Blob): Promise<string[]> {
  const zip = await JSZip.loadAsync(await blob.arrayBuffer());
  return Object.keys(zip.files).filter((f) => !zip.files[f].dir).sort();
}

describe("buildDocPackage", () => {
  it("POC: C1, C2, WBS and README", async () => {
    const blob = await buildDocPackage(DOC_PACKAGES[0], { projectId: "p1", projectName: "Портал", diagrams, wbs });
    expect(await files(blob)).toEqual([
      "README.md", "schemas/01-c1-context.puml", "schemas/01-c1-context.svg",
      "schemas/02-c2-containers.puml", "schemas/02-c2-containers.svg", "wbs/wbs.xlsx",
    ]);
  });

  it("Prod: six schemas, api.yaml, WBS and reports", async () => {
    const blob = await buildDocPackage(DOC_PACKAGES[2], {
      projectId: "p1", projectName: "Портал", diagrams: { ...diagrams, api: { pumlCode: "", openapiSpec: "openapi: 3.0.0", summary: "" } }, wbs,
    });
    const list = await files(blob);
    expect(list.filter((f) => f.endsWith(".puml"))).toHaveLength(9);
    expect(list).toEqual(expect.arrayContaining(["schemas/08-security.svg", "schemas/09-observability.puml", "schemas/10-pipelines.puml"]));
    expect(list).toEqual(expect.arrayContaining(["api/openapi.yaml", "wbs/wbs.xlsx", "reports/consistency.md", "reports/stability.md"]));
    const zip = await JSZip.loadAsync(await blob.arrayBuffer());
    expect(await zip.file("reports/consistency.md")!.async("string")).toContain("имя расходится");
  });

  it("file name keeps Cyrillic and level", () => {
    expect(packageFileName("Портал заявок v2", DOC_PACKAGES[1])).toBe("Портал-заявок-v2-mvp.zip");
  });
});
