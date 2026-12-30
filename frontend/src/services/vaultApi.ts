import { request } from "./http";

// Ключи провайдеров (vault): свои, общие (shared) и администрирование.

export interface VaultEntry {
  owner?: string;
  provider: string;
  model?: string;
  last4: string;
  shared?: boolean;
  updated_at?: string;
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
