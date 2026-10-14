import { useCallback, useEffect, useMemo, useState } from "react";
import { CalendarDays, ExternalLink, FileText, Loader2, RefreshCw, RotateCcw, Search } from "lucide-react";
import { Modal } from "./ui/Modal";
import {
  getSirinDocument,
  getSirinStatus,
  listSirinDocuments,
  setSirinSince,
  syncSirin,
  type SirinDocument,
  type SirinStatus,
} from "../services/sirinApi";
import type { PrdSource } from "../domain/prd";

// Выбор PRD из Сирин (SalesWiki, ADR-035): синхронизированные документы,
// «Обновить» — забрать из SalesWiki новые и изменённые PRD с даты отсечки.
// Выбранный PRD подставляется в поле на стартовом экране, анализа нет.
// «Загружать с даты» — личная дата отсечки: только у этого пользователя
// синхронизация и список работают с выбранной даты.

export interface SirinPick {
  text: string;
  projectTitle: string;
  source: PrdSource;
}

const fmtDate = (iso?: string | null, withTime = true) =>
  iso
    ? new Date(iso).toLocaleString("ru-RU", withTime
      ? { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" }
      : { day: "numeric", month: "long", year: "numeric" })
    : "";

export function SirinPicker({ open, onClose, onPick }: { open: boolean; onClose: () => void; onPick: (p: SirinPick) => void }) {
  const [status, setStatus] = useState<SirinStatus | null>(null);
  const [docs, setDocs] = useState<SirinDocument[] | null>(null);
  const [query, setQuery] = useState("");
  const [syncing, setSyncing] = useState(false);
  const [picking, setPicking] = useState<string | null>(null);
  const [note, setNote] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [sinceDraft, setSinceDraft] = useState("");
  const [savingSince, setSavingSince] = useState(false);

  const load = useCallback(async () => {
    try {
      const [st, list] = await Promise.all([getSirinStatus(), listSirinDocuments()]);
      setStatus(st);
      setSinceDraft(st.since);
      setDocs(list.documents);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      setDocs([]);
    }
  }, []);

  useEffect(() => {
    if (!open) return;
    setError(null);
    setNote(null);
    load();
  }, [open, load]);

  const sync = async () => {
    setSyncing(true);
    setError(null);
    setNote(null);
    try {
      const r = await syncSirin();
      setNote(r.created + r.updated === 0
        ? "Новых и изменённых PRD нет"
        : `Добавлено: ${r.created}, обновлено: ${r.updated}`);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSyncing(false);
    }
  };

  // Личная дата: сохранить и сразу загрузить PRD с неё. Пусто — вернуть общую
  // дату: синхронизация не нужна, список только сужается.
  const applySince = async (value: string) => {
    setSavingSince(true);
    setError(null);
    setNote(null);
    try {
      const st = await setSirinSince(value);
      setStatus(st);
      if (value && st.enabled) await sync();
      else await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSavingSince(false);
    }
  };
  const today = new Date().toISOString().slice(0, 10);

  const pick = async (d: SirinDocument) => {
    setPicking(d.documentId);
    setError(null);
    try {
      const r = await getSirinDocument(d.documentId);
      onPick({ text: r.document.text ?? "", projectTitle: r.projectTitle, source: r.source });
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setPicking(null);
    }
  };

  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    return (docs ?? []).filter((d) => !q || d.title.toLowerCase().includes(q));
  }, [docs, query]);

  return (
    <Modal open={open} onClose={onClose} title="PRD из Сирин" width="max-w-2xl">
      <div className="space-y-3 text-left" data-testid="sirin-picker">
        <div className="flex flex-wrap items-center gap-2 text-[12px] text-secondary">
          <span className="flex-1 min-w-[200px]">
            PRD из SalesWiki, изменённые с {fmtDate(status ? `${status.since}T00:00:00` : null, false) || "…"}
            {status?.lastSync && <> · обновлено {fmtDate(status.lastSync)}</>}
          </span>
          <button type="button" onClick={sync} disabled={syncing || status?.enabled === false}
            className="inline-flex items-center gap-1.5 h-8 px-3 rounded-md border-2 border-panel bg-elevated text-[12px] font-mono text-primary hover:border-cyan-500/60 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed">
            {syncing ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <RefreshCw className="w-3.5 h-3.5" />} Обновить
          </button>
        </div>
        <div className="flex flex-wrap items-center gap-2 text-[12px] text-secondary">
          <CalendarDays className="w-3.5 h-3.5 text-cyan-400" />
          <span>Загружать с даты</span>
          <input type="date" value={sinceDraft} min="2020-01-01" max={today}
            onChange={(e) => setSinceDraft(e.target.value)} aria-label="Загружать PRD с даты"
            className="h-8 px-2 rounded-md border border-[var(--border-color)] bg-[var(--bg-input)] text-[12px] font-mono text-primary" />
          <button type="button" onClick={() => applySince(sinceDraft)}
            disabled={!sinceDraft || sinceDraft === status?.since || savingSince || syncing}
            className="inline-flex items-center gap-1.5 h-8 px-3 rounded-md border-2 border-panel bg-elevated text-[12px] font-mono text-primary hover:border-cyan-500/60 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed">
            {savingSince && <Loader2 className="w-3.5 h-3.5 animate-spin" />} Загрузить с даты
          </button>
          {status?.userSince ? (
            <button type="button" onClick={() => applySince("")} disabled={savingSince || syncing}
              title="Вернуть общую дату загрузки (как у всех)"
              className="inline-flex items-center gap-1.5 h-8 px-3 rounded-md border-2 border-panel bg-elevated text-[12px] font-mono text-primary hover:border-cyan-500/60 cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed">
              <RotateCcw className="w-3.5 h-3.5" /> Сбросить на {status.defaultSince?.split("-").reverse().join(".")}
            </button>
          ) : (
            <span className="text-[11px] text-muted">общая дата, меняется только для вас</span>
          )}
        </div>
        {status?.enabled === false && (
          <p role="alert" className="text-[12px] text-warning">Сирин не подключён на сервере: нужен токен SalesWiki (SALESWIKI_API_TOKEN).</p>
        )}
        {note && <p role="status" className="text-[12px] text-success">{note}</p>}
        {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}

        <label className="flex items-center gap-2 h-9 rounded-md border border-[var(--border-color)] bg-[var(--bg-input)] px-2">
          <Search className="w-3.5 h-3.5 text-muted" />
          <input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Поиск по названию" aria-label="Поиск PRD"
            className="flex-1 bg-transparent text-[12.5px] text-primary outline-none" />
        </label>

        {docs === null ? (
          <p className="flex items-center gap-2 text-[12.5px] text-muted"><Loader2 className="w-4 h-4 animate-spin" /> Загружаю…</p>
        ) : shown.length === 0 ? (
          <p className="text-[12.5px] text-muted py-6 text-center">
            {docs.length === 0 ? "Синхронизированных PRD пока нет — нажмите «Обновить»." : "Ничего не найдено."}
          </p>
        ) : (
          <ul className="space-y-1" aria-label="PRD из Сирин">
            {shown.map((d) => (
              <li key={d.documentId} className="flex items-center gap-2 rounded-md border border-[var(--border-subtle)] hover:border-cyan-500/60">
                <button type="button" onClick={() => pick(d)} disabled={picking !== null}
                  className="flex-1 min-w-0 text-left px-3 py-2 cursor-pointer disabled:cursor-wait">
                  <span className="flex items-center gap-1.5 text-[12.5px] text-primary">
                    {picking === d.documentId ? <Loader2 className="w-3.5 h-3.5 animate-spin shrink-0" /> : <FileText className="w-3.5 h-3.5 text-cyan-400 shrink-0" />}
                    <span className="truncate">{d.title}</span>
                  </span>
                  <span className="block text-[11px] font-mono text-muted">
                    изменён {fmtDate(d.updatedAt)} · ревизия {d.revision} · {d.chars.toLocaleString("ru-RU")} симв.
                  </span>
                </button>
                <a href={d.url} target="_blank" rel="noreferrer" title="Открыть в SalesWiki" aria-label={`Открыть «${d.title}» в SalesWiki`}
                  className="p-2 text-muted hover:text-primary shrink-0">
                  <ExternalLink className="w-3.5 h-3.5" />
                </a>
              </li>
            ))}
          </ul>
        )}
      </div>
    </Modal>
  );
}
