// Типы C4-диаграмм и их происхождения.
// Вынесено из src/types.ts (E1: сведение типов в domain/).

/** Происхождение схемы (сервер, artifact_provenance.go). */
export interface SchemaProvenance {
  llm?: string;
  promptVersion?: string;
  action?: string;
  by?: string;
  at: string;
  inputs?: Record<string, string>;
}

export interface C4Diagram {
  pumlCode: string;
  openapiSpec?: string;
  summary: string;
  deployViews?: Partial<Record<"runtime" | "network" | "delivery" | "operations", string>>;
  // "model" — схема нарисована сервером из модели архитектуры (ADR-041).
  source?: string;
  // Происхождение: модель LLM, версия промпта, действие, автор, время, входы.
  provenance?: SchemaProvenance;
  // Изменения модели ждут решения архитектора (только в ответе генерации).
  proposal?: { id: string; summary: string; changes: number };
}

export type C4Tab = "c1" | "c2" | "c3" | "deploy" | "sequence" | "er" | "api";

export type SectionTab =
  | "architecture" | "gpucalc" | "norms" | "skills" | "mcp" | "providers"
  | "claude-md" | "monitoring" | "calibration" | "wbs" | "risks" | "control"
  | "docs" | "ml-delivery";
