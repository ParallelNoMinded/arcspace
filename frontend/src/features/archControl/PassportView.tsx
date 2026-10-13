import { useState } from "react";
import { Check, Lock, RotateCcw, X } from "lucide-react";
import type { Alternative, Gap, Passport } from "./types";
import { DIMENSION_LABELS } from "./types";

interface Props {
  passport: Passport;
  busy: boolean;
  onDecide: (gapId: string, altId: string, rationale: string) => void;
  onReopen: (gapId: string) => void;
  onFact: (factId: string, status: "locked" | "rejected" | "proposed") => void;
  onRevoke?: (decisionId: string) => void;
}

const RISK: Record<string, string> = { low: "низкий", medium: "средний", high: "высокий" };

function hours(n: number) {
  return `${n > 0 ? "+" : ""}${n} ч`;
}

function AltCard({ alt, selected, disabled, onSelect }: { alt: Alternative; selected: boolean; disabled: boolean; onSelect: () => void }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      disabled={disabled}
      onClick={onSelect}
      className={`text-left rounded-md border p-3 flex flex-col gap-2 min-w-0 transition-colors ${
        selected ? "border-[var(--accent)] bg-[var(--accent)]/10" : "border-[var(--border-color)] bg-[var(--bg-elevated)] hover:border-[var(--accent)]/60"
      } ${disabled ? "cursor-default" : "cursor-pointer"}`}
    >
      <div className="flex items-start justify-between gap-2">
        <span className="text-[13px] font-semibold text-primary">{alt.name}</span>
        {alt.recommended && <span className="badge badge-info shrink-0">рекомендовано</span>}
      </div>
      <div className="flex flex-wrap gap-1.5">
        {alt.prdConflict ? <span className="badge badge-warning" title={alt.prdConflict}>конфликт с PRD</span> : <span className="badge badge-success">в рамках PRD</span>}
        <span className="badge badge-neutral">консенсус {alt.votes}</span>
      </div>
      {alt.prdConflict && <p className="text-[12px] text-warning">{alt.prdConflict}</p>}
      {alt.summary && <p className="text-[12px] text-secondary">{alt.summary}</p>}
      {(alt.pros?.length || alt.cons?.length) ? (
        <ul className="text-[12px] text-secondary space-y-0.5">
          {alt.pros?.map((p) => <li key={`p${p}`}><span className="text-success">+</span> {p}</li>)}
          {alt.cons?.map((c) => <li key={`c${c}`}><span className="text-danger">−</span> {c}</li>)}
        </ul>
      ) : null}
      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 text-[11.5px]">
        <dt className="text-muted">WBS</dt><dd className="font-mono text-primary">{hours(alt.hoursDelta)}</dd>
        {alt.affects?.length ? (<><dt className="text-muted">Граф</dt><dd className="text-primary">{alt.affects.join(", ")}</dd></>) : null}
        <dt className="text-muted">Риск</dt><dd className="text-primary">{RISK[alt.risk ?? "medium"]}</dd>
      </dl>
    </button>
  );
}

