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



export interface MonitoringStatus {

  grafana: boolean;

  phoenix: boolean;

  tempo: boolean;

  urls: { grafana: string; phoenix: string; tempo: string };

  /** Состояние компонентов: работает / не настроен / не отвечает, что затронуто и как починить. */
  components?: ObservabilityComponent[];

}



export interface RecentJob {

  id: string;

  type: string;

  author: string;

  status: "queued" | "running" | "done" | "failed" | "canceled";

  position?: number;

  error?: string;

  projectId?: string;

  projectName?: string;

  traceId?: string;

}



// --- Friction Matrix ---



export interface FrictionOption {

  label: string;

  value: number;

  impact: string;

}



export interface FrictionParam {

  code: string;

  name: string;

  options: FrictionOption[];

  selectedIdx: number;

}



export interface DomainConfig {

  domainCode: string;

  domainName: string;

  params: FrictionParam[];

  relevance: Record<string, number>;

}



export interface FrictionConfig {

  domains: DomainConfig[];

  updatedAt?: string;

}



// --- GPU Calculator ---

export interface LLMModel {
  id: string;
  name: string;
  params: number;
  layers: number;
  kv_heads: number;
  head_dim: number;
  url: string;
  default_rps: number;
  default_latency: number;
  default_context_len: number;
  sliding_window: number;
  full_attn_layers: number;
  active_params: number;
  mla_kv_per_token: number;
  num_experts: number;
  experts_per_tok: number;
  shared_params: number;
  linear_state_per_layer: number;
}

export interface GpuHardware {
  id: string;
  name: string;
  vram_gb: number;
  bandwidth_gb_s: number;
  tflops_fp16: number;
  tflops_fp8: number;
}

export interface ModelInput {
  name: string;
  params: number;
  layers: number;
  kv_heads: number;
  head_dim: number;
  url: string;
  default_rps: number;
  default_latency: number;
  default_context_len: number;
  sliding_window?: number;
  full_attn_layers?: number;
  active_params?: number;
  mla_kv_per_token?: number;
  num_experts?: number;
  experts_per_tok?: number;
  shared_params?: number;
  linear_state_per_layer?: number;
}

export interface GpuInput {
  name: string;
  vram_gb: number;
  bandwidth_gb_s: number;
  tflops_fp16: number;
  tflops_fp8: number;
}

export interface CalculateRequest {
  model_ids?: string[];
  target_rps: number;
  context_length: number;
  output_tokens: number;
  quant?: number;
  kv_quant?: number;
  mode?: "latency" | "throughput";
  max_latency_sla?: number;
  max_gpus?: number;
  gpu_hardware_id?: string;
}

export interface SizingResult {
  model_name: string;
  gpu: string;
  total_gpus: number;
  replicas: number;
  tensor_parallel: number;
  pipeline_parallel: number;
  working_batch: number;
  max_batch_by_vram: number;
  ttft_sec: number;
  tpot_sec: number;
  avg_latency_sec: number;
  tokens_per_sec_stream: number;
  rps_capacity: number;
  total_tokens_per_sec: number;
  weights_gb: number;
  kv_cache_gb: number;
  overhead_gb: number;
  total_vram_per_gpu: number;
  vram_capacity_gb: number;
  vram_utilization_pct: number;
  vcpu: number;
  ram_gb: number;
  quant: number;
  kv_quant: number;
  feasible: boolean;
  reason?: string;
  estimate_source?: string;
  limitations?: string[];
  warnings?: string[];
  remediation?: RemediationAdvice;
  gpus_per_rps: number;
  deployment_strategy?: string[];
  quant_alternatives?: QuantAlternative[];
}

// RemediationAdvice (v5) — graceful auto-remediation при feasible=false:
// минимальная рабочая альтернатива (квант/топология) вместо экрана с нулями.
export interface RemediationAdvice {
  min_gpus_needed: number;
  suggested_topology: string;
  quantization_alternative?: string;
  reason: string;
}

export interface QuantAlternative {
  quant: number;
  total_gpus: number;
  replicas: number;
  avg_latency_sec: number;
  tokens_per_sec_stream: number;
  rps_capacity: number;
  fits_budget: boolean;
  sla_ok: boolean;
}

/** Происхождение схемы (сервер, artifact_provenance.go). */
export interface SchemaProvenance {
  llm?: string;
  promptVersion?: string;
  action?: string;
  by?: string;
  at: string;
  inputs?: Record<string, string>;
}

/** Компонент наблюдаемости (сервер: monitoring_status.go). */
export interface ObservabilityComponent {
  id: string;
  name: string;
  state: "ok" | "not_configured" | "unreachable";
  detail: string;
  affects: string;
  fix?: string;
}
