import { useState } from "react";
import { Check, ClipboardCheck, Loader2, Pencil, X } from "lucide-react";
import {
  acceptProposal,
  rejectProposal,
  type CalibrationProposal,
  type GuideVersion,
} from "../../services/calibrationApi";

// Предложения Hermes к руководству по оценке (ADR-032): было / стало, доводы,
// решение человека. Руководство меняется только принятием.

export const SECTION_LABEL: Record<string, string> = {
  benchmarks: "Ориентиры экспертов",
  lessons: "Уроки",
};

const ACTION: Record<CalibrationProposal["action"], { label: string; badge: string }> = {
  add: { label: "Добавить правило", badge: "badge-success" },
  update: { label: "Изменить", badge: "badge-info" },
  remove: { label: "Удалить", badge: "badge-warning" },
};

const when = (iso?: string) =>
  iso ? new Date(iso).toLocaleString("ru-RU", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }) : "";

export function ProposalList({ proposals, onDecided }: {
  proposals: CalibrationProposal[];
  onDecided: (p: CalibrationProposal, guide: GuideVersion) => void;
}) {
  const pending = proposals.filter((p) => p.status === "pending").length;
  return (
    <section className="rounded-lg border border-panel bg-panel" aria-label="Предложения к руководству">
      <h2 className="flex items-center gap-2 px-4 pt-3 text-[13px] font-semibold text-heading">
        <ClipboardCheck className="w-4 h-4 text-[var(--accent)]" /> Предложения к руководству по оценке
        {pending > 0 && <span className="badge badge-info">ждут решения: {pending}</span>}
      </h2>
      <p className="px-4 mt-0.5 text-[12px] text-secondary">
        Hermes применит правило в следующих оценках, только если вы его примете. Формулировку можно поправить перед принятием.
      </p>
      {proposals.length === 0 ? (
        <p className="px-4 py-3 text-[12.5px] text-muted">Hermes не предложил изменений — причины в отчёте.</p>
      ) : (
        <ul className="p-3 space-y-2">
          {proposals.map((p) => <ProposalCard key={p.id} p={p} onDecided={onDecided} />)}
        </ul>
      )}
    </section>
  );
}