function GapCard({ gap, busy, onDecide, onReopen }: { gap: Gap; busy: boolean; onDecide: Props["onDecide"]; onReopen: Props["onReopen"] }) {
  const decided = gap.status === "decided";
  const [pick, setPick] = useState(gap.chosen || gap.alternatives.find((a) => a.recommended)?.id || gap.alternatives[0]?.id || "");
  const [rationale, setRationale] = useState("");
  const chosen = gap.alternatives.find((a) => a.id === (decided ? gap.chosen : pick));
  return (
    <article className={`rounded-lg border bg-panel ${decided ? "border-[var(--success-border)]" : "border-panel"}`}>
      <header className="flex flex-wrap justify-between gap-3 p-4 border-b border-[var(--border-subtle)]">
        <div className="min-w-0">
          <div className="text-[10.5px] font-mono uppercase tracking-wider text-muted">{gap.id} · {DIMENSION_LABELS[gap.dim] ?? gap.dim}</div>
          <h3 className="text-[15px] font-semibold text-heading">{gap.title}</h3>
          {gap.why && <p className="mt-1 text-[12.5px] text-secondary max-w-3xl">{gap.why}{gap.citation?.section && <span className="ml-2 font-mono text-[11px] text-[var(--accent)]">{gap.citation.section}</span>}</p>}
        </div>
        <div className="flex items-start gap-1.5">
          {gap.escalate && <span className="badge badge-danger">к руководителю</span>}
          {decided ? <span className="badge badge-success">решено · {gap.decisionId}</span> : <span className="badge badge-warning">пробел</span>}
        </div>
      </header>
      <div role="radiogroup" aria-label={`Альтернативы ${gap.id}`} className="grid gap-2.5 p-3 grid-cols-[repeat(auto-fit,minmax(240px,1fr))]">
        {gap.alternatives.map((alt) => (
          <AltCard key={alt.id} alt={alt} disabled={decided || busy} selected={(decided ? gap.chosen : pick) === alt.id} onSelect={() => setPick(alt.id)} />
        ))}
      </div>
      <footer className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 border-t border-[var(--border-subtle)] text-[12.5px]">
        {decided ? (
          <>
            <span className="text-secondary">Выбрано: <b className="text-primary">{chosen?.name}</b>{gap.decidedBy && ` · ${gap.decidedBy}`} — ограничение для всех схем и WBS</span>
            <button type="button" disabled={busy} onClick={() => onReopen(gap.id)} className="inline-flex items-center gap-1.5 h-8 px-3 rounded-md border border-[var(--border-color)] text-secondary hover:text-primary cursor-pointer disabled:opacity-50">
              <RotateCcw className="w-3.5 h-3.5" /> Открыть заново
            </button>
          </>
        ) : (
          <>
            <input
              id={`rationale-${gap.id}`}
              value={rationale}
              onChange={(e) => setRationale(e.target.value)}
              placeholder="Обоснование (необязательно)"
              className="flex-1 min-w-[200px] h-8 rounded-md border border-[var(--border-color)] bg-[var(--bg-input)] px-2 text-primary"
            />
            <button type="button" disabled={busy || !pick} onClick={() => onDecide(gap.id, pick, rationale)} className="inline-flex items-center gap-1.5 h-8 px-3 rounded-md bg-[var(--accent)] text-[var(--accent-contrast)] font-medium cursor-pointer disabled:opacity-50">
              <Check className="w-3.5 h-3.5" /> Зафиксировать выбор
            </button>
          </>
        )}
      </footer>
    </article>
  );
}

