import { useCallback, useEffect, useMemo, useState } from "react";
import { ArrowLeft, Image as ImageIcon, Inbox, Loader2, RefreshCw } from "lucide-react";
import { useAuth } from "../hooks/useAuth";
import {
  FEEDBACK_AREAS,
  FEEDBACK_KINDS,
  FEEDBACK_PRIORITIES,
  FEEDBACK_STATUSES,
  feedbackScreenshotUrl,
  fetchFeedback,
  updateFeedback,
  type FeedbackItem,
  type FeedbackList,
  type FeedbackPatch,
  type FeedbackStatus,
} from "../services/feedbackApi";

// Администрирование → «Бэклог обращений» (ADR-047, ADR-048): обращения из
// «Обратной связи». Входящие сортируются — раздел продукта, приоритет,
// исполнитель — и переносятся в бэклог; дальше «В работе» и «Сделано».

const KIND_STYLE: Record<string, string> = {
  idea: "bg-cyan-950/50 text-cyan-300",
  bug: "bg-red-950/50 text-red-300",
  ux: "bg-amber-950/50 text-amber-300",
};

const STATUS_STYLE: Record<FeedbackStatus, string> = {
  new: "text-cyan-300",
  backlog: "text-violet-300",
  in_progress: "text-amber-300",
  done: "text-emerald-300",
  rejected: "text-muted",
};

const PRIORITY_STYLE: Record<string, string> = {
  critical: "badge badge-danger",
  high: "badge badge-warning",
  medium: "badge badge-info",
  low: "badge badge-neutral",
};

const kindLabel = (k: string) => FEEDBACK_KINDS.find((x) => x.id === k)?.label ?? k;
const priorityLabel = (p: string) => FEEDBACK_PRIORITIES.find((x) => x.id === p)?.label ?? p;

const SELECT = "h-7 px-2 rounded-lg bg-elevated border border-panel text-xs text-primary cursor-pointer";

function formatDate(iso: string) {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString("ru-RU", { dateStyle: "short", timeStyle: "short" });
}

