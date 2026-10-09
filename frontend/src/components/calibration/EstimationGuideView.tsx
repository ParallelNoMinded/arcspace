import { useCallback, useEffect, useState } from "react";
import { History, Loader2, RotateCcw } from "lucide-react";
import {
  getEstimationGuide,
  getGuideVersion,
  rollbackGuide,
  type GuideRule,
  type GuideVersion,
  type GuideVersionInfo,
} from "../../services/calibrationApi";
import { SECTION_LABEL } from "./ProposalList";

// Руководство по оценке (ADR-032): правила, которые Hermes получает при каждой
// генерации WBS, история версий и откат (откат — новая версия).

const when = (iso: string) =>
  new Date(iso).toLocaleString("ru-RU", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });

export function EstimationGuideView({ refreshKey }: { refreshKey?: number }) {
  const [current, setCurrent] = useState<GuideVersion | null>(null);
  const [versions, setVersions] = useState<GuideVersionInfo[]>([]);
  const [shown, setShown] = useState<GuideVersion | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const g = await getEstimationGuide();
      setCurrent(g.current);
      setVersions(g.versions);
      setShown(g.current);
      setError(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, []);
  useEffect(() => { load(); }, [load, refreshKey]);

  const show = async (v: number) => {
    if (v === shown?.version) return;
    try {
      setShown(v === current?.version ? current : await getGuideVersion(v));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  };

  const rollback = async () => {
    if (!shown || !current || shown.version === current.version) return;
    if (!window.confirm(`Вернуть правила версии ${shown.version}? Будет создана версия ${current.version + 1}; история сохранится.`)) return;
    setBusy(true);
    try {
      await rollbackGuide(shown.version);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  if (!current) {
    return error
      ? <p role="alert" className="text-[12.5px] text-danger">{error}</p>
      : <p className="text-[12.5px] text-muted flex items-center gap-2"><Loader2 className="w-4 h-4 animate-spin" /> Загружаю руководство…</p>;
  }
  const isCurrent = shown?.version === current.version;

  return (
    <div className="grid gap-5 lg:grid-cols-[1fr_320px]" data-testid="estimation-guide">
      <section className="rounded-lg border border-panel bg-panel p-4 min-w-0" aria-label="Правила руководства">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="text-[14px] font-semibold text-heading">Версия {shown?.version}</h2>
          {isCurrent ? <span className="badge badge-success">действует</span> : <span className="badge badge-neutral">архив</span>}
          {!isCurrent && (
            <button type="button" onClick={rollback} disabled={busy}
              className="ml-auto inline-flex items-center gap-1 h-8 px-2.5 rounded-md border border-[var(--border-color)] text-[12px] text-secondary hover:text-primary cursor-pointer disabled:opacity-50">
              {busy ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <RotateCcw className="w-3.5 h-3.5" />} Откатить к этой версии
            </button>
          )}
        </div>
        {shown && <p className="mt-0.5 text-[12px] text-secondary">{shown.comment} · {shown.author} · {when(shown.createdAt)}</p>}
        <p className="mt-2 text-[12px] text-muted max-w-3xl">
          Hermes получает действующую версию при каждой генерации WBS и следует ей, если она расходится с общими правилами навыка.
          Правила меняются только принятием предложений калибровки.
        </p>
        {error && <p role="alert" className="mt-2 text-[12px] text-danger">{error}</p>}
        {(["benchmarks", "lessons"] as const).map((sec) => (
          <RuleSection key={sec} title={SECTION_LABEL[sec]} rules={(shown?.rules ?? []).filter((r) => r.section === sec)} />
        ))}
      </section>

      <aside className="rounded-lg border border-panel bg-panel p-3 min-w-0" aria-label="История версий">
        <h3 className="flex items-center gap-1.5 mb-2 text-[10.5px] font-mono uppercase tracking-wider text-muted"><History className="w-3.5 h-3.5" /> История версий</h3>
        <ul className="space-y-1 max-h-[640px] overflow-y-auto">
          {versions.map((v) => (
            <li key={v.version}>
              <button type="button" onClick={() => show(v.version)}
                className={`w-full text-left rounded-md border px-2.5 py-1.5 cursor-pointer ${shown?.version === v.version ? "border-[var(--accent)] bg-[var(--accent-bg)]" : "border-[var(--border-subtle)] hover:border-[var(--border-color)]"}`}>
                <span className="flex items-center gap-1.5 text-[12.5px] text-primary">
                  <span className="font-mono">v{v.version}</span>
                  {v.version === current.version && <span className="badge badge-success leading-none">действует</span>}
                  <span className="ml-auto text-[11px] text-muted">правил: {v.ruleCount}</span>
                </span>
                <span className="block text-[11.5px] text-secondary line-clamp-2">{v.comment}</span>
                <span className="block text-[11px] font-mono text-muted">{v.author} · {when(v.createdAt)}</span>
              </button>
            </li>
          ))}
        </ul>
      </aside>
    </div>
  );
}

function RuleSection({ title, rules }: { title: string; rules: GuideRule[] }) {
  return (
    <div className="mt-4">
      <h3 className="text-[11px] font-mono uppercase tracking-wider text-muted mb-1.5">{title}</h3>
      {rules.length === 0 ? (
        <p className="text-[12.5px] text-muted">Пока нет.</p>
      ) : (
        <ul className="space-y-1.5">
          {rules.map((r) => (
            <li key={r.id} className="rounded-md border border-[var(--border-subtle)] px-3 py-2 text-[12.5px] flex items-start gap-2">
              <span className="font-mono text-[11px] text-muted mt-0.5 w-8 shrink-0">{r.id}</span>
              <span className="flex-1 text-primary">{r.text}</span>
              <span className="shrink-0 text-right text-[11px] text-muted leading-tight">
                подтверждено: {r.confirmations}<br />уверенность: {r.confidence}
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
