// PRD из Сирин (SalesWiki, ADR-035): синхронизированные документы для выбора
// на стартовом экране. «Обновить» забирает из SalesWiki новые и изменённые PRD
// (не раньше даты отсечки), анализа нет.
import type { PrdSource } from "../domain/prd";

export interface SirinStatus {
  enabled: boolean;
  url: string;
  /** Действующая дата отсечки для текущего пользователя (личная или общая). */
  since: string;
  /** Общая дата (SIRIN_SYNC_SINCE). */
  defaultSince?: string;
  /** Личная дата пользователя; null — используется общая. */
  userSince?: string | null;
  lastSync?: string | null;
}

export interface SirinDocument {
  documentId: string;
  title: string;
  url: string;
  revision: number;
  updatedAt: string;
  syncedAt: string;
  chars: number;
  text?: string;
}

export interface SirinSyncResult {
  since: string;
  created: number;
  updated: number;
  unchanged: number;
}

async function json<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error(body.error || `HTTP ${res.status}`);
  }
  return res.json() as Promise<T>;
}

export function getSirinStatus(): Promise<SirinStatus> {
  return fetch("/api/sirin").then((r) => json<SirinStatus>(r));
}

/** Личная дата отсечки (YYYY-MM-DD); пустая строка — вернуть общую. */
export function setSirinSince(since: string): Promise<SirinStatus> {
  return fetch("/api/sirin/since", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ since }),
  }).then((r) => json<SirinStatus>(r));
}

export function syncSirin(): Promise<SirinSyncResult> {
  return fetch("/api/sirin/sync", { method: "POST" }).then((r) => json<SirinSyncResult>(r));
}

export function listSirinDocuments(): Promise<{ since: string; documents: SirinDocument[] }> {
  return fetch("/api/sirin/documents").then((r) => json(r));
}

/** Текст документа, название проекта и источник PRD (зафиксированная ревизия). */
export function getSirinDocument(id: string): Promise<{ document: SirinDocument; projectTitle: string; source: PrdSource }> {
  return fetch(`/api/sirin/documents/${encodeURIComponent(id)}`).then((r) => json(r));
}
