// Клиент API ML Delivery Pipeline проекта: флаг DS-части и тред Opportunity из Rocket Chat.

export interface MLDeliveryState {
  version: number;
  hasDS: boolean;
  threadUrl?: string;
  threadId?: string;
  threadTitle?: string;
  threadMessages?: number;
  threadFetchedAt?: string;
  notes?: string;
  factsCount?: number;
  factsAt?: string;
  docsVersion?: number;
  docsAt?: string;
  docsStatus?: "" | "draft" | "in_review" | "approved";
  reviewStartedAt?: string;
  audit?: { version: number; status: "pass" | "fail" | "inconclusive"; at: string; error?: string; findings: { check: string; message: string; evidence: { doc: string; quote: string }[] }[] };
  stale?: boolean;
  estimateReview?: { by: string; at: string; version: number };
  dsTasks?: { proposalAt?: string; proposalVersion?: number; basis?: "approved" | "draft"; appliedAt?: string; appliedBy?: string };
  estimateBefore?: EstimateSnapshot;
  carriedFrom?: string;
  openTbd?: number;
  approval?: { by: string; at: string; version: number };
  wiki?: { parentId: string; parentTitle: string; parentUrl?: string; folderUrl?: string; docs?: Record<string, { id: string; url?: string }>; publishedAt?: string; publishedVersion?: number; publishedBy?: string };
  updatedBy?: string;
  updatedAt?: string;
}

export interface MLDeliveryResponse {
  state: MLDeliveryState;
  rocketChatEnabled: boolean;
  wikiPublished?: number;
  wikiError?: string;
  passportFacts?: number;
  passportNote?: string;
  thread?: { title: string; messages: number; chars: number };
}

export interface EstimateSnapshot { at: string; fullHours: number; aiHours: number; tasks: number }
export interface DSTask { id?: string; storyId?: string; newStory?: string; name: string; description?: string; hours: number; role?: string; mlRef: string; rationale?: string }
export interface DSExisting { id: string; storyId: string; name: string; hours: number; role?: string; mlRef: string }
export interface DSChange { kind: "add" | "change" | "remove"; key: string; task?: DSTask; before?: DSExisting; manual?: boolean }
export interface DSProposal { basis: "approved" | "draft"; docsVersion: number; changes: DSChange[]; warnings?: string[]; skipped?: { name: string; duplicateOf: string }[]; removed?: { name: string; duplicateOf: string }[]; createdAt: string }
export interface DSEstimate { before?: EstimateSnapshot; after: EstimateSnapshot }
export interface DSTasksResponse { proposal: DSProposal | null; proposalStale: boolean; estimate: DSEstimate }

export interface MLFact { id: string; topic: string; statement: string; source: "prd" | "thread"; msgId?: string; line?: number; quote: string }
export interface MLTBD { doc: string; question: string; owner: string; impact: string }
export interface MLDoc { num: string; title: string; na?: boolean; naReason?: string; markdown?: string; tbd?: MLTBD[]; warnings?: string[]; generatedAt: string }
export interface MLArtifacts { facts: MLFact[]; docs: MLDoc[]; quality?: { facts: number; quotedFacts: number; quoteShare: number; trackedDocs: number; editedDocs: number; addedWords: number; removedWords: number; openTbd: number; closedTbd: number; reviewSeconds?: number } }

async function call<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, { headers: { "Content-Type": "application/json" }, ...init });
  const text = await res.text();
  const body = text ? JSON.parse(text) : {};
  if (!res.ok) throw new Error(body.error || `HTTP ${res.status}`);
  return body as T;
}

const base = (projectId: string) => `/api/projects/${encodeURIComponent(projectId)}/ml-delivery`;

export const mlDeliveryApi = {
  get: (projectId: string) => call<MLDeliveryResponse>(base(projectId)),
  update: (projectId: string, patch: { hasDS?: boolean; threadUrl?: string; notes?: string }) =>
    call<MLDeliveryResponse>(base(projectId), { method: "PUT", body: JSON.stringify(patch) }),
  fetchThread: (projectId: string, ref?: string) =>
    call<MLDeliveryResponse>(`${base(projectId)}/thread/fetch`, { method: "POST", body: JSON.stringify({ ref: ref ?? "" }) }),
  artifacts: (projectId: string) => call<MLArtifacts>(`${base(projectId)}/artifacts`),
  // Фоновые задачи: запуск возвращает jobId, результат ждём через waitForJobResult.
  startFacts: (projectId: string) =>
    call<{ jobId: string }>(`${base(projectId)}/facts`, { method: "POST", body: "{}" }),
  startDocs: (projectId: string, docs?: string[]) =>
    call<{ jobId: string }>(`${base(projectId)}/docs`, { method: "POST", body: JSON.stringify({ docs: docs ?? [] }) }),
  saveDoc: (projectId: string, num: string, markdown: string) =>
    call<{ state: MLDeliveryState; docs: MLDoc[] }>(`${base(projectId)}/docs/${num}`, { method: "PUT", body: JSON.stringify({ markdown }) }),
  approve: (projectId: string) => call<MLDeliveryResponse>(`${base(projectId)}/approve`, { method: "POST", body: "{}" }),
  review: (projectId: string) => call<MLDeliveryResponse>(`${base(projectId)}/review`, { method: "POST", body: "{}" }),
  startAudit: (projectId: string) => call<{ jobId: string }>(`${base(projectId)}/audit`, { method: "POST", body: "{}" }),
  startGaps: (projectId: string) => call<{ jobId: string }>(`${base(projectId)}/gaps`, { method: "POST", body: "{}" }),
  publish: (projectId: string, parentUrl?: string) =>
    call<MLDeliveryResponse>(`${base(projectId)}/publish`, { method: "POST", body: JSON.stringify({ parentUrl: parentUrl ?? "" }) }),
  reopen: (projectId: string) => call<MLDeliveryResponse>(`${base(projectId)}/reopen`, { method: "POST", body: "{}" }),
  tasks: (projectId: string) => call<DSTasksResponse>(`${base(projectId)}/tasks`),
  startTasks: (projectId: string) => call<{ jobId: string }>(`${base(projectId)}/tasks`, { method: "POST", body: "{}" }),
  applyTasks: (projectId: string, keys: string[]) =>
    call<{ applied: number; state: MLDeliveryState; estimate: DSEstimate }>(`${base(projectId)}/tasks/apply`, { method: "POST", body: JSON.stringify({ keys }) }),
  reviewEstimate: (projectId: string, on: boolean) =>
    call<MLDeliveryResponse>(`${base(projectId)}/tasks/${on ? "review" : "unreview"}`, { method: "POST", body: "{}" }),
};
