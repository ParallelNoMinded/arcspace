import { AnalysisData, TechMapping, C4Diagram, FrictionConfig, MonitoringStatus, RecentJob } from "../types";
import type { ModelChoice } from "../domain/modelPick";
import type { PrdSource } from "../domain/prd";

export interface FCCMessageResponse {
  id?: string;
  model?: string;
  content?: { type?: string; text?: string }[];
  usage?: { input_tokens?: number; output_tokens?: number };
}

export interface FCCHealthResponse {
  status?: string;
  providers?: number;
}

export interface NormativeTask {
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
  dodItems: string[];
  dorItems: string[];
  /** Коэффициенты масштабирования норматива (часы = baseHours × multiplier). */
  scalingCoefficients?: { multiplier: number; description: string; sortOrder: number }[];
}
export interface AIProvider {
  name: string;
  configured: boolean;
  model: string;
  lastError?: string;
  models: string[];
}

export interface ToolInfo {
  name: string;
  description: string;
}

export interface SkillInfo {
  name: string;
  title?: string;
  description?: string;
  enabled: boolean;
  tools: ToolInfo[];
}

export interface ProviderInfo {
  name: string;
  baseUrl: string;
  model: string;
  effectiveModel: string;
  hasKey: boolean;
  enabled: boolean;
  builtIn: boolean;
  hasPersonal?: boolean;
  keyHint?: string;
  apiKind?: string;
}

async function request<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    let msg: string = body.error || `HTTP ${res.status}`;
    // Диагностика AI-провайдера (ТЗ п.2): фактические модель/провайдер/ключ
    // и короткая причина от upstream — чтобы 402 больше не был загадкой.
    const parts: string[] = [];
    if (body.model) parts.push(`модель: ${body.model}`);
    if (body.provider) parts.push(`провайдер: ${body.provider}`);
    if (body.keySource) parts.push(`ключ: ${body.keySource}`);
    if (body.hint) parts.push(String(body.hint));
    if (parts.length > 0) msg += ` — ${parts.join("; ")}`;
    const err = new Error(msg) as Error & { status?: number };
    err.status = res.status;
    throw err;
  }
  const text = await res.text();
  if (!text) return {} as T;
  try {
    return JSON.parse(text) as T;
  } catch (parseErr) {
    throw new Error(`invalid JSON response: ${text.slice(0, 200)}`);
  }
}

function toStr(v: unknown): string {
  return typeof v === "string" ? v : "";
}

function normalizeC4Diagram(diagram: unknown): C4Diagram | undefined {
	if (!diagram || typeof diagram !== "object") return undefined;
	const d = diagram as Record<string, unknown>;
	const views = d.deployViews;
	const deployViews = views && typeof views === "object"
		? Object.fromEntries(Object.entries(views as Record<string, unknown>)
			.filter(([key, value]) => ["runtime", "network", "delivery", "operations"].includes(key) && typeof value === "string")) as C4Diagram["deployViews"]
		: undefined;
	return {
		pumlCode: toStr(d.pumlCode),
		summary: toStr(d.summary),
		openapiSpec: toStr(d.openapiSpec) || undefined,
		source: toStr(d.source) || undefined,
		deployViews,
	};
}

function normalizeAnalysisData(raw: unknown): AnalysisData {
  if (!raw || typeof raw !== "object") {
    return { thoughts: [], pumlCode: "", analysisSummary: "", presentationSlides: [], risks: [], unrecognizedTech: [] };
  }
  const d = raw as Record<string, unknown>;
  return {
    thoughts: Array.isArray(d.thoughts) ? d.thoughts : [],
    pumlCode: toStr(d.pumlCode),
    analysisSummary: toStr(d.analysisSummary),
    presentationSlides: Array.isArray(d.presentationSlides) ? d.presentationSlides : [],
    risks: Array.isArray(d.risks) ? d.risks : [],
    unrecognizedTech: Array.isArray(d.unrecognizedTech) ? d.unrecognizedTech : [],
    matchedTasks: Array.isArray(d.matchedTasks) ? d.matchedTasks : undefined,
    recipeSteps: Array.isArray(d.recipeSteps) ? d.recipeSteps : undefined,
    bddScenario: toStr(d.bddScenario),
    c1Context: normalizeC4Diagram(d.c1Context),
    c2Containers: normalizeC4Diagram(d.c2Containers),
  };
}

export async function fetchAIStatus(): Promise<AIProvider[]> {
  return request<AIProvider[]>("/api/ai/status");
}

export interface VersionResponse {
  commit: string;
  builtAt: string;
}

export async function fetchVersion(): Promise<VersionResponse> {
  return request<VersionResponse>("/api/version");
}

export interface MeResponse {
  email: string;
  role: string;
}

export async function fetchMe(): Promise<MeResponse> {
  return request<MeResponse>("/api/me");
}

export type SSEEvent = { event: string; data: unknown };

export interface JobCreated {
  jobId: string;
  position: number;
  status: string;
  type?: string;
}

export interface JobStatus {
  id: string;
  type: string;
  author: string;
  status: "queued" | "running" | "done" | "failed" | "canceled";
  position?: number;
  payload?: unknown;
  result?: unknown;
  error?: string;
  projectId?: string;
  projectName?: string;
}

const JOB_POLL_MS = 2000;
const JOB_TIMEOUT_MS = 40 * 60 * 1000;

