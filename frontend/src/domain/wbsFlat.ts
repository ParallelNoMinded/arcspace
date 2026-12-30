// Плоские типы WBS (stored in saved_projects.result.wbs*): фазы, эпики,
// истории, задачи, риски. Дерево WBS — в domain/wbs/types.ts.
// Вынесено из src/types.ts (E1: сведение типов в domain/).

export interface WBSPhase {
  id: string;
  projectId: string;
  name: string;
  description?: string;
  startDate?: string;
  endDate?: string;
  orderIndex: number;
}

export interface WBSEpic {
  id: string;
  phaseId: string;
  name: string;
  description?: string;
  businessValue?: string;
  assumptions?: string;
  orderIndex: number;
}

export interface WBSStory {
  id: string;
  epicId: string;
  name: string;
  description?: string;
  acceptanceCriteria?: string;
  constraints?: string;
  complexityLabel?: string;
  orderIndex: number;
}

export interface WBSTask {
  id: string;
  storyId: string;
  name: string;
  description?: string;
  estimatedHours: number;
  roleId?: string;
  roleName?: string;
  dailyHours?: number;
  customRate?: number;
  riskMultiplier?: number;
  acceptanceCriteria?: string;
  constraints?: string;
  startDate?: string;
  endDate?: string;
  predecessorTaskId?: string;
  orderIndex: number;
  normId?: string;
  normTitle?: string;
  // Оценка по нормированию: estimatedHours — полная разработка, aiHours — через вайбкодинг.
  aiHours?: number;
  normScale?: number;
  estimateRationale?: string;
  // "pending" — нет норматива, ждёт решения во вкладке «Риски» (не входит в итоги); "confirmed" — риск подтверждён.
  normRisk?: "pending" | "confirmed";
  // Трек задачи: "ai" — AI-разработка (свой набор задач), нет — полная разработка.
  track?: "ai";
  // Задача из документов ML Delivery Pipeline: раздел-источник и основа (черновик или утверждённые документы).
  mlRef?: string;
  mlBasis?: "approved" | "draft";
  // Структурированное обоснование оценки: декомпозиция, факторы, допущения, AI-часть.
  estimateDetails?: {
    breakdown?: { work: string; hours: number }[];
    drivers?: string[];
    assumptions?: string;
    aiRationale?: string;
    confidence?: "high" | "medium" | "low";
    breakdownAdjusted?: boolean;
  };
}

export interface Role {
  id: string;
  name: string;
  labelRu: string;
  defaultRate: number;
}

// Риск узла WBS (модель Доли: Risk со scopeLevel и множителем стоимости).
export interface WBSRisk {
  id: string;
  scopeLevel: "project" | "phase" | "epic" | "story" | "task";
  phaseId?: string;
  epicId?: string;
  storyId?: string;
  taskId?: string;
  type: "technical" | "business" | "resource" | "external";
  title: string;
  description?: string;
  probability: number;
  impact: "low" | "medium" | "high" | "critical";
  multiplier: number;
  mitigationPlan?: string;
  createdAt?: string;
  updatedAt?: string;
}

export interface WBSFlatData {
  phases: WBSPhase[];
  epics: WBSEpic[];
  stories: WBSStory[];
  tasks: WBSTask[];
  risks?: WBSRisk[];
}

export interface WBSEpicTree extends WBSEpic {
  stories: WBSStoryTree[];
}

export interface WBSStoryTree extends WBSStory {
  tasks: WBSTask[];
}
