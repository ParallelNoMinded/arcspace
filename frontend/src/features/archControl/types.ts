// Типы ответа API графа проекта и паспорта PRD (backend: internal/archgraph,
// internal/passport). Модуль «Контроль архитектуры» зависит только от них.

export type GraphLayer = "system" | "business" | "causal";

export type NodeKind =
  | "system" | "actor" | "external" | "container" | "component" | "store" | "table" | "operation"
  | "platform" | "env" | "zone" | "nodepool" | "security" | "telemetry" | "pipeline"
  | "requirement" | "phase" | "epic" | "story" | "task"
  | "constraint" | "decision" | "assumption" | "risk" | "norm";

export type Source = "prd" | "decision" | "norm" | "assumption" | "architect" | "inferred" | "";

export interface Provenance { source?: Source; ref?: string }

export interface GraphNode {
  id: string;
  kind: NodeKind;
  label: string;
  props?: Record<string, string>;
  provenance?: Provenance;
  status?: "proposed" | "accepted" | "locked";
}

export interface GraphEdge {
  from: string;
  to: string;
  kind: string;
  props?: Record<string, string>;
  provenance?: Provenance;
}

export interface Graph { nodes: GraphNode[]; edges: GraphEdge[] }

export type FindingClass =
  | "hallucination" | "prd_violation" | "cross_view" | "business_design_gap" | "design_wbs_gap" | "integrity" | "control_gap" | "instability"
  | "implementation_drift" | "ds_review";

export type Severity = "critical" | "high" | "medium" | "low";

export interface Finding {
  class: FindingClass;
  severity: Severity;
  dim: string;
  message: string;
  nodes?: string[];
  /** Схема, где находку чинят (c1…api); пусто — по измерению. */
  tab?: string;
}

export interface Change {
  op: "added" | "removed" | "changed";
  nodeId?: string;
  edge?: GraphEdge;
  field?: string;
  before?: string;
  after?: string;
  dim: string;
  normal: boolean;
  reason?: string;
}

export interface DriftSummary { dim: string; normal: number; abnormal: number }

export interface GraphDrift { fromRev: number; summary: DriftSummary[]; changes: Change[]; total: number }

export interface GraphResponse {
  graph: Graph;
  findings: Finding[];
  latestRev: number;
  baselineRev: number;
  drift?: GraphDrift;
}

export interface Revision {
  rev: number;
  author?: string;
  reason?: string;
  baseline: boolean;
  nodes: number;
  edges: number;
  createdAt: string;
}

export type ControlViewKind = "security" | "observability" | "pipelines";

export interface Control { id: string; name: string; present: boolean; detail?: string; source?: string }

export interface ControlView { kind: ControlViewKind; title: string; puml: string; summary: string; controls: Control[] }

export interface Citation { section: string; line: number; quote?: string }

export interface Fact {
  id: string;
  dim: string;
  key: string;
  value: string;
  citation: Citation;
  status: "proposed" | "locked" | "rejected";
  origin: "rules" | "llm" | "architect";
}

export interface Alternative {
  id: string;
  name: string;
  summary?: string;
  pros?: string[];
  cons?: string[];
  prdConflict?: string;
  hoursDelta: number;
  risk?: "low" | "medium" | "high";
  affects?: string[];
  recommended?: boolean;
  votes: number;
}

export interface Gap {
  origin?: string;
  id: string;
  dim: string;
  title: string;
  why?: string;
  citation?: Citation;
  escalate?: boolean;
  alternatives: Alternative[];
  chosen?: string;
  status: "open" | "decided";
  decisionId?: string;
  decidedBy?: string;
  decidedAt?: string;
}

export interface Decision {
  id: string;
  gapId: string;
  dim: string;
  title: string;
  choice: string;
  rationale?: string;
  constraints?: string[];
  affects?: string[];
  hoursDelta: number;
  risk?: string;
  by?: string;
  at: string;
  superseded?: boolean;
  /** Элементы графа, которые решение принимает или убирает (решение из находки). */
  nodes?: string[];
}

/** Решение архитектора из находки дрейфа. */
export interface DecisionDraft { title: string; choice: string; dim: string; rationale?: string; nodes?: string[] }

export interface Passport {
  version: number;
  facts: Fact[];
  gaps: Gap[];
  decisions?: Decision[];
  runs: number;
  createdAt: string;
}

export const DIMENSION_LABELS: Record<string, string> = {
  platform: "Платформа", environments: "Среды", stack: "Стек", stores: "Хранилища",
  protocols: "Протоколы", contours: "Контуры", integrations: "Интеграции", security: "Безопасность",
  observability: "Наблюдаемость", nfr: "NFR", pipelines: "Пайплайны", scope: "Ограничения scope",
};

/** Обязательная работа из графа проекта (internal/wbsplan). */
export interface PlanItem {
  id: string;
  area: string;
  target: string;
  targetLabel: string;
  work: string;
  basis?: string;
  decided: boolean;
  normId?: string;
  normTitle?: string;
  hours: number;
  coveredBy?: string[];
}

export interface PlanArea { area: string; items: number; covered: number; missingHours: number }

export interface WBSPlan {
  items: PlanItem[];
  covered: number;
  missing: number;
  undecided: number;
  missingHours: number;
  areas: PlanArea[];
}

export interface CalibrationArea { area: string; generated: number; reference: number; ratio: number; genTasks: number; refTasks: number }

export interface PlanTask { phase?: string; epic?: string; story?: string; name: string; hours: number }

export interface Calibration {
  generatedHours: number;
  referenceHours: number;
  ratio: number;
  generatedPhases: number;
  referencePhases: number;
  areas: CalibrationArea[];
  unmatched: PlanTask[];
  unmatchedHours: number;
}

export interface WBSPlanResponse { plan: WBSPlan; calibration?: Calibration; referenceTasks: number }

/** Модель кода из внешнего инструмента (repowise или другой экспортёр). */
export interface CodeModelUpload { structurizr?: string; openapi?: string; source?: string; commit?: string }

export interface CodeMatch { design: string; code: string; name: string; codeName: string }

/** Сверка «дизайн ↔ код». */
export interface CodeDrift {
  matched: CodeMatch[];
  findings: Finding[];
  designOps: number;
  codeOps: number;
  matchedOps: number;
  hasModel: boolean;
  hasOpenapi: boolean;
  codeOnly: number;
  notInCode: number;
  designTotal: number;
  source?: string;
  commit?: string;
  uploadedAt: string;
  uploadedBy?: string;
}