export async function createAnalysisJob(
  type: string,
  body: Record<string, unknown>,
  projectName?: string
): Promise<JobCreated> {
  const url =
    type === "diagram" ? `/api/diagram/${body.type}` :
    type === "reanalyze" ? "/api/re-analyze" : "/api/analyze/stream";
  const payload: Record<string, unknown> = { ...body };
  if (projectName) payload.projectName = projectName;
  const res = await fetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!res.ok) {
    const b = await res.json().catch(() => ({}));
    throw new Error(b.error || `HTTP ${res.status}`);
  }
  return res.json();
}

export async function getJob(jobId: string): Promise<JobStatus> {
  return request<JobStatus>(`/api/jobs/${jobId}`);
}

export async function cancelJob(jobId: string): Promise<void> {
  await fetch(`/api/jobs/${jobId}`, { method: "DELETE" });
}

export async function waitForJobResult<T>(jobId: string): Promise<T> {
  const deadline = Date.now() + JOB_TIMEOUT_MS;
  while (Date.now() < deadline) {
    const job = await getJob(jobId);
    if (job.status === "done") return job.result as T;
    if (job.status === "failed") throw new Error(job.error || "job failed");
    if (job.status === "canceled") throw new Error("job canceled");
    await new Promise((resolve) => setTimeout(resolve, JOB_POLL_MS));
  }
  throw new Error("job timeout");
}

export async function* streamJob(jobId: string): AsyncGenerator<SSEEvent> {
  const res = await fetch(`/api/jobs/${jobId}/stream`, {
    headers: { "Content-Type": "application/json" },
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || `HTTP ${res.status}`);
  }

  const reader = res.body?.getReader();
  if (!reader) throw new Error("no response body");

  const decoder = new TextDecoder();
  let buffer = "";
  let currentEvent = "";

  while (true) {
    const { done, value } = await reader.read();
    if (done) break;

    buffer += decoder.decode(value, { stream: true });
    const lines = buffer.split("\n");
    buffer = lines.pop() || "";

    for (const line of lines) {
      const trimmed = line.trim();
      if (trimmed.startsWith("event: ")) {
        currentEvent = trimmed.slice(7);
      } else if (trimmed.startsWith("data: ") && currentEvent) {
        const data = JSON.parse(trimmed.slice(6));
        yield { event: currentEvent, data };
        currentEvent = "";
      }
    }
  }
}

export async function* streamAnalyze(
  requirements: string,
  provider?: string,
  extra?: { projectName?: string; architectName?: string; prdFileName?: string; prdSource?: PrdSource; model?: string; baseProjectId?: string; production?: boolean; preset?: string | null },
): AsyncGenerator<SSEEvent> {
  const body: Record<string, unknown> = { requirements };
  if (provider) body.provider = provider;
  if (extra?.model?.trim()) body.model = extra.model.trim();
  // Название проекта и имя файла PRD — сервер сохраняет их в проект при анализе.
  if (extra?.projectName?.trim()) body.projectName = extra.projectName.trim();
  if (extra?.architectName?.trim()) body.architectName = extra.architectName.trim();
  // Плашка «Для Production»: сервер после анализа ставит генерацию всех схем.
  if (extra?.production) body.production = true;
  // Плашка запуска (rnd|mvp|prod) — уровень пакета документов проекта.
  if (extra?.preset) body.preset = extra.preset;
  if (extra?.prdFileName?.trim()) body.prdFileName = extra.prdFileName.trim();
  // PRD из Сирин — документ и зафиксированная ревизия (ADR-035).
  if (extra?.prdSource?.system === "sirin") body.prdSource = extra.prdSource;
  // Новая версия PRD: сервер патчит базовый проект вместо анализа с нуля (ADR-043).
  if (extra?.baseProjectId) body.baseProjectId = extra.baseProjectId;
  const job = await createAnalysisJob("analyze", body);
  yield { event: "queued", data: { jobId: job.jobId, position: job.position } };
  for await (const msg of streamJob(job.jobId)) {
    yield msg;
  }
}

export async function reAnalyze(requirements: string, techMappings: TechMapping[], projectId?: string, fresh?: boolean, choice?: ModelChoice): Promise<AnalysisData> {
  const job = await createAnalysisJob("reanalyze", { requirements, techMappings, projectId, fresh, provider: choice?.provider, model: choice?.model });
  const raw = await waitForJobResult<AnalysisData>(job.jobId);
  return normalizeAnalysisData(raw);
}

export interface FetchDiagramOptions {
  context?: string;
  projectId?: string;
  // Repair-режим: чинить текущий код по ошибке, а не генерировать заново.
  mode?: "generate" | "repair";
  currentCode?: string;
  renderError?: string;
  currentSpec?: string;
  validationErrors?: string;
  // «С нуля»: в обход кэша генерации и прежней модели архитектуры (ADR-042).
  fresh?: boolean;
  // Модель из окна выбора (null/пусто — по умолчанию).
  choice?: ModelChoice;
  // C3: сервис, который раскрыть, и пересборка его компонентов.
  container?: string;
  rebuildComponents?: boolean;
}

export async function fetchDiagram(type: string, requirements: string, opts?: FetchDiagramOptions | string, projectId?: string): Promise<C4Diagram> {
  const o: FetchDiagramOptions = typeof opts === "string" ? { context: opts, projectId } : (opts ?? {});
  const job = await createAnalysisJob("diagram", {
    type, requirements,
    context: o.context,
    projectId: o.projectId,
    mode: o.mode,
    currentCode: o.currentCode,
    renderError: o.renderError,
    currentSpec: o.currentSpec,
    validationErrors: o.validationErrors,
    fresh: o.fresh,
    provider: o.choice?.provider,
    model: o.choice?.model,
    container: o.container,
    rebuildComponents: o.rebuildComponents,
  });
  const raw = await waitForJobResult<C4Diagram>(job.jobId);
  return raw
    ? { pumlCode: raw.pumlCode || "", openapiSpec: raw.openapiSpec || "", summary: raw.summary || "", source: raw.source, provenance: raw.provenance, proposal: raw.proposal }
    : { pumlCode: "", openapiSpec: "", summary: "" };
}

