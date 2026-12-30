export interface ScalingCoefficient {

  multiplier: number;

  description: string;

  sortOrder: number;

}



export interface NormItem {

  id: string;

  title: string;

  category: string;

  difficultyLevel: string;

  baseHours: number;

  vibecodingHours: number;

  dor: string;

  dod: string;

  risksBlockers: string;

  scaleDescription: string;

  supportHoursMonthly: number;

  sheetName: string;

  recipe?: string[];

  bdd?: string;

  dodItems: string[];

  dorItems: string[];

  scalingCoefficients?: ScalingCoefficient[];

}



export interface Slide {

  title: string;

  points: string[];

  diagramId?: string;

  puml?: string;

  svg?: string;

  svgError?: boolean;

}



export interface RiskItem {

  id: string;

  title: string;

  description: string;

  source: string;

  status: "pending" | "resolved";

  resolution?: "norm" | "client_risk";

  resolvedTo?: string;

}



export interface TechMapping {

  tech: string;

  action: "norm" | "client_risk";

  newNorm?: {

    title: string;

    category: string;

    description: string;

    dod: string[];

    dor: string[];

    traditionalHours: number;

    vibecodingHours: number;

  };

}



// --- C4 Diagram ---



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



// --- Flat WBS Types (stored in saved_projects.result.wbs*) ---
// Типы вынесены в domain/wbsFlat.ts — реэкспорт для совместимости.

import type { WBSPhase, WBSEpic, WBSStory, WBSTask } from "./domain/wbsFlat";

export type {
  WBSPhase, WBSEpic, WBSStory, WBSTask, Role, WBSRisk,
  WBSFlatData, WBSEpicTree, WBSStoryTree,
} from "./domain/wbsFlat";


// --- Analysis Data ---



export interface AnalysisData {

  thoughts: string[];

  pumlCode: string;

  analysisSummary: string;

  presentationSlides: Slide[];

  risks: RiskItem[];

  unrecognizedTech: string[];

  matchedTasks?: NormItem[];

  recipeSteps?: string[];

  bddScenario?: string;

  c1Context?: C4Diagram;

  c2Containers?: C4Diagram;

  _c3?: C4Diagram;

  _deploy?: C4Diagram;

  _sequence?: C4Diagram;

  _er?: C4Diagram;

  _api?: C4Diagram;

  wbsPhases?: WBSPhase[];

  wbsEpics?: WBSEpic[];

  wbsStories?: WBSStory[];

  wbsTasks?: WBSTask[];

  /** Новая версия PRD поверх базового проекта: что добавлено/удалено. */
  prdPatch?: PrdPatch;

}

/** Патч новой версии PRD от базового проекта (backend PrdPatch). */
export interface PrdPatch {
  baseProjectId: string;
  added?: string[];
  removed?: string[];
  addedCount: number;
  removedCount: number;
  unchanged: boolean;
  keptStories: number;
  keptTasks: number;
}



// --- Navigation ---



export type SectionTab = "architecture" | "gpucalc" | "norms" | "skills" | "mcp" | "providers" | "claude-md" | "monitoring" | "calibration" | "wbs" | "risks" | "control" | "docs" | "ml-delivery";



export type C4Tab = "c1" | "c2" | "c3" | "deploy" | "sequence" | "er" | "api";



// --- Monitoring ---
// Типы вынесены в domain/monitoring.ts — реэкспорт для совместимости.

export type { MonitoringStatus, RecentJob, ObservabilityComponent } from "./domain/monitoring";


// --- Friction Matrix ---
// Типы вынесены в domain/friction.ts — реэкспорт для совместимости.

export type { FrictionOption, FrictionParam, DomainConfig, FrictionConfig } from "./domain/friction";



// --- GPU Calculator ---
// Типы вынесены в domain/gpuCalc.ts — реэкспорт для совместимости.

export type {
  LLMModel, GpuHardware, ModelInput, GpuInput, CalculateRequest,
  SizingResult, RemediationAdvice, QuantAlternative,
} from "./domain/gpuCalc";

/** Происхождение схемы (сервер, artifact_provenance.go). */
export interface SchemaProvenance {
  llm?: string;
  promptVersion?: string;
  action?: string;
  by?: string;
  at: string;
  inputs?: Record<string, string>;
}

/** Компонент наблюдаемости — вынесен в domain/monitoring.ts. */
