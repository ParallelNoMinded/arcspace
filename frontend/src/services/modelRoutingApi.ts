// Администрирование → «Модели для задач» (ADR-036): ключ и модель по группам задач.

export type TaskGroupId = "diagrams" | "analysis" | "wbs" | "hermes" | "chat";

export interface TaskRoute {
  /** "" — глобальный ключ, email — общий ключ пользователя, "@provider" — ключ из настроек провайдера. */
  owner: string;
  provider: string;
  keyModel?: string;
  model: string;
  updatedBy?: string;
  updatedAt?: string;
}

export interface RoutingGroup {
  id: TaskGroupId;
  title: string;
  description: string;
  route?: TaskRoute;
  ready: boolean;
  error?: string;
  keyHint?: string;
}

export interface RoutingKey {
  owner: string;
  provider: string;
  keyModel?: string;
  last4?: string;
  shared: boolean;
  baseUrl?: string;
  available: boolean;
}

export interface RoutingOverview {
  groups: RoutingGroup[];
  keys: RoutingKey[];
}

export interface RouteTestResult {
  ok: boolean;
  model?: string;
  keyHint?: string;
  latencyMs?: number;
  reply?: string;
  error?: string;
}

const BASE = "/api/admin/model-routing";

async function json<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || `HTTP ${res.status}`);
  }
  return res.json() as Promise<T>;
}

export function getModelRouting(): Promise<RoutingOverview> {
  return fetch(BASE).then((r) => json<RoutingOverview>(r));
}

export function setModelRoute(group: TaskGroupId, route: TaskRoute): Promise<RoutingOverview> {
  return fetch(`${BASE}/${group}`, { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(route) })
    .then((r) => json<RoutingOverview>(r));
}

export function resetModelRoute(group: TaskGroupId): Promise<RoutingOverview> {
  return fetch(`${BASE}/${group}`, { method: "DELETE" }).then((r) => json<RoutingOverview>(r));
}

/** Модели, доступные ключу (список провайдера); error — список недоступен, модель вписывается вручную. */
export function listKeyModels(key: Pick<RoutingKey, "owner" | "provider" | "keyModel">): Promise<{ models: string[]; error?: string }> {
  const q = new URLSearchParams({ owner: key.owner, provider: key.provider, keyModel: key.keyModel ?? "" });
  return fetch(`${BASE}/models?${q}`).then((r) => json(r));
}

export function testModelRoute(group: TaskGroupId, route?: TaskRoute): Promise<RouteTestResult> {
  return fetch(`${BASE}/${group}/test`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(route ?? {}),
  }).then((r) => json<RouteTestResult>(r));
}

/** Идентификатор ключа в списке выбора. */
export const keyId = (k: Pick<RoutingKey, "owner" | "provider" | "keyModel">) => `${k.owner}|${k.provider}|${k.keyModel ?? ""}`;

/** Подпись ключа: провайдер · чей · ••••last4 (модель записи). */
export function keyLabel(k: RoutingKey): string {
  const whose = k.owner === "@provider" ? "из настроек провайдера" : k.owner ? `общий · ${k.owner}` : "глобальный";
  const tail = k.last4 ? ` ••••${k.last4}` : "";
  const model = k.keyModel ? ` (${k.keyModel})` : "";
  return `${k.provider} · ${whose}${tail}${model}`;
}
