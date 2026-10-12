import JSZip from "jszip";
import * as XLSX from "xlsx";
import type { C4Diagram, C4Tab, WBSFlatData } from "../types";
import type { DocPackage } from "../domain/docPackages";
import { checkConsistency, fetchGenerationRuns, renderPuml, type ConsistencyReport, type GenerationRun } from "./api";
import { archControlApi } from "../features/archControl/api";
import { wbsExportRows } from "../components/wbs/wbs-export";

// Сборка пакета документов проекта в ZIP: схемы (.puml + .svg), api.yaml,
// WBS (.xlsx), для Prod — отчёты консистентности и стабильности (.md), README.

const TAB_FILE: Record<C4Tab, { file: string; title: string }> = {
  c1: { file: "01-c1-context", title: "C1 — System Context" },
  c2: { file: "02-c2-containers", title: "C2 — Containers" },
  c3: { file: "03-c3-components", title: "C3 — Components" },
  deploy: { file: "04-deployment", title: "Deployment" },
  sequence: { file: "05-sequence", title: "Sequence" },
  er: { file: "06-er", title: "ER — Data Model" },
  api: { file: "openapi", title: "API (OpenAPI)" },
};

export interface DocPackageInput {
  projectId: string;
  projectName: string;
  architect?: string;
  preset?: string | null;
  diagrams: Partial<Record<C4Tab, C4Diagram>>;
  wbs: WBSFlatData;
}

/** Имя файла пакета: название проекта (буквы/цифры) + уровень. */
export function packageFileName(projectName: string, pkg: DocPackage): string {
  const base = projectName.trim().replace(/[^\p{L}\p{N}]+/gu, "-").replace(/^-+|-+$/g, "").slice(0, 60) || "project";
  return `${base}-${pkg.id}.zip`;
}

function consistencyMarkdown(r: ConsistencyReport): string {
  const lines = [
    "# Отчёт консистентности артефактов",
    "",
    `- Оценка: **${r.score}** — ${r.verdict}`,
  ];
  if (r.quality) lines.push(`- Качество Q: **${r.quality.q}** — ${r.quality.verdict}`);
  if (r.quality?.dimensions?.length) {
    lines.push("", "## Измерения качества", "", "| Измерение | Значение | Вес |", "|---|---|---|");
    for (const d of r.quality.dimensions.filter((d) => d.applicable)) lines.push(`| ${d.title} | ${d.value} | ${d.weight} |`);
  }
  lines.push("", "## Находки", "");
  if (!r.findings.length) lines.push("Расхождений не найдено.");
  for (const f of r.findings) {
    lines.push(`- **[${f.severity}] ${f.category}**: ${f.message}${f.location ? ` _(${f.location})_` : ""}${f.suggestion ? ` — ${f.suggestion}` : ""}`);
  }
  return lines.join("\n") + "\n";
}

function stabilityMarkdown(runs: GenerationRun[]): string {
  const lines = [
    "# Отчёт стабильности генераций",
    "",
    "Дрейф D — расхождение артефактов с предыдущей генерацией (0 — идентичны).",
    "",
  ];
  if (!runs.length) return lines.concat("Генераций в истории проекта нет.").join("\n") + "\n";
  lines.push("| Дата | Тип | С нуля | Качество Q | Дрейф D | Вердикт | Δ часов WBS |", "|---|---|---|---|---|---|---|");
  for (const r of runs) {
    const d = r.driftPrev;
    lines.push(`| ${new Date(r.createdAt).toLocaleString("ru-RU")} | ${r.kind} | ${r.fresh ? "да" : "нет"} | ${r.quality ? `${r.quality.q} (${r.quality.verdict})` : "—"} | ${d ? d.drift : "—"} | ${d?.verdict ?? "—"} | ${d ? `${d.hoursDeltaPct}%` : "—"} |`);
  }
  return lines.join("\n") + "\n";
}

