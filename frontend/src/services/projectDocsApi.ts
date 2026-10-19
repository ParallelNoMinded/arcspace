const BASE = "/api/projects";

export interface DocsIntegration {
  linked: boolean;
  gitlabGroupPath?: string;
  gitlabProjectId?: number;
  gitlabProjectPath?: string;
  gitlabProjectUrl?: string;
  pagesUrl?: string;
  lastSourceDigest?: string;
  lastGitlabCommit?: string;
  lastMrUrl?: string;
  lastSyncedAt?: string;
  lastError?: string;
}

export interface LinkDocsRequest {
  groupPath: string;
  groupName?: string;
  projectPath?: string;
  displayName?: string;
  createGroup?: boolean;
  attach?: boolean;
}

async function request<T>(url: string, options?: RequestInit): Promise<T> {
  const response = await fetch(url, { headers: { "Content-Type": "application/json" }, ...options });
  if (!response.ok) throw new Error(await response.text() || `HTTP ${response.status}`);
  return response.json() as Promise<T>;
}

export function getDocsIntegration(projectId: string) {
  return request<DocsIntegration>(`${BASE}/${projectId}/docs-integration`);
}

export function linkDocsIntegration(projectId: string, body: LinkDocsRequest) {
  return request<DocsIntegration>(`${BASE}/${projectId}/docs-integration`, { method: "POST", body: JSON.stringify(body) });
}

export function initialDocsSync(projectId: string) {
  return request<{ status: string }>(`${BASE}/${projectId}/docs-integration/initial-sync`, { method: "POST" });
}

export function syncDocs(projectId: string) {
  return request<{ status: string; mergeRequestUrl?: string }>(`${BASE}/${projectId}/docs-integration/sync`, { method: "POST" });
}
