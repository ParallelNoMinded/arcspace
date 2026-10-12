import type { C4Tab } from "../types";

// Пакеты документов проекта (меню «Архитектура»): POC, MVP, Prod.
// Пакет скачивается, если в проекте есть все его артефакты. Уровень плашки,
// выбранной при запуске анализа, разрешает догенерировать недостающее.

export type PackageId = "poc" | "mvp" | "prod";

export interface DocPackage {
  id: PackageId;
  title: string;
  /** Схемы PlantUML пакета. */
  tabs: C4Tab[];
  /** OpenAPI-спецификация (api.yaml). */
  api: boolean;
  /** Отчёты консистентности и стабильности. */
  reports: boolean;
}

const SIX_SCHEMAS: C4Tab[] = ["c1", "c2", "c3", "deploy", "sequence", "er"];

export const DOC_PACKAGES: DocPackage[] = [
  { id: "poc", title: "Пакет документов для POC", tabs: ["c1", "c2"], api: false, reports: false },
  { id: "mvp", title: "Пакет документов для MVP", tabs: SIX_SCHEMAS, api: true, reports: false },
  { id: "prod", title: "Пакет документов для Prod", tabs: SIX_SCHEMAS, api: true, reports: true },
];

const LEVEL: Record<PackageId, number> = { poc: 0, mvp: 1, prod: 2 };

/** Плашка запуска анализа → уровень пакета (RnD/POC → POC). */
export function packageForPreset(preset?: string | null): PackageId | null {
  switch (preset) {
    case "rnd": return "poc";
    case "mvp": return "mvp";
    case "prod": return "prod";
  }
  return null;
}

export interface PackageArtifacts {
  /** Схемы с кодом (вкладка → есть содержимое). */
  ready: Partial<Record<C4Tab, boolean>>;
  hasWbs: boolean;
  preset?: string | null;
}

export interface PackageStatus {
  /** Недостающие схемы (включая api). */
  missingTabs: C4Tab[];
  missingWbs: boolean;
  complete: boolean;
  /** Плашка запуска покрывает уровень пакета — можно догенерировать недостающее. */
  allowedByPreset: boolean;
}

export function packageStatus(pkg: DocPackage, a: PackageArtifacts): PackageStatus {
  const need: C4Tab[] = pkg.api ? [...pkg.tabs, "api"] : pkg.tabs;
  const missingTabs = need.filter((t) => !a.ready[t]);
  const missingWbs = !a.hasWbs;
  const presetPkg = packageForPreset(a.preset);
  return {
    missingTabs,
    missingWbs,
    complete: missingTabs.length === 0 && !missingWbs,
    allowedByPreset: presetPkg !== null && LEVEL[presetPkg] >= LEVEL[pkg.id],
  };
}
