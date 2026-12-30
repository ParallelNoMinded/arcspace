// Типы анализа PRD: нормы, слайды, риски, техкарта, результат анализа и патч PRD.
// Вынесено из src/types.ts (E1: сведение типов в domain/).

import type { C4Diagram } from "./c4";
import type { WBSPhase, WBSEpic, WBSStory, WBSTask } from "./wbsFlat";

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
