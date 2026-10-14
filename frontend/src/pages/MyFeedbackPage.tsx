import { useEffect, useState } from "react";
import { ArrowLeft, Loader2, MessageSquarePlus } from "lucide-react";
import { useGoBack } from "../hooks/useGoBack";
import {
  FEEDBACK_AREAS,
  FEEDBACK_KINDS,
  FEEDBACK_PRIORITIES,
  FEEDBACK_STATUSES,
  fetchMyFeedback,
  openFeedback,
  type FeedbackItem,
} from "../services/feedbackApi";

// «Мои обращения» (ADR-048): автор видит, где его обращение в бэклоге —
// во входящих, принято, в работе, сделано или отклонено.

const STATUS_HINT: Record<string, string> = {
  new: "Ждёт разбора администратором",
  backlog: "Принято в бэклог",
  in_progress: "В работе",
  done: "Сделано",
  rejected: "Отклонено",
};

const STATUS_STYLE: Record<string, string> = {
  new: "badge badge-info",
  backlog: "badge badge-neutral",
  in_progress: "badge badge-warning",
  done: "badge badge-success",
  rejected: "badge badge-neutral",
};

const label = (list: { id: string; label: string }[], id: string) => list.find((x) => x.id === id)?.label ?? id;

function formatDate(iso: string) {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString("ru-RU", { dateStyle: "short", timeStyle: "short" });
}

export function MyFeedbackPage() {
  const goBack = useGoBack();
  const [items, setItems] = useState<FeedbackItem[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    fetchMyFeedback()
      .then((d) => setItems(d.items))
      .catch((e) => setError(e instanceof Error ? e.message : String(e)));
  }, []);

  return (
    <div className="h-dvh overflow-y-auto">
      <div className="max-w-3xl mx-auto px-4 py-6 flex flex-col gap-4">
        <div className="flex items-center gap-3">
          <button type="button" onClick={goBack} aria-label="Назад"
            className="w-8 h-8 rounded-lg border border-panel bg-elevated flex items-center justify-center hover:border-cyan-500/60 cursor-pointer">
            <ArrowLeft className="w-4 h-4" />
          </button>
          <h1 className="text-xl font-bold text-heading flex items-center gap-2">
            <MessageSquarePlus className="w-5 h-5 text-cyan-400" /> Мои обращения
          </h1>
          <button type="button" onClick={openFeedback}
            className="ml-auto h-8 px-3 text-xs rounded-lg bg-cyan-600 hover:bg-cyan-500 text-white cursor-pointer">
            Новое обращение
          </button>
        </div>
        <p className="text-xs text-secondary">
          Отправленное через «Обратную связь» попадает во входящие бэклога. Администратор задаёт раздел, приоритет и исполнителя,
          принимает в бэклог или отклоняет — статус меняется здесь.
        </p>

        {error && <p className="text-sm text-red-400">{error}</p>}
        {!items && !error ? (
          <div className="flex items-center gap-2 text-xs text-secondary"><Loader2 className="w-4 h-4 animate-spin" /> Загрузка…</div>
        ) : items && items.length === 0 ? (
          <p className="text-sm text-secondary">Вы ещё не отправляли обращений.</p>
        ) : (
          <ul className="flex flex-col gap-3">
            {items?.map((f) => (
              <li key={f.id} data-testid="my-feedback-item" className="p-4 rounded-xl border border-panel bg-card shadow-card flex flex-col gap-2">
                <div className="flex flex-wrap items-center gap-2 text-[11px]">
                  <span className={STATUS_STYLE[f.status] ?? "badge"} title={STATUS_HINT[f.status]}>{label(FEEDBACK_STATUSES, f.status)}</span>
                  <span className="text-muted font-mono">{label(FEEDBACK_KINDS, f.kind)}</span>
                  {f.area && <span className="text-secondary">{label(FEEDBACK_AREAS, f.area)}</span>}
                  {f.priority && <span className="text-secondary">· приоритет: {label(FEEDBACK_PRIORITIES, f.priority).toLowerCase()}</span>}
                  <span className="ml-auto text-muted font-mono">{formatDate(f.createdAt)}</span>
                </div>
                <p className="text-sm text-primary whitespace-pre-wrap break-words">{f.text}</p>
                <p className="text-[11px] text-muted">
                  {STATUS_HINT[f.status]}
                  {f.assignee && `, исполнитель: ${f.assignee}`}
                  {f.page && ` · отправлено со страницы ${f.page}`}
                </p>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
