import { describe, it, expect } from "vitest";
import { DOC_PACKAGES, packageStatus, packageForPreset } from "./docPackages";

const [poc, mvp, prod] = DOC_PACKAGES;
const all = { c1: true, c2: true, c3: true, deploy: true, sequence: true, er: true, api: true };

describe("doc packages", () => {
  it("POC needs C1, C2 and WBS only", () => {
    const st = packageStatus(poc, { ready: { c1: true, c2: true }, hasWbs: true });
    expect(st.complete).toBe(true);
    expect(packageStatus(poc, { ready: { c1: true }, hasWbs: true }).missingTabs).toEqual(["c2"]);
    expect(packageStatus(poc, { ready: { c1: true, c2: true }, hasWbs: false }).missingWbs).toBe(true);
  });

  it("MVP and Prod need six schemas, api and WBS", () => {
    const st = packageStatus(mvp, { ready: { c1: true, c2: true }, hasWbs: true });
    expect(st.missingTabs).toEqual(["c3", "deploy", "sequence", "er", "api"]);
    expect(packageStatus(prod, { ready: all, hasWbs: true }).complete).toBe(true);
  });

  it("preset level allows the package and lower ones", () => {
    expect(packageForPreset("rnd")).toBe("poc");
    expect(packageStatus(mvp, { ready: {}, hasWbs: false, preset: "mvp" }).allowedByPreset).toBe(true);
    expect(packageStatus(poc, { ready: {}, hasWbs: false, preset: "mvp" }).allowedByPreset).toBe(true);
    expect(packageStatus(prod, { ready: {}, hasWbs: false, preset: "mvp" }).allowedByPreset).toBe(false);
    // Проект без плашки (до этой версии) — только полный набор.
    expect(packageStatus(poc, { ready: {}, hasWbs: false }).allowedByPreset).toBe(false);
  });
});
