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
  d2Code: string;
  summary: string;
}

// --- Epics & Stories ---

export interface EpicItem {
  id: string;
  title: string;
  description: string;
  acceptanceCriteria: string[];
  priority: string;
}

export interface StoryItem {
  id: string;
  epicId: string;
  role: string;
  goal: string;
  benefit: string;
  techMapping: string[];
}

// --- Analysis Data ---

export interface TaskItem {
  title: string;
  category: string;
  difficulty: string;
  baseHours: number;
  normative?: string;
  storyId?: string;
  epicId?: string;
  dor: string[];
  dod: string[];
}

export interface AnalysisData {
  thoughts: string[];
  d2Code: string;
  analysisSummary: string;
  presentationSlides: Slide[];
  risks: RiskItem[];
  unrecognizedTech: string[];
  matchedTasks?: NormItem[];
  recipeSteps?: string[];
  bddScenario?: string;
  // C4 диаграммы
  c1Context?: C4Diagram;
  c2Containers?: C4Diagram;
  // Декомпозиция
  epics?: EpicItem[];
  userStories?: StoryItem[];
  tasks?: TaskItem[];
}

// --- Navigation ---

export type SectionTab = "architecture" | "agents" | "tests";

export type C4Tab = "c1" | "c2" | "c3" | "deploy" | "sequence" | "er" | "api";

export type DashboardTab = "schema" | "wbs" | "bdd" | "risks";
