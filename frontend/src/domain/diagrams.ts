import type { C4Tab, C4Diagram } from "../types";
import { C4_TABS } from "../pages/DashboardPage";

// Ключи диаграмм в saved_projects.result.
export const DIAGRAM_RESULT_KEYS: Record<C4Tab, string> = {
  c1: "c1Context", c2: "c2Containers", c3: "_c3", deploy: "_deploy",
  sequence: "_sequence", er: "_er", api: "_api",
};

export const C4_TAB_LABELS = Object.fromEntries(C4_TABS.map((t) => [t.id, `${t.label} — ${t.description}`])) as Record<C4Tab, string>;

export const MODEL_TABS: C4Tab[] = ["c1", "c2", "c3", "deploy", "er", "api", "sequence"];

// Заглушки OpenAPI: если в сохранённом проекте поле _api не похоже на OpenAPI (пустое,
// содержит дефолтную заглушку вида «юридический переводчик» и т.п.) — трактуем его
// как отсутствующее, чтобы вкладка генерировалась заново.
export function isApiPlaceholder(d: C4Diagram | undefined): boolean {
  if (!d) return true;
  const spec = (d.openapiSpec ?? "").trim();
  if (!spec) return true;
  if (spec.length < 40) return true;
  if (!/^openapi:/im.test(spec)) return true;
  if (/юридическ|переводчик|юрист/i.test(spec)) return true;
  return false;
}

// Извлекает OpenAPI YAML из результата генерации API-диаграммы.
// Нормальный путь — result.openapiSpec; защитный — YAML в pumlCode,
// возможно завёрнутый моделью в ```-фенсы или @startuml/@enduml.
export function extractOpenApiSpec(result: C4Diagram): string {
  if (result.openapiSpec && result.openapiSpec.trim()) return result.openapiSpec.trim();
  let code = (result.pumlCode || "").trim();
  code = code.replace(/^```[a-z]*\n?/i, "").replace(/\n?```\s*$/i, "").trim();
  code = code.replace(/^@startuml\s*\n?/i, "").replace(/\n?@enduml\s*$/i, "").trim();
  const first = code.split("\n").map(l => l.trim()).find(l => l && !l.startsWith("#")) || "";
  return /^openapi:/i.test(first) ? code : "";
}

// Нормализация диаграммы из сохранённого проекта: в старых версиях OpenAPI YAML
// попадал в pumlCode (иногда завёрнутым в @startuml) — переносим его в openapiSpec.
export function normalizeStoredDiagram(d: C4Diagram): C4Diagram {
  if (d.openapiSpec && d.openapiSpec.trim()) return d;
  const spec = extractOpenApiSpec(d);
  return spec ? { ...d, openapiSpec: spec, pumlCode: "" } : d;
}