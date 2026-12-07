// Модель WBS один-в-один с project-estimator (Доля): src/domain/types.ts.
// Даты — строки ISO (данные приходят из JSON saved_projects.result).

export type RiskScopeLevel = "project" | "phase" | "epic" | "story" | "task";
export type RiskType = "technical" | "business" | "resource" | "external";
export type RiskImpact = "low" | "medium" | "high" | "critical";
export type ComplexityLabel = "XS" | "S" | "M" | "L" | "XL";

export interface Role {
  id: string;
  name: string;
  labelRu?: string | null;
  defaultRate: number;
  unit: string;
  isActive: boolean;
}

export interface Risk {
  id: string;
  scopeLevel: RiskScopeLevel;
  phaseId?: string | null;
  projectId?: string | null;
  epicId?: string | null;
  storyId?: string | null;
  taskId?: string | null;
  type: RiskType;
  title: string;
  description?: string | null;
  probability: number;
  impact: RiskImpact;
  multiplier: number;
  mitigationPlan?: string | null;
  createdAt: string;
  updatedAt: string;
}

/** Одна работа в декомпозиции полной оценки задачи. */
export interface EstimateItem {
  work: string;
  hours: number;
}

/** Структурированное обоснование оценки задачи (ADR-027). */
export interface TaskEstimateDetails {
  /** Декомпозиция полной оценки; сумма = estimatedHours. */
  breakdown?: EstimateItem[];
  /** Факторы относительно норматива: "+ …" увеличивает, "− …" уменьшает. */
  drivers?: string[];
  /** Границы работ: что включено и что нет. */
  assumptions?: string;
  /** Почему AI-разработка быстрее и где не ускоряет. */
  aiRationale?: string;
  confidence?: "high" | "medium" | "low";
  /** Разбивка модели приведена к итоговым часам по нормативу. */
  breakdownAdjusted?: boolean;
}

export interface Task {
  id: string;
  createdAt?: string;
  updatedAt?: string;
  storyId: string;
  name: string;
  description?: string | null;
  acceptanceCriteria?: string | null;
  constraints?: string | null;
  roleId: string;
  estimatedHours: number;
  /** Часов в день (default 8 — полная загрузка). */
  dailyHours?: number;
  customRate?: number | null;
  riskMultiplier: number;
  startDate?: string | null;
  endDate?: string | null;
  predecessorTaskId?: string | null;
  orderIndex: number;
  /** arcspace: привязка к нормативу (в Доле нет). */
  normId?: string | null;
  normTitle?: string | null;
  /** arcspace: оценка по нормированию. estimatedHours — полная разработка. */
  aiHours?: number | null;
  normScale?: number | null;
  estimateRationale?: string | null;
  /** "pending" — нет норматива, ждёт решения во вкладке «Риски» (не входит в итоги). */
  normRisk?: "pending" | "confirmed" | null;
  /** arcspace: трек задачи — "ai" (AI-разработка, свой набор задач) или полная разработка. */
  track?: "ai" | null;
  /** Задача пришла из ML Delivery Pipeline: раздел документа-источника и основа (черновик или утверждённые документы). */
  mlRef?: string | null;
  mlBasis?: "approved" | "draft" | null;
  /** arcspace: структурированное обоснование оценки (декомпозиция, факторы, допущения, AI-часть). */
  estimateDetails?: TaskEstimateDetails | null;
  role?: Role;
  risks?: Risk[];
  predecessor?: Pick<Task, "id" | "name"> | null;
}

export interface Story {
  id: string;
  createdAt?: string;
  updatedAt?: string;
  epicId: string;
  name: string;
  description?: string | null;
  acceptanceCriteria?: string | null;
  constraints?: string | null;
  orderIndex: number;
  complexityLabel?: ComplexityLabel | null;
  tasks?: Task[];
  risks?: Risk[];
}

export interface Epic {
  id: string;
  createdAt?: string;
  updatedAt?: string;
  phaseId: string;
  name: string;
  description?: string | null;
  orderIndex: number;
  businessValue?: string | null;
  assumptions?: string | null;
  stories?: Story[];
  risks?: Risk[];
}

export interface Phase {
  id: string;
  createdAt?: string;
  updatedAt?: string;
  projectId: string;
  name: string;
  description?: string | null;
  orderIndex: number;
  startDate?: string | null;
  endDate?: string | null;
  epics?: Epic[];
  risks?: Risk[];
}

export interface Project {
  id: string;
  name: string;
  currency: string;
  phases?: Phase[];
  risks?: Risk[];
}

// ─── Calculation result types ─────────────────────────────────────────────────

export interface TaskCostResult {
  taskId: string;
  taskName: string;
  roleId: string;
  roleName: string;
  hours: number;
  rate: number;
  baseCost: number;
  riskMultiplier: number;
  adjustedCost: number;
}

export interface StoryTotals {
  storyId: string;
  storyName: string;
  totalHours: number;
  baseCost: number;
  totalCost: number;
  riskMultiplier?: number;
  taskBreakdown: TaskCostResult[];
}

export interface EpicTotals {
  epicId: string;
  epicName: string;
  totalHours: number;
  baseCost: number;
  totalCost: number;
  riskMultiplier?: number;
  storyBreakdown: StoryTotals[];
}

export interface PhaseTotals {
  phaseId: string;
  phaseName: string;
  totalHours: number;
  baseCost: number;
  totalCost: number;
  epicBreakdown: EpicTotals[];
}

export interface RoleBreakdownEntry {
  roleId: string;
  roleName: string;
  totalHours: number;
  totalCost: number;
  taskCount: number;
}

export interface ProjectSummary {
  projectId: string;
  projectName: string;
  currency: string;
  totalHours: number;
  baseCost: number;
  totalCost: number;
  phaseBreakdown: PhaseTotals[];
  roleBreakdown: RoleBreakdownEntry[];
  phaseCount: number;
  epicCount: number;
  storyCount: number;
  taskCount: number;
}

// Полное дерево WBS (аналог ответа GET /api/projects/[id]/wbs в Доле)
export interface WBSPhase extends Phase {
  epics: WBSEpic[];
  risks: Risk[];
}

export interface WBSEpic extends Epic {
  stories: WBSStory[];
  risks: Risk[];
}

export interface WBSStory extends Story {
  tasks: WBSTask[];
  risks: Risk[];
}

export interface WBSTask extends Task {
  role: Role;
  risks: Risk[];
}

export interface WBSProject extends Project {
  phases: WBSPhase[];
  risks: Risk[];
}

export interface WBSTree {
  project: WBSProject;
  summary: ProjectSummary;
}