const DARK_SKINPARAMS = `
skinparam BackgroundColor #111827
skinparam ArrowColor #ffffff
skinparam ArrowTextColor #94a3b8
skinparam PersonBackgroundColor #0e7490
skinparam PersonBorderColor #22d3ee
skinparam PersonFontColor #cffafe
skinparam SystemBackgroundColor #b45309
skinparam SystemBorderColor #f59e0b
skinparam SystemFontColor #fef3c7
skinparam ContainerBackgroundColor #065f46
skinparam ContainerBorderColor #34d399
skinparam ContainerFontColor #d1fae5
skinparam ComponentBackgroundColor #1d4ed8
skinparam ComponentBorderColor #3b82f6
skinparam ComponentFontColor #dbeafe
skinparam DatabaseBackgroundColor #5b21b6
skinparam DatabaseBorderColor #8b5cf6
skinparam DatabaseFontColor #e9d5ff
skinparam QueueBackgroundColor #be185d
skinparam QueueBorderColor #ec4899
skinparam QueueFontColor #fce7f3
skinparam ExternalPersonBackgroundColor #374151
skinparam ExternalPersonBorderColor #6b7280
skinparam ExternalPersonFontColor #d1d5db
skinparam ExternalSystemBackgroundColor #374151
skinparam ExternalSystemBorderColor #6b7280
skinparam ExternalSystemFontColor #d1d5db
skinparam ExternalContainerBackgroundColor #374151
skinparam ExternalContainerBorderColor #6b7280
skinparam ExternalContainerFontColor #d1d5db
skinparam ExternalComponentBackgroundColor #374151
skinparam ExternalComponentBorderColor #6b7280
skinparam ExternalComponentFontColor #d1d5db
skinparam BoundaryBackgroundColor #1e293b
skinparam BoundaryBorderColor #475569
skinparam BoundaryFontColor #94a3b8
skinparam NodeBackgroundColor #1e293b
skinparam NodeBorderColor #475569
skinparam NodeFontColor #cbd5e1
skinparam DeploymentNodeBackgroundColor #1e293b
skinparam DeploymentNodeBorderColor #475569
skinparam DeploymentNodeFontColor #cbd5e1
skinparam ParticipantBackgroundColor #1e293b
skinparam ParticipantBorderColor #475569
skinparam ParticipantFontColor #e2e8f0
skinparam ActorBackgroundColor #1e293b
skinparam ActorBorderColor #475569
skinparam ActorFontColor #e2e8f0
skinparam LifeLineBorderColor #64748b
skinparam LifeLineBackgroundColor #1e293b
skinparam CollectionsBackgroundColor #1e293b
skinparam CollectionsBorderColor #475569
skinparam CollectionsFontColor #e2e8f0
skinparam SequenceDividerBackgroundColor #374151
skinparam SequenceDividerFontColor #e2e8f0
skinparam SequenceDividerBorderColor #64748b
skinparam NoteBackgroundColor #1e293b
skinparam NoteBorderColor #475569
skinparam NoteFontColor #e2e8f0
skinparam PartitionBackgroundColor #1e293b
skinparam PartitionBorderColor #475569
skinparam PartitionFontColor #e2e8f0
skinparam RectangleBackgroundColor #1e293b
skinparam RectangleBorderColor #475569
skinparam RectangleFontColor #e2e8f0
skinparam DefaultFontColor #e8eaed
skinparam TitleFontColor #f5f7fa
skinparam LegendFontColor #e2e8f0
skinparam LegendBackgroundColor #1e293b
skinparam CaptionFontColor #94a3b8
skinparam HeaderFontColor #94a3b8
skinparam FooterFontColor #94a3b8
skinparam HyperlinkColor #7aa2ff
skinparam StereotypeFontColor #94a3b8
skinparam StateBackgroundColor #1e293b
skinparam StateBorderColor #475569
skinparam StateFontColor #e2e8f0
skinparam StateAttributeFontColor #94a3b8
skinparam ActivityBackgroundColor #1e293b
skinparam ActivityBorderColor #475569
skinparam ActivityFontColor #e2e8f0
skinparam ActivityBarColor #22d3ee
skinparam ClassBackgroundColor #1e293b
skinparam ClassBorderColor #475569
skinparam ClassFontColor #e2e8f0
skinparam ClassAttributeFontColor #94a3b8
skinparam ObjectBackgroundColor #1e293b
skinparam ObjectBorderColor #475569
skinparam ObjectFontColor #e2e8f0
skinparam ObjectAttributeFontColor #94a3b8
skinparam ObjectStereotypeFontColor #94a3b8
skinparam CardBackgroundColor #1e293b
skinparam CardBorderColor #475569
skinparam CardFontColor #e2e8f0
skinparam PackageBackgroundColor #1e293b
skinparam PackageBorderColor #475569
skinparam PackageFontColor #e2e8f0
skinparam ArtifactBackgroundColor #1e293b
skinparam ArtifactBorderColor #475569
skinparam ArtifactFontColor #e2e8f0
skinparam EntityBackgroundColor #1e293b
skinparam EntityBorderColor #475569
skinparam EntityFontColor #e2e8f0
skinparam SequenceBoxBackgroundColor #1e293b
skinparam SequenceBoxBorderColor #475569
skinparam SequenceBoxFontColor #e2e8f0
skinparam SequenceStereotypeFontColor #94a3b8
skinparam SequenceGroupBorderColor #475569
skinparam SequenceGroupBackgroundColor #1e293b
skinparam SequenceReferenceBorderColor #475569
skinparam SequenceReferenceBackgroundColor #1e293b
skinparam MinClassWidth 200
skinparam ranksep 150
skinparam nodesep 100
`;

