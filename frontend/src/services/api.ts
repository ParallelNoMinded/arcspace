import { AnalysisData, TechMapping, C4Diagram, FrictionConfig } from "../types";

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

export interface BDDRequest {
  normId: string;
  bdd: string;
  normTitle: string;
}

export interface BDDResponse {
  pass: boolean;
  logs: string[];
  bdd?: string;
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
}
export interface AIProvider {
  name: string;
  configured: boolean;
  model: string;
  lastError?: string;
  models: string[];
}

export interface AIStatusResponse {
  providers: AIProvider[];
  activeProvider: string | null;
  hasWorkingProvider: boolean;
}

export interface ToolInfo {
  name: string;
  description: string;
}

export interface SkillInfo {
  name: string;
  enabled: boolean;
  tools: ToolInfo[];
}

export interface ProviderInfo {
  name: string;
  baseUrl: string;
  model: string;
  hasKey: boolean;
  enabled: boolean;
  builtIn: boolean;
  keyHint?: string;
}

async function request<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || `HTTP ${res.status}`);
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
  return {
    pumlCode: toStr(d.pumlCode),
    summary: toStr(d.summary),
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

export async function analyze(requirements: string): Promise<AnalysisData> {
  const raw = await request<AnalysisData>("/api/analyze", {
    method: "POST",
    body: JSON.stringify({ requirements }),
  });
  return normalizeAnalysisData(raw);
}

export type SSEEvent = { event: string; data: unknown };

export async function* streamAnalyze(requirements: string): AsyncGenerator<SSEEvent> {
  const res = await fetch("/api/analyze/stream", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ requirements }),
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

export async function reAnalyze(requirements: string, techMappings: TechMapping[]): Promise<AnalysisData> {
  const raw = await request<AnalysisData>("/api/re-analyze", {
    method: "POST",
    body: JSON.stringify({ requirements, techMappings }),
  });
  return normalizeAnalysisData(raw);
}

export async function fetchDiagram(type: string, requirements: string, context?: string): Promise<C4Diagram> {
  const raw = await request<C4Diagram>(`/api/diagram/${type}`, {
    method: "POST",
    body: JSON.stringify({ requirements, context }),
  });
  return raw
    ? { pumlCode: raw.pumlCode || "", openapiSpec: raw.openapiSpec || "", summary: raw.summary || "" }
    : { pumlCode: "", openapiSpec: "", summary: "" };
}

const DARK_SKINPARAMS = `
skinparam BackgroundColor #1e1e1e
skinparam ArrowColor #ffffff
skinparam ArrowTextColor #ffffff
skinparam LifeLineBorderColor #ffffff
skinparam LifeLineBackgroundColor #2d3748
skinparam ParticipantBackgroundColor #2d2d2d
skinparam ParticipantBorderColor #555555
skinparam ParticipantFontColor #ffffff
skinparam ActorBackgroundColor #2d2d2d
skinparam ActorBorderColor #555555
skinparam ActorFontColor #ffffff
skinparam DatabaseBackgroundColor #2d2d2d
skinparam DatabaseBorderColor #555555
skinparam DatabaseFontColor #ffffff
skinparam CollectionsBackgroundColor #2d2d2d
skinparam CollectionsBorderColor #555555
skinparam CollectionsFontColor #ffffff
skinparam SequenceDividerBackgroundColor #333333
skinparam SequenceDividerFontColor #ffffff
skinparam SequenceDividerBorderColor #555555
skinparam DeploymentNodeBackgroundColor #2d2d2d
skinparam DeploymentNodeBorderColor #555555
skinparam DeploymentNodeFontColor #ffffff
skinparam BoundaryBackgroundColor #1e1e1e
skinparam BoundaryBorderColor #444444
skinparam BoundaryFontColor #ffffff
skinparam RectangleBackgroundColor #2d2d2d
skinparam RectangleBorderColor #555555
skinparam RectangleFontColor #ffffff
skinparam NoteBackgroundColor #2d2d2d
skinparam NoteBorderColor #555555
skinparam NoteFontColor #ffffff
skinparam SequenceGroupBorderColor #555555
skinparam SequenceGroupBackgroundColor #2a2a2a
skinparam SequenceReferenceBorderColor #555555
skinparam SequenceReferenceBackgroundColor #2a2a2a
skinparam PartitionBackgroundColor #252525
skinparam PartitionBorderColor #444444
skinparam PartitionFontColor #ffffff
skinparam MinClassWidth 200
skinparam ranksep 150
skinparam nodesep 100
`;

function injectThemeSkinparams(code: string, theme: string): string {
  if (theme !== 'dark') return code;
  return code.replace(/@startuml/, `@startuml${DARK_SKINPARAMS}`);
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

export async function toggleProvider(name: string, enabled: boolean): Promise<void> {
  await request(`/api/fcc/providers/${name}`, {
    method: "PATCH",
    body: JSON.stringify({ enabled }),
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

export interface MCPServerEntry {
  name: string;
  url?: string;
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

export async function evaluateBDD(req: BDDRequest): Promise<BDDResponse> {
  return request<BDDResponse>("/api/bdd/evaluate", {
    method: "POST",
    body: JSON.stringify(req),
  });
}

export async function sendFCCMessage(model: string, messages: { role: string; content: string }[], tools?: { name: string; description: string }[]): Promise<FCCMessageResponse> {
  return request<FCCMessageResponse>("/api/fcc/v1/messages", {
    method: "POST",
    body: JSON.stringify({ model, messages, tools, max_tokens: 4096 }),
  });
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

// --- Projects ---

export interface ProjectListItem {
  id: string;
  author: string;
  requirements: string;
  created_at: string;
  updated_at: string;
}

export interface ProjectFull extends ProjectListItem {
  result: AnalysisData | null;
}

export async function listProjects(): Promise<ProjectListItem[]> {
  return request<ProjectListItem[]>("/api/projects");
}

export async function saveProject(author: string, requirements: string, result?: AnalysisData | null): Promise<{ id: string }> {
  return request<{ id: string }>("/api/projects/save", {
    method: "POST",
    body: JSON.stringify({ author, requirements, result }),
  });
}

export async function getProject(id: string): Promise<ProjectFull> {
  return request<ProjectFull>(`/api/projects/${id}`);
}

export async function updateProject(id: string, author: string, requirements: string, result?: AnalysisData | null): Promise<void> {
  await request(`/api/projects/${id}`, {
    method: "PUT",
    body: JSON.stringify({ author, requirements, result }),
  });
}

export async function deleteProject(id: string): Promise<void> {
  await request(`/api/projects/${id}`, {
    method: "DELETE",
  });
}