export async function buildDocPackage(pkg: DocPackage, input: DocPackageInput): Promise<Blob> {
  const zip = new JSZip();
  const notes: string[] = [];
  const contents: string[] = [];

  for (const tab of pkg.tabs) {
    const code = input.diagrams[tab]?.pumlCode?.trim();
    if (!code) continue;
    const { file, title } = TAB_FILE[tab];
    zip.file(`schemas/${file}.puml`, code + "\n");
    try {
      // Светлая тема: документ печатают и вставляют в отчёты.
      zip.file(`schemas/${file}.svg`, await renderPuml(code, "light"));
      contents.push(`- \`schemas/${file}.puml\`, \`schemas/${file}.svg\` — ${title}`);
    } catch (e) {
      contents.push(`- \`schemas/${file}.puml\` — ${title}`);
      notes.push(`${title}: SVG не отрисован (${e instanceof Error ? e.message : String(e)})`);
    }
  }

  if (pkg.api) {
    const spec = input.diagrams.api?.openapiSpec?.trim();
    if (spec) {
      zip.file("api/openapi.yaml", spec + "\n");
      contents.push("- `api/openapi.yaml` — OpenAPI-спецификация");
    }
  }

  const wb = XLSX.utils.book_new();
  XLSX.utils.book_append_sheet(wb, XLSX.utils.aoa_to_sheet(wbsExportRows(input.wbs, "full")), "WBS");
  zip.file("wbs/wbs.xlsx", XLSX.write(wb, { type: "array", bookType: "xlsx" }) as ArrayBuffer);
  contents.push("- `wbs/wbs.xlsx` — WBS (фазы, эпики, истории, задачи с оценкой)");

  if (pkg.reports) {
    try {
      zip.file("reports/consistency.md", consistencyMarkdown(await checkConsistency(input.projectId)));
      contents.push("- `reports/consistency.md` — консистентность артефактов и качество Q");
    } catch (e) {
      notes.push(`Отчёт консистентности не получен: ${e instanceof Error ? e.message : String(e)}`);
    }
    // Схемы контроля: безопасность, наблюдаемость, пайплайны (из графа проекта).
    for (const [i, kind] of (["security", "observability", "pipelines"] as const).entries()) {
      try {
        const v = await archControlApi.view(input.projectId, kind);
        const file = `${String(i + 8).padStart(2, "0")}-${kind}`;
        zip.file(`schemas/${file}.puml`, v.puml + "\n");
        zip.file(`schemas/${file}.svg`, await renderPuml(v.puml, "light"));
        contents.push(`- \`schemas/${file}.puml\`, \`schemas/${file}.svg\` — ${v.title}. ${v.summary}`);
      } catch (e) {
        notes.push(`Схема «${kind}» не получена: ${e instanceof Error ? e.message : String(e)}`);
      }
    }
    try {
      zip.file("reports/stability.md", stabilityMarkdown(await fetchGenerationRuns(input.projectId)));
      contents.push("- `reports/stability.md` — стабильность генераций (дрейф D)");
    } catch (e) {
      notes.push(`Отчёт стабильности не получен: ${e instanceof Error ? e.message : String(e)}`);
    }
  }

  const readme = [
    `# ${input.projectName || "Проект"} — ${pkg.title}`,
    "",
    input.architect ? `- Архитектор: ${input.architect}` : "",
    input.preset ? `- Плашка запуска анализа: ${input.preset}` : "",
    `- Собран: ${new Date().toLocaleString("ru-RU")} (ArcSpace)`,
    "",
    "## Состав",
    "",
    ...contents,
    ...(notes.length ? ["", "## Замечания", "", ...notes.map((n) => `- ${n}`)] : []),
    "",
  ].filter((l, i, a) => l !== "" || a[i - 1] !== "").join("\n");
  zip.file("README.md", readme);

  return zip.generateAsync({ type: "blob" });
}