const LIGHT_SKINPARAMS = `
skinparam BackgroundColor #ffffff
skinparam ArrowColor #64748b
skinparam ArrowTextColor #64748b
skinparam PersonBackgroundColor #0e7490
skinparam PersonBorderColor #06b6d4
skinparam PersonFontColor #ffffff
skinparam SystemBackgroundColor #b45309
skinparam SystemBorderColor #f59e0b
skinparam SystemFontColor #ffffff
skinparam ContainerBackgroundColor #047857
skinparam ContainerBorderColor #34d399
skinparam ContainerFontColor #ffffff
skinparam ComponentBackgroundColor #1d4ed8
skinparam ComponentBorderColor #3b82f6
skinparam ComponentFontColor #ffffff
skinparam DatabaseBackgroundColor #6d28d9
skinparam DatabaseBorderColor #8b5cf6
skinparam DatabaseFontColor #ffffff
skinparam QueueBackgroundColor #be185d
skinparam QueueBorderColor #ec4899
skinparam QueueFontColor #ffffff
skinparam ExternalPersonBackgroundColor #6b7280
skinparam ExternalPersonBorderColor #9ca3af
skinparam ExternalPersonFontColor #ffffff
skinparam ExternalSystemBackgroundColor #6b7280
skinparam ExternalSystemBorderColor #9ca3af
skinparam ExternalSystemFontColor #ffffff
skinparam ExternalContainerBackgroundColor #6b7280
skinparam ExternalContainerBorderColor #9ca3af
skinparam ExternalContainerFontColor #ffffff
skinparam ExternalComponentBackgroundColor #6b7280
skinparam ExternalComponentBorderColor #9ca3af
skinparam ExternalComponentFontColor #ffffff
skinparam BoundaryBackgroundColor #f8fafc
skinparam BoundaryBorderColor #94a3b8
skinparam BoundaryFontColor #64748b
skinparam NodeBackgroundColor #f1f5f9
skinparam NodeBorderColor #cbd5e1
skinparam NodeFontColor #334155
skinparam DeploymentNodeBackgroundColor #f1f5f9
skinparam DeploymentNodeBorderColor #cbd5e1
skinparam DeploymentNodeFontColor #334155
skinparam ParticipantBackgroundColor #f1f5f9
skinparam ParticipantBorderColor #94a3b8
skinparam ParticipantFontColor #334155
skinparam ActorBackgroundColor #f1f5f9
skinparam ActorBorderColor #94a3b8
skinparam ActorFontColor #334155
skinparam LifeLineBorderColor #64748b
skinparam LifeLineBackgroundColor #f1f5f9
skinparam CollectionsBackgroundColor #f1f5f9
skinparam CollectionsBorderColor #94a3b8
skinparam CollectionsFontColor #334155
skinparam SequenceDividerBackgroundColor #e2e8f0
skinparam SequenceDividerFontColor #334155
skinparam SequenceDividerBorderColor #64748b
skinparam NoteBackgroundColor #fef9c3
skinparam NoteBorderColor #eab308
skinparam NoteFontColor #1e293b
skinparam PartitionBackgroundColor #fafafa
skinparam PartitionBorderColor #e2e8f0
skinparam PartitionFontColor #334155
skinparam RectangleBackgroundColor #fafafa
skinparam RectangleBorderColor #e2e8f0
skinparam RectangleFontColor #334155
skinparam DefaultFontColor #1a1d21
skinparam TitleFontColor #1a1d21
skinparam LegendFontColor #334155
skinparam LegendBackgroundColor #ffffff
skinparam CaptionFontColor #64748b
skinparam HeaderFontColor #64748b
skinparam FooterFontColor #64748b
skinparam HyperlinkColor #2f5fdb
skinparam StereotypeFontColor #64748b
skinparam StateBackgroundColor #f1f5f9
skinparam StateBorderColor #94a3b8
skinparam StateFontColor #1a1d21
skinparam StateAttributeFontColor #64748b
skinparam ActivityBackgroundColor #f1f5f9
skinparam ActivityBorderColor #94a3b8
skinparam ActivityFontColor #1a1d21
skinparam ActivityBarColor #06b6d4
skinparam ClassBackgroundColor #f1f5f9
skinparam ClassBorderColor #94a3b8
skinparam ClassFontColor #1a1d21
skinparam ClassAttributeFontColor #64748b
skinparam ObjectBackgroundColor #f1f5f9
skinparam ObjectBorderColor #94a3b8
skinparam ObjectFontColor #1a1d21
skinparam ObjectAttributeFontColor #64748b
skinparam ObjectStereotypeFontColor #64748b
skinparam CardBackgroundColor #ffffff
skinparam CardBorderColor #cbd5e1
skinparam CardFontColor #1a1d21
skinparam PackageBackgroundColor #f1f5f9
skinparam PackageBorderColor #94a3b8
skinparam PackageFontColor #1a1d21
skinparam ArtifactBackgroundColor #f1f5f9
skinparam ArtifactBorderColor #94a3b8
skinparam ArtifactFontColor #1a1d21
skinparam EntityBackgroundColor #f1f5f9
skinparam EntityBorderColor #94a3b8
skinparam EntityFontColor #1a1d21
skinparam SequenceBoxBackgroundColor #f1f5f9
skinparam SequenceBoxBorderColor #94a3b8
skinparam SequenceBoxFontColor #1a1d21
skinparam SequenceStereotypeFontColor #64748b
skinparam SequenceGroupBorderColor #94a3b8
skinparam SequenceGroupBackgroundColor #f1f5f9
skinparam SequenceReferenceBorderColor #94a3b8
skinparam SequenceReferenceBackgroundColor #f1f5f9
skinparam MinClassWidth 200
skinparam ranksep 150
skinparam nodesep 100
`;