function FeedbackCard({ item, onSaved }: { item: FeedbackItem; onSaved: (f: FeedbackItem) => void }) {
  const [note, setNote] = useState(item.adminNote);
  const [assignee, setAssignee] = useState(item.assignee);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [showShot, setShowShot] = useState(false);

  const save = async (patch: FeedbackPatch) => {
    setSaving(true);
    setError(null);
    try {
      onSaved(await updateFeedback(item.id, patch));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  };
  const commitAssignee = () => {
    if (assignee.trim().toLowerCase() !== item.assignee) void save({ assignee });
  };

  return (
    <li className="p-4 rounded-xl border border-panel bg-card shadow-card flex flex-col gap-2" data-testid="feedback-item">
      <div className="flex flex-wrap items-center gap-2 text-[11px] font-mono">
        <span className={`px-1.5 py-0.5 rounded uppercase tracking-wider ${KIND_STYLE[item.kind] ?? ""}`}>{kindLabel(item.kind)}</span>
        {item.priority && <span className={PRIORITY_STYLE[item.priority]}>{priorityLabel(item.priority)}</span>}
        <span className="text-secondary">{item.author}</span>
        <span className="text-muted">{formatDate(item.createdAt)}</span>
        <select
          aria-label="Статус"
          value={item.status}
          disabled={saving}
          onChange={(e) => save({ status: e.target.value as FeedbackStatus })}
          className={`ml-auto ${SELECT} ${STATUS_STYLE[item.status]}`}
        >
          {FEEDBACK_STATUSES.map((s) => <option key={s.id} value={s.id}>{s.label}</option>)}
        </select>
      </div>
      <p className="text-sm text-primary whitespace-pre-wrap break-words">{item.text}</p>
      <div className="text-[11px] font-mono text-muted flex flex-wrap gap-x-4">
        {item.page && <span>Страница: {item.page}</span>}
        {(item.projectTitle || item.projectId) && (
          <span>
            Проект:{" "}
            {item.projectId
              ? <a href={`/p/${encodeURIComponent(item.projectId)}`} className="text-cyan-400 hover:underline">{item.projectTitle || item.projectId}</a>
              : item.projectTitle}
          </span>
        )}
      </div>
      {item.hasScreenshot && (
        showShot ? (
          <a href={feedbackScreenshotUrl(item.id)} target="_blank" rel="noreferrer">
            <img src={feedbackScreenshotUrl(item.id)} alt="Скриншот" className="max-h-80 rounded-lg border border-panel object-contain" />
          </a>
        ) : (
          <button type="button" onClick={() => setShowShot(true)}
            className="self-start h-7 px-2 text-xs rounded-lg border border-panel bg-elevated text-secondary hover:border-cyan-500/60 cursor-pointer flex items-center gap-1.5">
            <ImageIcon className="w-3.5 h-3.5" /> Скриншот
          </button>
        )
      )}

      {/* Сортировка: раздел, приоритет, исполнитель; из входящих — в бэклог. */}
      <div className="flex flex-wrap items-center gap-2 pt-2 border-t border-subtle">
        <select aria-label="Раздел" value={item.area} disabled={saving} onChange={(e) => save({ area: e.target.value })} className={SELECT}>
          <option value="">Раздел не задан</option>
          {FEEDBACK_AREAS.map((a) => <option key={a.id} value={a.id}>{a.label}</option>)}
        </select>
        <select aria-label="Приоритет" value={item.priority} disabled={saving}
          onChange={(e) => save({ priority: e.target.value as FeedbackPatch["priority"] })} className={SELECT}>
          <option value="">Приоритет не задан</option>
          {FEEDBACK_PRIORITIES.map((p) => <option key={p.id} value={p.id}>{p.label}</option>)}
        </select>
        <input
          value={assignee}
          onChange={(e) => setAssignee(e.target.value)}
          onBlur={commitAssignee}
          onKeyDown={(e) => { if (e.key === "Enter") commitAssignee(); }}
          placeholder="Исполнитель (email)"
          aria-label="Исполнитель"
          maxLength={200}
          className="h-7 w-52 px-2 text-xs rounded-lg bg-input border border-panel text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500/60"
        />
        {item.status === "new" && (
          <button type="button" disabled={saving} onClick={() => save({ status: "backlog" })}
            className="ml-auto h-7 px-3 text-xs rounded-lg bg-cyan-600 hover:bg-cyan-500 text-white cursor-pointer disabled:opacity-40">
            В бэклог
          </button>
        )}
      </div>

      <div className="flex gap-2">
        <input
          value={note}
          onChange={(e) => setNote(e.target.value)}
          placeholder="Заметка админа (видна только админам)"
          aria-label="Заметка админа"
          maxLength={2000}
          className="flex-1 h-8 px-2.5 text-xs rounded-lg bg-input border border-panel text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500/60"
        />
        <button type="button" disabled={saving || note.trim() === item.adminNote} onClick={() => save({ note })}
          className="h-8 px-3 text-xs rounded-lg bg-cyan-600 hover:bg-cyan-500 text-white cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed">
          Сохранить
        </button>
      </div>
      {item.updatedBy && <p className="text-[10px] font-mono text-muted">Изменил: {item.updatedBy}, {formatDate(item.updatedAt)}</p>}
      {error && <p className="text-xs text-red-400">{error}</p>}
    </li>
  );
}

export function AdminFeedbackPage({ onBack }: { onBack: () => void }) {
  const { isAdmin, loading: authLoading } = useAuth();
  const [filter, setFilter] = useState<FeedbackStatus | "">("new");
  const [area, setArea] = useState("");
  const [assignee, setAssignee] = useState("");
  const [data, setData] = useState<FeedbackList | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setData(await fetchFeedback(filter || undefined));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, [filter]);

  useEffect(() => {
    if (isAdmin) void load();
  }, [isAdmin, load]);

  // Смена статуса: карточка уходит из отфильтрованного списка, счётчики пересчитываются.
  const onSaved = (f: FeedbackItem) => {
    setData((d) => {
      if (!d) return d;
      const prev = d.items.find((x) => x.id === f.id);
      const counts = { ...d.counts };
      if (prev && prev.status !== f.status) {
        counts[prev.status] = Math.max(0, (counts[prev.status] ?? 0) - 1);
        counts[f.status] = (counts[f.status] ?? 0) + 1;
      }
      const items = d.items
        .map((x) => (x.id === f.id ? f : x))
        .filter((x) => !filter || x.status === filter);
      return { items, counts };
    });
  };

  const total = data ? Object.values(data.counts).reduce((a, b) => a + b, 0) : 0;
  const assignees = useMemo(() => [...new Set((data?.items ?? []).map((x) => x.assignee).filter(Boolean))].sort(), [data]);
  const visible = (data?.items ?? []).filter((x) =>
    (!area || x.area === area) && (!assignee || (assignee === "-" ? !x.assignee : x.assignee === assignee)));

  return (
    <div className="h-dvh overflow-y-auto">
      <div className="max-w-4xl mx-auto px-4 py-6 flex flex-col gap-4">
        <div className="flex items-center gap-3">
          <button type="button" onClick={onBack} aria-label="Назад"
            className="w-8 h-8 rounded-lg border border-panel bg-elevated flex items-center justify-center hover:border-cyan-500/60 cursor-pointer">
            <ArrowLeft className="w-4 h-4" />
          </button>
          <h1 className="text-xl font-bold text-heading flex items-center gap-2">
            <Inbox className="w-5 h-5 text-cyan-400" /> Бэклог обращений
          </h1>
          {isAdmin && (
            <button type="button" onClick={() => void load()} aria-label="Обновить" title="Обновить"
              className="ml-auto w-8 h-8 rounded-lg border border-panel bg-elevated flex items-center justify-center hover:border-cyan-500/60 cursor-pointer">
              <RefreshCw className={`w-4 h-4 ${loading ? "animate-spin" : ""}`} />
            </button>
          )}
        </div>

        {authLoading ? null : !isAdmin ? (
          <p className="text-sm text-secondary">Раздел доступен только администраторам.</p>
        ) : (
          <>
            <p className="text-xs text-secondary">
              Обращения из «Обратной связи» приходят во <b>Входящие</b>. Задайте раздел, приоритет и исполнителя и перенесите в <b>Бэклог</b> или отклоните.
              Бэклог отсортирован по приоритету. План развития продукта — в <a href="/guide/backlog" className="text-cyan-400 hover:underline">руководстве</a>.
            </p>
            <div className="flex flex-wrap gap-1.5" role="tablist" aria-label="Статус обращений">
              {[...FEEDBACK_STATUSES, { id: "" as const, label: "Все" }].map((s) => {
                const n = s.id ? data?.counts[s.id] : total;
                return (
                  <button key={s.id || "all"} type="button" role="tab" aria-selected={filter === s.id}
                    onClick={() => setFilter(s.id)}
                    className={`h-8 px-3 text-xs rounded-lg border cursor-pointer ${
                      filter === s.id ? "border-cyan-400 bg-cyan-950/30 text-cyan-300 font-medium" : "border-panel bg-elevated text-secondary hover:border-cyan-500/60"
                    }`}>
                    {s.label}{data ? ` · ${n ?? 0}` : ""}
                  </button>
                );
              })}
            </div>
            <div className="flex flex-wrap gap-2">
              <select aria-label="Фильтр по разделу" value={area} onChange={(e) => setArea(e.target.value)} className={SELECT}>
                <option value="">Все разделы</option>
                {FEEDBACK_AREAS.map((a) => <option key={a.id} value={a.id}>{a.label}</option>)}
              </select>
              <select aria-label="Фильтр по исполнителю" value={assignee} onChange={(e) => setAssignee(e.target.value)} className={SELECT}>
                <option value="">Все исполнители</option>
                <option value="-">Без исполнителя</option>
                {assignees.map((a) => <option key={a} value={a}>{a}</option>)}
              </select>
            </div>
            {error && <p className="text-sm text-red-400">{error}</p>}
            {loading && !data ? (
              <div className="flex items-center gap-2 text-xs text-secondary"><Loader2 className="w-4 h-4 animate-spin" /> Загрузка…</div>
            ) : data && visible.length === 0 ? (
              <p className="text-sm text-secondary">Обращений нет.</p>
            ) : (
              <ul className="flex flex-col gap-3">
                {visible.map((f) => <FeedbackCard key={f.id} item={f} onSaved={onSaved} />)}
              </ul>
            )}
          </>
        )}
      </div>
    </div>
  );
}
