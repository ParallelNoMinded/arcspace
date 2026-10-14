// Обратная связь по ArcSpace (ADR-047): POST /api/feedback — любой
// пользователь; /api/admin/feedback — бэклог обращений для админа (ADR-048).

export type FeedbackKind = "idea" | "bug" | "ux";
export type FeedbackStatus = "new" | "backlog" | "in_progress" | "done" | "rejected";
export type FeedbackPriority = "critical" | "high" | "medium" | "low";

export const FEEDBACK_KINDS: { id: FeedbackKind; label: string }[] = [
  { id: "idea", label: "Идея" },
  { id: "bug", label: "Ошибка" },
  { id: "ux", label: "Неудобство" },
];

/** «new» — входящие, ждут сортировки; «backlog» — принято в бэклог. */
export const FEEDBACK_STATUSES: { id: FeedbackStatus; label: string }[] = [
  { id: "new", label: "Входящие" },
  { id: "backlog", label: "Бэклог" },
  { id: "in_progress", label: "В работе" },
  { id: "done", label: "Сделано" },
  { id: "rejected", label: "Отклонено" },
];

export const FEEDBACK_PRIORITIES: { id: FeedbackPriority; label: string }[] = [
  { id: "critical", label: "Критично" },
  { id: "high", label: "Высокий" },
  { id: "medium", label: "Средний" },
  { id: "low", label: "Низкий" },
];

/** Разделы продукта — как в руководстве (/guide). */
export const FEEDBACK_AREAS: { id: string; label: string }[] = [
  { id: "start", label: "Стартовый экран" },
  { id: "schemas", label: "Схемы" },
  { id: "control", label: "Контроль архитектуры" },
  { id: "packages", label: "Пакеты" },
  { id: "chat", label: "Чат, Skills, MCP" },
  { id: "calc", label: "Расчёт" },
  { id: "projects", label: "Проекты" },
  { id: "monitoring", label: "Мониторинг" },
  { id: "admin", label: "Администрирование" },
  { id: "header", label: "Верхняя панель" },
  { id: "other", label: "Другое" },
];

export interface FeedbackPatch {
  status?: FeedbackStatus;
  note?: string;
  area?: string;
  /** "" — снять приоритет */
  priority?: FeedbackPriority | "";
  assignee?: string;
}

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
  area: string;
  priority: FeedbackPriority | "";
  assignee: string;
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

/** Мои обращения: где они в бэклоге (статус, раздел, приоритет). */
export function fetchMyFeedback(): Promise<{ items: FeedbackItem[] }> {
  return fetch("/api/feedback").then((r) => json<{ items: FeedbackItem[] }>(r));
}

export function fetchFeedback(status?: FeedbackStatus): Promise<FeedbackList> {
  const q = status ? `?status=${status}` : "";
  return fetch(`/api/admin/feedback${q}`).then((r) => json<FeedbackList>(r));
}

export function updateFeedback(id: string, patch: FeedbackPatch): Promise<FeedbackItem> {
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