function injectThemeSkinparams(code: string, theme: string): string {
  if (theme === 'dark') return code.replace(/@startuml/, `@startuml${DARK_SKINPARAMS}`);
  if (theme === 'light') return code.replace(/@startuml/, `@startuml${LIGHT_SKINPARAMS}`);
  return code;
}

function makeSvgResponsive(svg: string): string {
  let idx = 0;
  let strippedW = '0', strippedH = '0';
  const result = svg.replace(/(<svg)\s([^>]*)(>)/gi, (_match, open, attrs, close) => {
    const wMatch = /\s*width="([^"]*)"/i.exec(attrs);
    const hMatch = /\s*height="([^"]*)"/i.exec(attrs);
    const cleaned = attrs
      .replace(/\s*width="[^"]*"/gi, "")
      .replace(/\s*height="[^"]*"/gi, "")
      .replace(/\s*style="[^"]*"/gi, "")
      .replace(/\s*preserveAspectRatio="[^"]*"/gi, "");
    idx++;
    if (idx === 1) {
      if (wMatch) strippedW = wMatch[1].replace('px', '');
      if (hMatch) strippedH = hMatch[1].replace('px', '');
      return `${open} preserveAspectRatio="xMidYMid meet" style="width:100%;height:auto;display:block" ${cleaned}${close}`;
    }
    return `${open} ${cleaned}${close}`;
  });
  // Ensure viewBox exists; if stripped, inject from original width/height
  if (!result.includes('viewBox=') && strippedW !== '0' && strippedH !== '0') {
    return result.replace(/(<svg)(\s[^>]*)(>)/i,
      `$1 viewBox="0 0 ${parseFloat(strippedW)} ${parseFloat(strippedH)}"$2$3`);
  }
  return result;
}

export async function renderPuml(code: string, theme = 'dark'): Promise<string> {
  const res = await request<{ svg: string; error?: string }>("/api/render-puml", {
    method: "POST",
    body: JSON.stringify({ code: injectThemeSkinparams(code, theme) }),
  });
  if (res.error) throw new Error(res.error);
  return res.svg ? makeSvgResponsive(res.svg) : "";
}

export async function fetchNormativeTasks(): Promise<NormativeTask[]> {
  return request<NormativeTask[]>("/api/normative-tasks");
}

export async function fetchFCCHealth(): Promise<FCCHealthResponse> {
  return request<FCCHealthResponse>("/api/fcc/health");
}

export async function fetchFCCProviders(): Promise<ProviderInfo[]> {
  return request<ProviderInfo[]>("/api/fcc/providers");
}

export async function fetchFCCSkills(): Promise<SkillInfo[]> {
  return request<SkillInfo[]>("/api/fcc/skills");
}

export interface FCCModelEntry {
  id: string;
  object: string;
}

export interface FCCModelsResponse {
  data: FCCModelEntry[];
}

export async function fetchFCCModels(): Promise<FCCModelEntry[]> {
  const res = await request<FCCModelsResponse>("/api/fcc/v1/models");
  return res.data || [];
}

export async function updateProvider(name: string, data: { apiKey?: string; model?: string; baseUrl?: string; enabled?: boolean; apiKind?: string }): Promise<void> {
  await request(`/api/fcc/providers/${name}`, {
    method: "PATCH",
    body: JSON.stringify(data),
  });
}

export async function createProvider(data: { name: string; baseUrl: string; model: string; apiKey: string; enabled: boolean; apiKind?: string }): Promise<void> {
  await request("/api/fcc/providers", {
    method: "POST",
    body: JSON.stringify(data),
  });
}

export async function deleteProvider(name: string): Promise<void> {
  await request(`/api/fcc/providers/${encodeURIComponent(name)}`, {
    method: "DELETE",
  });
}

export interface ProviderTestResult {
  ok: boolean;
  model?: string;
  latencyMs?: number;
  error?: string;
}

export async function testProvider(name: string): Promise<ProviderTestResult> {
  return request<ProviderTestResult>(`/api/fcc/providers/${encodeURIComponent(name)}/test`, {
    method: "POST",
  });
}

// ===== Vault: per-user API-ключи (плейнтекст наружу не возвращается) =====

export interface VaultEntry {
  owner?: string;
  provider: string;
  model?: string;
  last4: string;
  shared?: boolean;
  updated_at?: string;
}

export interface AdminUserInfo {
  email: string;
  role: string;
  created_at?: string;
  last_login_at?: string | null;
}

export async function fetchAdminUsers(): Promise<AdminUserInfo[]> {
  return request<AdminUserInfo[]>("/api/admin/users");
}

