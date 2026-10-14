import { useCallback, useEffect, useState } from "react";
import { ArrowLeft, Image as ImageIcon, Loader2, MessageSquarePlus, RefreshCw } from "lucide-react";
import { useAuth } from "../hooks/useAuth";
import {
  FEEDBACK_KINDS,
  FEEDBACK_STATUSES,
  feedbackScreenshotUrl,
  fetchFeedback,
  updateFeedback,
  type FeedbackItem,
  type FeedbackList,
  type FeedbackStatus,
} from "../services/feedbackApi";

// Администрирование → «Обратная связь» (ADR-047): обращения пользователей,
// фильтр и смена статуса, заметка админа, скриншот.

const KIND_STYLE: Record<string, string> = {
  idea: "bg-cyan-950/50 text-cyan-300",
  bug: "bg-red-950/50 text-red-300",
  ux: "bg-amber-950/50 text-amber-300",
};

const STATUS_STYLE: Record<FeedbackStatus, string> = {
  new: "text-cyan-300",
  in_progress: "text-amber-300",
  done: "text-emerald-300",
  rejected: "text-muted",
};

const kindLabel = (k: string) => FEEDBACK_KINDS.find((x) => x.id === k)?.label ?? k;

function formatDate(iso: string) {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString("ru-RU", { dateStyle: "short", timeStyle: "short" });
}

function FeedbackCard({ item, onSaved }: { item: FeedbackItem; onSaved: (f: FeedbackItem) => void }) {
  const [note, setNote] = useState(item.adminNote);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [showShot, setShowShot] = useState(false);

  const save = async (patch: { status?: FeedbackStatus; note?: string }) => {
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

  return (
    <li className="p-4 rounded-xl border border-panel bg-card/40 flex flex-col gap-2" data-testid="feedback-item">
      <div className="flex flex-wrap items-center gap-2 text-[11px] font-mono">
        <span className={`px-1.5 py-0.5 rounded uppercase tracking-wider ${KIND_STYLE[item.kind] ?? ""}`}>{kindLabel(item.kind)}</span>
        <span className="text-secondary">{item.author}</span>
        <span className="text-muted">{formatDate(item.createdAt)}</span>
        <select
          aria-label="Статус"
          value={item.status}
          disabled={saving}
          onChange={(e) => save({ status: e.target.value as FeedbackStatus })}
          className={`ml-auto h-7 px-2 rounded-lg bg-elevated border border-panel text-xs cursor-pointer ${STATUS_STYLE[item.status]}`}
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
      <div className="flex gap-2">
        <input
          value={note}
          onChange={(e) => setNote(e.target.value)}
          placeholder="Заметка админа (видна только админам)"
          aria-label="Заметка админа"
          maxLength={2000}
          className="flex-1 h-8 px-2.5 text-xs rounded-lg bg-elevated border border-panel text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500/60"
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

  return (
    <div className="h-dvh overflow-y-auto">
      <div className="max-w-4xl mx-auto px-4 py-6 flex flex-col gap-4">
        <div className="flex items-center gap-3">
          <button type="button" onClick={onBack} aria-label="Назад"
            className="w-8 h-8 rounded-lg border border-panel bg-elevated flex items-center justify-center hover:border-cyan-500/60 cursor-pointer">
            <ArrowLeft className="w-4 h-4" />
          </button>
          <h1 className="text-xl font-bold text-heading flex items-center gap-2">
            <MessageSquarePlus className="w-5 h-5 text-cyan-400" /> Обратная связь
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
            <div className="flex flex-wrap gap-1.5" role="tablist" aria-label="Статус обращений">
              {[{ id: "" as const, label: "Все" }, ...FEEDBACK_STATUSES].map((s) => {
                const n = s.id ? data?.counts[s.id] : total;
                return (
                  <button key={s.id || "all"} type="button" role="tab" aria-selected={filter === s.id}
                    onClick={() => setFilter(s.id)}
                    className={`h-8 px-3 text-xs rounded-lg border cursor-pointer ${
                      filter === s.id ? "border-cyan-400 bg-cyan-950/30 text-cyan-300" : "border-panel bg-elevated text-secondary hover:border-cyan-500/60"
                    }`}>
                    {s.label}{data ? ` · ${n ?? 0}` : ""}
                  </button>
                );
              })}
            </div>
            {error && <p className="text-sm text-red-400">{error}</p>}
            {loading && !data ? (
              <div className="flex items-center gap-2 text-xs text-secondary"><Loader2 className="w-4 h-4 animate-spin" /> Загрузка…</div>
            ) : data && data.items.length === 0 ? (
              <p className="text-sm text-secondary">Обращений нет.</p>
            ) : (
              <ul className="flex flex-col gap-3">
                {data?.items.map((f) => <FeedbackCard key={f.id} item={f} onSaved={onSaved} />)}
              </ul>
            )}
          </>
        )}
      </div>
    </div>
  );
}
