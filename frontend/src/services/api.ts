import { AnalysisData, TechMapping, C4Diagram } from "../types";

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
import { normalizeD2Code } from "../utils/d2Transform";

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
  if (!text) return null as unknown as T;
  try {
    return JSON.parse(text) as T;
  } catch (parseErr) {
    throw new Error(`invalid JSON response: ${text.slice(0, 200)}`);
  }
}

function normalizeD2CodeField(value: unknown): string {
  return typeof value === "string" ? normalizeD2Code(value) : "";
}

function normalizeC4Diagram(diagram: unknown): C4Diagram | undefined {
  if (!diagram || typeof diagram !== "object") return undefined;
  const d = diagram as Record<string, unknown>;
  return {
    d2Code: normalizeD2CodeField(d.d2Code),
    summary: typeof d.summary === "string" ? d.summary : "",
  };
}

function normalizeAnalysisData(raw: unknown): AnalysisData {
  if (!raw || typeof raw !== "object") {
    return { thoughts: [], d2Code: "", analysisSummary: "", presentationSlides: [], risks: [], unrecognizedTech: [] };
  }
  const d = raw as Record<string, unknown>;
  return {
    thoughts: Array.isArray(d.thoughts) ? d.thoughts : [],
    d2Code: normalizeD2CodeField(d.d2Code),
    analysisSummary: typeof d.analysisSummary === "string" ? d.analysisSummary : "",
    presentationSlides: Array.isArray(d.presentationSlides) ? d.presentationSlides : [],
    risks: Array.isArray(d.risks) ? d.risks : [],
    unrecognizedTech: Array.isArray(d.unrecognizedTech) ? d.unrecognizedTech : [],
    matchedTasks: Array.isArray(d.matchedTasks) ? d.matchedTasks : undefined,
    recipeSteps: Array.isArray(d.recipeSteps) ? d.recipeSteps : undefined,
    bddScenario: typeof d.bddScenario === "string" ? d.bddScenario : undefined,
    c1Context: normalizeC4Diagram(d.c1Context),
    c2Containers: normalizeC4Diagram(d.c2Containers),
    epics: Array.isArray(d.epics) ? d.epics : undefined,
    userStories: Array.isArray(d.userStories) ? d.userStories : undefined,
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
  return raw ? { d2Code: normalizeD2Code(raw.d2Code || ""), summary: raw.summary || "" } : { d2Code: "", summary: "" };
}

function makeSvgResponsive(svg: string): string {
  let idx = 0;
  return svg.replace(/(<svg)\s([^>]*)(>)/gi, (_match, open, attrs, close) => {
    const cleaned = attrs
      .replace(/\s*width="[^"]*"/gi, "")
      .replace(/\s*height="[^"]*"/gi, "")
      .replace(/\s*style="[^"]*"/gi, "");
    idx++;
    if (idx === 1) {
      return `${open} width="100%" height="100%" style="display:block;max-width:100%;max-height:100%" ${cleaned}${close}`;
    }
    return `${open} ${cleaned}${close}`;
  });
}

export async function renderD2(code: string): Promise<string> {
  const res = await request<{ svg: string }>("/api/render-d2", {
    method: "POST",
    body: JSON.stringify({ code }),
  });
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

export async function toggleProvider(name: string, enabled: boolean): Promise<void> {
  await request(`/api/fcc/providers/${name}`, {
    method: "PATCH",
    body: JSON.stringify({ enabled }),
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