export async function addUsersToWhitelist(emails: string[], role?: string): Promise<{ added: number; total: number }> {
  return request<{ added: number; total: number }>("/api/admin/users", {
    method: "POST",
    body: JSON.stringify({ emails, role }),
  });
}

export async function setUserRole(email: string, role: string): Promise<void> {
  await request(`/api/admin/users/${encodeURIComponent(email)}`, {
    method: "PATCH",
    body: JSON.stringify({ role }),
  });
}

export async function deleteUserAccess(email: string): Promise<void> {
  await request(`/api/admin/users/${encodeURIComponent(email)}`, {
    method: "DELETE",
  });
}

export interface RoleJournalEntry {
  actor: string;
  email: string;
  old_role: string;
  new_role: string;
  created_at: string;
}

export async function fetchRoleJournal(): Promise<RoleJournalEntry[]> {
  return request<RoleJournalEntry[]>("/api/admin/roles/journal");
}

export async function fetchMyVaultKeys(): Promise<VaultEntry[]> {
  return request<VaultEntry[]>("/api/vault/keys");
}

// Общие (shared) модели — открыто любому viewer+ (GET открыт в routes.go).
export async function fetchVaultShared(): Promise<VaultEntry[]> {
  return request<VaultEntry[]>("/api/vault/shared/list");
}

export async function saveVaultKey(provider: string, apiKey: string, model?: string): Promise<void> {
  await request(`/api/vault/keys/${encodeURIComponent(provider)}`, {
    method: "PUT",
    body: JSON.stringify({ apiKey, model }),
  });
}

export async function deleteVaultKey(provider: string): Promise<void> {
  await request(`/api/vault/keys/${encodeURIComponent(provider)}`, { method: "DELETE" });
}

export async function fetchAdminVault(): Promise<{ entries: VaultEntry[] }> {
  return request<{ entries: VaultEntry[] }>("/api/admin/vault");
}

// owner="" (глобальный владелец) нельзя передать сегментом пути URL:
// "/api/admin/vault//provider" не парсится — backend ждёт сентинел "global".
const vaultOwnerParam = (owner: string) => (owner === "" ? "global" : owner);

export async function adminSetVaultKey(owner: string, provider: string, apiKey: string, model?: string): Promise<{ status: string; last4: string }> {
  return request<{ status: string; last4: string }>(`/api/admin/vault/${encodeURIComponent(vaultOwnerParam(owner))}/${encodeURIComponent(provider)}`, {
    method: "PUT",
    body: JSON.stringify({ apiKey, model }),
  });
}

export async function adminDeleteVaultKey(owner: string, provider: string): Promise<void> {
  await request(`/api/admin/vault/${encodeURIComponent(vaultOwnerParam(owner))}/${encodeURIComponent(provider)}`, { method: "DELETE" });
}

// PATCH /api/admin/vault/{owner}/{provider} — сменить shared-флаг у любой модели
// (любой владелец, в т.ч. глобальный owner=""). Тело: {model, shared}.
export async function adminSetVaultShared(owner: string, provider: string, model: string, shared: boolean): Promise<void> {
  await request(`/api/admin/vault/${encodeURIComponent(vaultOwnerParam(owner))}/${encodeURIComponent(provider)}`, {
    method: "PATCH",
    body: JSON.stringify({ model, shared }),
  });
}

export async function toggleSkill(name: string, enabled: boolean): Promise<void> {
  await request(`/api/fcc/skills/${name}`, {
    method: "PATCH",
    body: JSON.stringify({ enabled }),
  });
}

export async function createSkill(name: string, body: string): Promise<void> {
  await request("/api/fcc/skills", {
    method: "POST",
    body: JSON.stringify({ name, body }),
  });
}

export interface SkillContent {
  name: string;
  body: string;
}

export async function getSkill(name: string): Promise<SkillContent> {
  return request<SkillContent>(`/api/fcc/skills/${name}`);
}

export async function updateSkill(name: string, body: string): Promise<void> {
  await request(`/api/fcc/skills/${name}`, {
    method: "PUT",
    body: JSON.stringify({ body }),
  });
}

export interface MCPServerEntry {
  name: string;
  url?: string;
  enabled?: boolean;
  config?: {
    command: string;
    args: string[];
    env: Record<string, string>;
  };
}

export async function fetchMCPServers(): Promise<MCPServerEntry[]> {
  return request<MCPServerEntry[]>("/api/fcc/mcp");
}

export async function createMCPServer(entry: MCPServerEntry): Promise<void> {
  await request("/api/fcc/mcp", {
    method: "POST",
    body: JSON.stringify(entry),
  });
}

export async function deleteMCPServer(name: string): Promise<void> {
  await request(`/api/fcc/mcp/${name}`, {
    method: "DELETE",
  });
}

export async function updateMCPServer(name: string, entry: MCPServerEntry): Promise<void> {
  await request(`/api/fcc/mcp/${name}`, {
    method: "PUT",
    body: JSON.stringify(entry),
  });
}

export async function toggleMCPServer(name: string, enabled: boolean): Promise<void> {
  await request(`/api/fcc/mcp/${name}`, {
    method: "PATCH",
    body: JSON.stringify({ enabled }),
  });
}

export async function sendFCCMessage(model: string, messages: { role: string; content: string }[], tools?: { name: string; description: string }[], sessionId?: string, context?: { page: string; projectName: string; diagramTab?: string; diagramView?: string; mlDoc?: string }): Promise<FCCMessageResponse> {
  return request<FCCMessageResponse>("/api/fcc/v1/messages", {
    method: "POST",
    body: JSON.stringify({ model, messages, tools, max_tokens: 4096, session_id: sessionId, context }),
  });
}

