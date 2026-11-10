// Клиент API ML Delivery Pipeline проекта: флаг DS-части и тред Opportunity из Rocket Chat.

export interface MLDeliveryState {
  version: number;
  hasDS: boolean;
  threadUrl?: string;
  threadId?: string;
  threadTitle?: string;
  threadMessages?: number;
  threadFetchedAt?: string;
  updatedBy?: string;
  updatedAt?: string;
}

export interface MLDeliveryResponse {
  state: MLDeliveryState;
  rocketChatEnabled: boolean;
  thread?: { title: string; messages: number; chars: number };
}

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
  update: (projectId: string, patch: { hasDS?: boolean; threadUrl?: string }) =>
    call<MLDeliveryResponse>(base(projectId), { method: "PUT", body: JSON.stringify(patch) }),
  fetchThread: (projectId: string, ref?: string) =>
    call<MLDeliveryResponse>(`${base(projectId)}/thread/fetch`, { method: "POST", body: JSON.stringify({ ref: ref ?? "" }) }),
};
