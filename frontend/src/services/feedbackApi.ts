// Обратная связь по ArcSpace (ADR-047): POST /api/feedback — любой
// пользователь; /api/admin/feedback — список и статусы для админа.

export type FeedbackKind = "idea" | "bug" | "ux";
export type FeedbackStatus = "new" | "in_progress" | "done" | "rejected";

export const FEEDBACK_KINDS: { id: FeedbackKind; label: string }[] = [
  { id: "idea", label: "Идея" },
  { id: "bug", label: "Ошибка" },
  { id: "ux", label: "Неудобство" },
];

export const FEEDBACK_STATUSES: { id: FeedbackStatus; label: string }[] = [
  { id: "new", label: "Новое" },
  { id: "in_progress", label: "В работе" },
  { id: "done", label: "Сделано" },
  { id: "rejected", label: "Отклонено" },
];

export interface FeedbackDraft {
  kind: FeedbackKind;
  text: string;
  page: string;
  projectId?: string;
  projectTitle?: string;
  /** data URL PNG/JPEG */
  screenshot?: string;
}

export interface FeedbackItem {
  id: string;
  author: string;
  kind: FeedbackKind;
  text: string;
  page: string;
  projectId: string;
  projectTitle: string;
  hasScreenshot: boolean;
  status: FeedbackStatus;
  adminNote: string;
  updatedBy: string;
  createdAt: string;
  updatedAt: string;
}

export interface FeedbackList {
  items: FeedbackItem[];
  counts: Record<FeedbackStatus, number>;
}

async function json<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error((body as { error?: string }).error || `HTTP ${res.status}`);
  }
  return res.json() as Promise<T>;
}

export function submitFeedback(draft: FeedbackDraft): Promise<{ id: string }> {
  return fetch("/api/feedback", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(draft),
  }).then((r) => json<{ id: string }>(r));
}

export function fetchFeedback(status?: FeedbackStatus): Promise<FeedbackList> {
  const q = status ? `?status=${status}` : "";
  return fetch(`/api/admin/feedback${q}`).then((r) => json<FeedbackList>(r));
}

export function updateFeedback(id: string, patch: { status?: FeedbackStatus; note?: string }): Promise<FeedbackItem> {
  return fetch(`/api/admin/feedback/${encodeURIComponent(id)}`, {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(patch),
  }).then((r) => json<FeedbackItem>(r));
}

export function feedbackScreenshotUrl(id: string): string {
  return `/api/admin/feedback/${encodeURIComponent(id)}/screenshot`;
}

/** Открыть форму обратной связи (FeedbackHost в корне приложения). */
export function openFeedback() {
  window.dispatchEvent(new Event("arcspace:open-feedback"));
}