// --- Agent threads ---

export interface AgentThreadConfig {
  provider: string;
  model: string;
  modelOwner?: string;
  skillNames: string[];
  mcpNames: string[];
  claudeMdPaths: string[];
  projectIds: string[];
}

export interface AgentThread {
  id: string;
  title: string;
  provider: string;
  model: string;
  modelOwner?: string;
  skillNames: string[];
  mcpNames: string[];
  claudeMdPaths: string[];
  projectIds: string[];
  createdAt: string;
  updatedAt: string;
}

export interface AgentMessageDB {
  id: number;
  sessionId: string;
  role: "user" | "assistant" | "tool";
  content: string;
  model?: string;
  tokensIn?: number;
  tokensOut?: number;
  createdAt: string;
}

export interface AgentThreadDetail {
  session: AgentThread;
  messages: AgentMessageDB[];
}

export interface ClaudeMdFile {
  name: string;
  size: number;
}

export async function listAgentThreads(): Promise<AgentThread[]> {
  return request<AgentThread[]>("/api/agent/sessions");
}

export async function createAgentThread(title?: string): Promise<AgentThread> {
  return request<AgentThread>("/api/agent/sessions", {
    method: "POST",
    body: JSON.stringify({ title: title || "" }),
  });
}

export async function getAgentThread(id: string): Promise<AgentThreadDetail> {
  return request<AgentThreadDetail>(`/api/agent/sessions/${id}`);
}

export async function updateAgentThread(id: string, patch: Partial<AgentThreadConfig> & { title?: string }): Promise<AgentThread> {
  return request<AgentThread>(`/api/agent/sessions/${id}`, {
    method: "PATCH",
    body: JSON.stringify(patch),
  });
}

export async function deleteAgentThread(id: string): Promise<void> {
  await request(`/api/agent/sessions/${id}`, { method: "DELETE" });
}

export async function addAgentMessage(id: string, msg: { role: "user" | "assistant"; content: string; model?: string; tokensIn?: number; tokensOut?: number }): Promise<AgentMessageDB> {
  return request<AgentMessageDB>(`/api/agent/sessions/${id}`, {
    method: "POST",
    body: JSON.stringify(msg),
  });
}

export async function listClaudeMdFiles(): Promise<ClaudeMdFile[]> {
  return request<ClaudeMdFile[]>("/api/agent/claude-md");
}

export async function getClaudeMdFile(path: string): Promise<{ name: string; body: string }> {
  return request<{ name: string; body: string }>(`/api/agent/claude-md/${encodeURIComponent(path)}`);
}

export async function saveClaudeMdFile(path: string, body: string): Promise<void> {
  await request(`/api/agent/claude-md/${encodeURIComponent(path)}`, {
    method: "PUT",
    body: JSON.stringify({ body }),
  });
}

export async function deleteClaudeMdFile(path: string): Promise<void> {
  await request(`/api/agent/claude-md/${encodeURIComponent(path)}`, { method: "DELETE" });
}

export async function fetchFrictionConfig(): Promise<FrictionConfig> {
  return request<FrictionConfig>("/api/friction-config");
}

export async function saveFrictionConfig(cfg: FrictionConfig): Promise<void> {
  await request("/api/friction-config/update", {
    method: "POST",
    body: JSON.stringify(cfg),
  });
}

// --- Monitoring ---

/** Статус observability-стека (какие iframe-дашборды доступны). */
export async function fetchMonitoringStatus(): Promise<MonitoringStatus> {
  return request<MonitoringStatus>("/api/monitoring/status");
}

/** Последние AI-job из БД (для панели Jobs во вкладке «Мониторинг»). */
export async function fetchRecentJobs(limit = 50): Promise<RecentJob[]> {
  return request<RecentJob[]>(`/api/admin/jobs/recent?limit=${limit}`);
}

export interface ConsistencyFinding {
  category: string;
  severity: string;
  message: string;
  location?: string;
  suggestion?: string;
}

export interface QualityComponent {
  key: string;
  title: string;
  value: number;
  num?: number;
  den?: number;
  weight: number;
  applicable: boolean;
  misses?: string[];
}

export interface QualityDimension {
  key: string;
  title: string;
  value: number;
  weight: number;
  applicable: boolean;
  components: QualityComponent[];
}

/** Метрика качества Q (ADR-039): 0..100, вердикт pass|warn|fail|blocked|insufficient. */
export interface QualityReport {
  version: string;
  q: number;
  verdict: string;
  dimensions: QualityDimension[];
  violations?: string[];
}

export interface ConsistencyReport {
  score: number;
  verdict: string;
  findings: ConsistencyFinding[];
  quality?: QualityReport | null;
}

export interface ConsistencyHistoryItem {
  id: string;
  score: number;
  verdict: string;
  findings: ConsistencyFinding[];
  createdAt: string;
  quality?: QualityReport | null;
}

/** Проверка консистентности артефактов проекта (метрика дрейфа). */
export async function checkConsistency(projectId?: string): Promise<ConsistencyReport> {
  return request<ConsistencyReport>("/api/consistency/check", {
    method: "POST",
    body: JSON.stringify({ projectId: projectId ?? "" }),
  });
}