function ProposalCard({ p, onDecided }: { p: CalibrationProposal; onDecided: (p: CalibrationProposal, guide: GuideVersion) => void }) {
  const [mode, setMode] = useState<"idle" | "edit" | "reject">("idle");
  const [text, setText] = useState(p.text);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const a = ACTION[p.action] ?? ACTION.add;
  const pending = p.status === "pending";

  const decide = async (fn: () => Promise<{ proposal: CalibrationProposal; guide: GuideVersion }>) => {
    setBusy(true);
    setError(null);
    try {
      const r = await fn();
      setMode("idle");
      onDecided(r.proposal, r.guide);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const shownNew = p.status === "accepted" && p.appliedText ? p.appliedText : p.text;

  return (
    <li className={`rounded-md border px-3 py-2 text-[12.5px] ${pending ? "border-[var(--border-color)]" : "border-[var(--border-subtle)] opacity-90"}`}
      data-testid="proposal" data-status={p.status}>
      <div className="flex flex-wrap items-center gap-1.5">
        <span className={`badge ${a.badge}`}>{a.label}{p.ruleId ? ` ${p.ruleId}` : ""}</span>
        {p.section && <span className="text-[11px] text-muted">{SECTION_LABEL[p.section] ?? p.section}</span>}
        <span className="badge badge-neutral">уверенность: {p.confidence}</span>
        <span className="ml-auto text-[11.5px]">
          {p.status === "accepted" && <span className="text-success">Принято · версия {p.appliedVersion} · {p.decidedBy} · {when(p.decidedAt)}</span>}
          {p.status === "rejected" && <span className="text-muted">Отклонено · {p.decidedBy} · {when(p.decidedAt)}</span>}
        </span>
      </div>

      <div className="mt-1.5 space-y-1">
        {p.action !== "add" && p.baseText && (
          <p className={`rounded px-2 py-1 bg-[var(--danger-bg)] ${p.action === "remove" ? "line-through text-secondary" : "text-secondary"}`}>
            <span className="mr-1 text-[10.5px] font-mono uppercase tracking-wider text-muted no-underline">было</span>{p.baseText}
          </p>
        )}
        {p.action !== "remove" && mode !== "edit" && (
          <p className="rounded px-2 py-1 bg-[var(--success-bg)] text-primary">
            <span className="mr-1 text-[10.5px] font-mono uppercase tracking-wider text-muted">{p.action === "add" ? "новое" : "стало"}</span>{shownNew}
          </p>
        )}
        {mode === "edit" && (
          <textarea value={text} onChange={(e) => setText(e.target.value)} rows={3} aria-label="Формулировка правила"
            className="w-full rounded-md border border-[var(--border-color)] bg-[var(--bg-input)] px-2 py-1 text-[12.5px] text-primary" />
        )}
        {p.evidence && <p className="text-[12px] text-secondary"><span className="text-muted">Доводы: </span>{p.evidence}</p>}
        {p.status === "rejected" && p.decisionNote && <p className="text-[12px] text-muted">Причина: {p.decisionNote}</p>}
      </div>

      {pending && (
        <div className="mt-2 flex flex-wrap items-center gap-2">
          {mode === "reject" ? (
            <>
              <input value={note} onChange={(e) => setNote(e.target.value)} placeholder="Причина (необязательно) — Hermes её учтёт"
                aria-label="Причина отклонения"
                className="flex-1 min-w-[200px] h-8 rounded-md border border-[var(--border-color)] bg-[var(--bg-input)] px-2 text-[12.5px] text-primary" />
              <Btn onClick={() => decide(() => rejectProposal(p.id, note.trim()))} disabled={busy} tone="danger">
                {busy ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <X className="w-3.5 h-3.5" />} Отклонить
              </Btn>
              <Btn onClick={() => setMode("idle")} disabled={busy}>Отмена</Btn>
            </>
          ) : (
            <>
              <Btn onClick={() => decide(() => acceptProposal(p.id, mode === "edit" && text.trim() !== p.text.trim() ? text.trim() : undefined))}
                disabled={busy || (mode === "edit" && !text.trim())} tone="accent">
                {busy ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Check className="w-3.5 h-3.5" />} {mode === "edit" ? "Принять с правкой" : "Принять"}
              </Btn>
              {p.action !== "remove" && mode !== "edit" && (
                <Btn onClick={() => setMode("edit")} disabled={busy}><Pencil className="w-3.5 h-3.5" /> Поправить</Btn>
              )}
              {mode === "edit" ? (
                <Btn onClick={() => { setText(p.text); setMode("idle"); }} disabled={busy}>Отмена</Btn>
              ) : (
                <Btn onClick={() => setMode("reject")} disabled={busy}><X className="w-3.5 h-3.5" /> Отклонить</Btn>
              )}
            </>
          )}
        </div>
      )}
      {error && <p role="alert" className="mt-1 text-[12px] text-danger">{error}</p>}
    </li>
  );
}

function Btn({ children, onClick, disabled, tone }: { children: React.ReactNode; onClick: () => void; disabled?: boolean; tone?: "accent" | "danger" }) {
  const cls = tone === "accent"
    ? "bg-[var(--accent)] text-[var(--accent-contrast)] border-transparent"
    : tone === "danger"
      ? "border-[var(--warning-border)] text-[var(--warning)]"
      : "border-[var(--border-color)] text-secondary hover:text-primary";
  return (
    <button type="button" onClick={onClick} disabled={disabled}
      className={`inline-flex items-center gap-1 h-8 px-2.5 rounded-md border text-[12px] cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed ${cls}`}>
      {children}
    </button>
  );
}
