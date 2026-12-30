import { request } from "./http";

// Треды агента (сессии) и файлы CLAUDE.md.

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