/** История отчётов консистентности проекта (новые сверху). */
export async function fetchConsistencyHistory(projectId: string): Promise<ConsistencyHistoryItem[]> {
  const res = await request<{ reports: ConsistencyHistoryItem[] }>(
    `/api/consistency/history?projectId=${encodeURIComponent(projectId)}`
  );
  return res.reports ?? [];
}

// --- Stability: generation runs & drift (ADR-039, ADR-050) ---

export interface DriftComponent {
  key: string;
  title: string;
  similarity: number;
  weight: number;
  applicable: boolean;
  countA?: number;
  countB?: number;
  matched?: number;
  onlyA?: string[];
  onlyB?: string[];
}

export interface DriftSection {
  drift: number;
  applicable: boolean;
  components: DriftComponent[];
}

/** Дрейф D между двумя генерациями: 0 — идентичны, verdict excellent|ok|warn|alarm|insufficient. */
export interface DriftReport {
  version: string;
  drift: number;
  stability: number;
  verdict: string;
  sameInputs?: boolean;
  hoursA: number;
  hoursB: number;
  hoursDeltaPct: number;
  arch: DriftSection;
  wbs: DriftSection;
}

export interface RunDriftSummary {
  prevRunId: string;
  drift: number;
  verdict: string;
  hoursDeltaPct: number;
  inputsChanged?: string[];
}

export interface GenerationRun {
  id: string;
  kind: string;
  fresh: boolean;
  fingerprint: {
    prdHash: string;
    promptVersion: string;
    routes: Record<string, string>;
    normsHash?: string;
    pipeline: string;
  };
  quality?: QualityReport | null;
  driftPrev?: RunDriftSummary | null;
  createdAt: string;
}

export interface RunsDriftResult {
  drift: DriftReport;
  qualityA: QualityReport | null;
  qualityB: QualityReport | null;
  inputsChanged?: string[];
}

/** История генераций проекта (новые сверху, до 100). */
export async function fetchGenerationRuns(projectId: string): Promise<GenerationRun[]> {
  const res = await request<{ runs: GenerationRun[] }>(
    `/api/generation-runs?projectId=${encodeURIComponent(projectId)}`
  );
  return res.runs ?? [];
}

/** Дрейф между двумя прогонами истории (A — старый, B — новый). */
export async function fetchRunsDrift(runA: string, runB: string): Promise<RunsDriftResult> {
  return request<RunsDriftResult>("/api/drift", {
    method: "POST",
    body: JSON.stringify({ runA, runB }),
  });
}

// --- Projects ---

export interface ProjectListItem {
  id: string;
  author: string;
  /** Имя архитектора с формы запуска анализа (author — email). */
  architect?: string;
  title: string;
  requirements: string;
  created_at: string;
  updated_at: string;
  archived: boolean;
  favorite: boolean;
  /** Компактный подтверждённый сервером статус артефактов для карточки списка. */
  summary?: {
    prdReady: boolean;
    diagramsReady: number;
    diagramsTotal: number;
    wbsReady: boolean;
    openRisks: number;
    backgroundJob?: "queued" | "running";
    backgroundType?: string;
    mlDelivery?: "unchecked" | "stale" | "estimate" | "approved";
  };
}

export interface ProjectFull extends ProjectListItem {
  result: AnalysisData | null;
}

export async function listProjects(scope: "all" | "mine" | "favorites" | "archived" = "all"): Promise<ProjectListItem[]> {
  return request<ProjectListItem[]>(`/api/projects?scope=${scope}`);
}

export async function setProjectFavorite(id: string, value: boolean): Promise<void> {
  await request(`/api/projects/${id}/favorite`, { method: "PUT", body: JSON.stringify({ value }) });
}

export async function setProjectArchived(id: string, value: boolean): Promise<void> {
  await request(`/api/projects/${id}/archive`, { method: "PUT", body: JSON.stringify({ value }) });
}

export async function saveProject(title: string, requirements: string, result?: AnalysisData | null, architect?: string): Promise<{ id: string }> {
  return request<{ id: string }>("/api/projects", {
    method: "POST",
    body: JSON.stringify({ title, requirements, result, architect }),
  });
}

export async function getProject(id: string): Promise<ProjectFull> {
  return request<ProjectFull>(`/api/projects/${id}`);
}

export async function updateProject(id: string, title: string, requirements: string, result?: AnalysisData | null): Promise<void> {
  await request(`/api/projects/${id}`, {
    method: "PUT",
    body: JSON.stringify({ title, requirements, result }),
  });
}

// Копия проекта на сервере: требования, анализ, схемы и WBS; без связей с Долей
// и GitLab. Название — «Копия — …», автор — текущий пользователь.
export async function copyProject(id: string): Promise<{ id: string; title: string }> {
  return request<{ id: string; title: string }>(`/api/projects/${id}/copy`, { method: "POST" });
}

export async function deleteProject(id: string): Promise<void> {
  await request(`/api/projects/${id}`, {
    method: "DELETE",
  });
}

export async function writeFile(path: string, content: string): Promise<void> {
  await request("/api/tools/write-file", {
    method: "POST",
    body: JSON.stringify({ path, content }),
  });
}

export async function createDir(path: string): Promise<void> {
  await request("/api/tools/create-dir", {
    method: "POST",
    body: JSON.stringify({ path }),
  });
}

export async function renameFile(from: string, to: string): Promise<void> {
  await request("/api/tools/rename", {
    method: "POST",
    body: JSON.stringify({ from, to }),
  });
}

export async function deleteFile(path: string): Promise<void> {
  await request("/api/tools/delete", {
    method: "POST",
    body: JSON.stringify({ path }),
  });
}
