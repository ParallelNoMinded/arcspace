// Баррель типов фронтенда: сами типы живут в domain/ по группам.
// Оставлено для совместимости импортов `from "../types"`.

export type { SchemaProvenance, C4Diagram, C4Tab, SectionTab } from "./domain/c4";
export type {
  ScalingCoefficient, NormItem, Slide, RiskItem, TechMapping,
  AnalysisData, PrdPatch,
} from "./domain/analysis";
export type {
  WBSPhase, WBSEpic, WBSStory, WBSTask, Role, WBSRisk,
  WBSFlatData, WBSEpicTree, WBSStoryTree,
} from "./domain/wbsFlat";
export type { MonitoringStatus, RecentJob, ObservabilityComponent } from "./domain/monitoring";
export type { FrictionOption, FrictionParam, DomainConfig, FrictionConfig } from "./domain/friction";
export type {
  LLMModel, GpuHardware, ModelInput, GpuInput, CalculateRequest,
  SizingResult, RemediationAdvice, QuantAlternative,
} from "./domain/gpuCalc";