export function PassportView({ passport, busy, onDecide, onReopen, onFact, onRevoke }: Props) {
  const open = passport.gaps.filter((g) => g.status === "open").length;
  const locked = passport.facts.filter((f) => f.status === "locked").length;
  const recorded = (passport.decisions ?? []).filter((d) => !d.gapId && !d.superseded);
  return (
    <div className="space-y-5">
      {recorded.length > 0 && (
        <section className="rounded-lg border border-panel bg-panel">
          <div className="flex items-baseline justify-between gap-3 px-4 py-3 border-b border-[var(--border-subtle)]">
            <h2 className="text-[16px] font-semibold text-heading">Решения по находкам</h2>
            <span className="text-[12px] text-muted">{recorded.length} действует · ограничения для генерации</span>
          </div>
          <ul>
            {recorded.map((d) => (
              <li key={d.id} className="flex items-start gap-3 px-4 py-2.5 border-t border-[var(--border-subtle)] first:border-t-0 text-[12.5px]">
                <span className="font-mono text-[11px] text-[var(--accent)] shrink-0 pt-0.5">{d.id}</span>
                <div className="min-w-0 flex-1">
                  <div className="text-primary"><b>{d.title}:</b> {d.choice}</div>
                  <div className="text-muted">{DIMENSION_LABELS[d.dim] ?? d.dim}{d.rationale && ` · ${d.rationale}`}{d.by && ` · ${d.by}`}</div>
                </div>
                {onRevoke && <button type="button" disabled={busy} onClick={() => onRevoke(d.id)} className="shrink-0 h-6 px-2 rounded border border-[var(--border-color)] text-[11.5px] text-secondary hover:text-primary cursor-pointer disabled:opacity-50">отменить</button>}
              </li>
            ))}
          </ul>
        </section>
      )}
      <section className="space-y-3">
        <div className="flex items-baseline justify-between gap-3">
          <h2 className="text-[16px] font-semibold text-heading">Пробелы PRD</h2>
          <span className="text-[12px] text-muted">{open} открыто из {passport.gaps.length} · альтернативы из {passport.runs} прогонов</span>
        </div>
        {passport.gaps.length === 0 && <p className="text-[13px] text-secondary">Пробелов нет: PRD задаёт всё, что нужно для схем.</p>}
        {[...passport.gaps].sort((a, b) => Number(a.status === "decided") - Number(b.status === "decided") || Number(!!b.escalate) - Number(!!a.escalate)).map((g) => (
          <GapCard key={`${g.id}-${g.status}`} gap={g} busy={busy} onDecide={onDecide} onReopen={onReopen} />
        ))}
      </section>
      <section className="rounded-lg border border-panel bg-panel">
        <div className="flex items-baseline justify-between gap-3 px-4 py-3 border-b border-[var(--border-subtle)]">
          <h2 className="text-[16px] font-semibold text-heading">Факты PRD</h2>
          <span className="text-[12px] text-muted">{passport.facts.length} извлечено · {locked} зафиксировано</span>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-[12.5px]">
            <thead>
              <tr className="text-left text-[10.5px] uppercase tracking-wider text-muted">
                <th className="px-3 py-2">Измерение</th><th className="px-3 py-2">Факт</th><th className="px-3 py-2">Источник</th><th className="px-3 py-2">Статус</th><th className="px-3 py-2" />
              </tr>
            </thead>
            <tbody>
              {passport.facts.map((f) => (
                <tr key={f.id} className={`border-t border-[var(--border-subtle)] ${f.status === "rejected" ? "opacity-50" : ""}`}>
                  <td className="px-3 py-2 text-secondary whitespace-nowrap">{DIMENSION_LABELS[f.dim] ?? f.dim}</td>
                  <td className="px-3 py-2"><b className="text-primary">{f.key}:</b> <span className="text-primary">{f.value}</span></td>
                  <td className="px-3 py-2"><span className="font-mono text-[11px] text-[var(--accent)]" title={f.citation.quote}>{f.citation.section || `строка ${f.citation.line}`}</span></td>
                  <td className="px-3 py-2">
                    {f.status === "locked" ? <span className="badge badge-info">зафиксирован</span> : f.status === "rejected" ? <span className="badge badge-neutral">отклонён</span> : <span className="badge badge-warning">на проверке</span>}
                  </td>
                  <td className="px-3 py-2 whitespace-nowrap text-right">
                    {f.status !== "locked" && (
                      <button type="button" disabled={busy} title="Зафиксировать: станет ограничением для генерации" onClick={() => onFact(f.id, "locked")} className="p-1 rounded text-secondary hover:text-[var(--accent)] cursor-pointer disabled:opacity-50"><Lock className="w-3.5 h-3.5" /></button>
                    )}
                    {f.status !== "rejected" && (
                      <button type="button" disabled={busy} title="Отклонить: факт извлечён неверно" onClick={() => onFact(f.id, "rejected")} className="p-1 rounded text-secondary hover:text-danger cursor-pointer disabled:opacity-50"><X className="w-3.5 h-3.5" /></button>
                    )}
                    {f.status !== "proposed" && (
                      <button type="button" disabled={busy} title="Вернуть на проверку" onClick={() => onFact(f.id, "proposed")} className="p-1 rounded text-secondary hover:text-primary cursor-pointer disabled:opacity-50"><RotateCcw className="w-3.5 h-3.5" /></button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}
