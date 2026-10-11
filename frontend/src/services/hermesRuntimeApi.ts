// Личный кабинет → «Рантайм Hermes» (ADR-045): своя подписка Claude или Codex.

export type RuntimeKind = "claude" | "codex" | "dev-proxy";

export interface HermesRuntime {
  kind: RuntimeKind;
  model: string;
  profile: string;
  connectedAt: string;
  updatedAt: string;
}

export interface RuntimeStatus {
  available: boolean;
  reason?: string;
  connected: boolean;
  runtime?: HermesRuntime;
  models: Record<"claude" | "codex", string[]>;
  devProxy?: boolean;
}

export interface RuntimeCheck {
  ok: boolean;
  model?: string;
  seconds?: string;
  reply?: string;
  error?: string;
}

const BASE = "/api/me/hermes-runtime";

async function json<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || `HTTP ${res.status}`);
  }
  return res.json() as Promise<T>;
}

const post = <T,>(path: string, body?: unknown, method = "POST") =>
  fetch(BASE + path, {
    method,
    headers: body === undefined ? undefined : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  }).then((r) => json<T>(r));

export const getRuntimeStatus = () => fetch(BASE).then((r) => json<RuntimeStatus>(r));
export const startClaudeLogin = () => post<{ authorizeUrl: string }>("/claude/start");
export const finishClaudeLogin = (code: string, model?: string) => post<RuntimeStatus>("/claude/finish", { code, model });
export const startCodexLogin = () => post<{ userCode: string; verificationUrl: string; interval: number }>("/codex/start");
/** Один опрос входа ChatGPT: status «pending» или статус рантайма после подключения. */
export const pollCodexLogin = (model?: string) => post<RuntimeStatus | { status: "pending" }>("/codex/poll", { model });
export const connectDevRuntime = (model?: string) => post<RuntimeStatus>("/dev/connect", { model });
export const setRuntimeModel = (model: string) => post<RuntimeStatus>("/model", { model }, "PUT");
export const checkRuntime = () => post<RuntimeCheck>("/check");
export const disconnectRuntime = () => fetch(BASE, { method: "DELETE" }).then((r) => json<RuntimeStatus>(r));

export const RUNTIME_LABEL: Record<RuntimeKind, string> = {
  claude: "Claude (подписка Pro/Max)",
  codex: "ChatGPT / Codex (подписка Plus/Pro)",
  "dev-proxy": "Стенд: модель через прокси ArcSpace",
};

/** Открыть личный кабинет (окно в шапке слушает это событие). */
export function openAccount(): void {
  window.dispatchEvent(new CustomEvent("arcspace:open-account"));
}
