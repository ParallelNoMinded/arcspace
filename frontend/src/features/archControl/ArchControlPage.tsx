// «Контроль архитектуры»: экран руководителя архитектуры. Паспорт PRD с
// альтернативами, матрица нормальных и ненормальных дрейфов, графы проекта и
// трассировка историй. Модуль самостоятельный: получает projectId и ходит
// только в свой API-клиент (./api).

import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { AlertTriangle, Code2, FileSearch, GitCompare, ListChecks, Loader2, Network, RefreshCw, Shield, ShieldCheck, Stamp, Table2 } from "lucide-react";
import { ModelPickerModal } from "../../components/ModelPickerModal";
import type { ModelChoice } from "../../domain/modelPick";
import { archControlApi } from "./api";
import { mlDeliveryApi } from "../mlDelivery/api";
import { mlBadge, mlFlagText } from "../mlDelivery/MLDeliveryFlag";
import { trustIndex } from "./metrics";
import type { DecisionDraft, GraphResponse, Passport, Revision } from "./types";
import type { FixTab } from "./FindingActions";
import { PassportView } from "./PassportView";
import { DriftView } from "./DriftView";
import { GraphView } from "./GraphView";
import { TraceView } from "./TraceView";
import { ControlViewsTab } from "./ControlViewsTab";
import { WbsPlanTab } from "./WbsPlanTab";
import { CodeDriftTab } from "./CodeDriftTab";

type Tab = "overview" | "passport" | "drift" | "graph" | "views" | "plan" | "code" | "trace";

const TABS: { id: Tab; label: string; icon: ReactNode }[] = [
  { id: "overview", label: "Обзор", icon: <ShieldCheck className="w-3.5 h-3.5" /> },
  { id: "passport", label: "Паспорт PRD", icon: <FileSearch className="w-3.5 h-3.5" /> },
  { id: "drift", label: "Дрейфы", icon: <GitCompare className="w-3.5 h-3.5" /> },
  { id: "graph", label: "Графы", icon: <Network className="w-3.5 h-3.5" /> },
  { id: "views", label: "Схемы контроля", icon: <Shield className="w-3.5 h-3.5" /> },
  { id: "plan", label: "План работ", icon: <ListChecks className="w-3.5 h-3.5" /> },
  { id: "code", label: "Код", icon: <Code2 className="w-3.5 h-3.5" /> },
  { id: "trace", label: "Трассировка", icon: <Table2 className="w-3.5 h-3.5" /> },
];

function Gauge({ score }: { score: number }) {
  const c = 2 * Math.PI * 19;
  const color = score >= 85 ? "var(--success)" : score >= 60 ? "var(--warning)" : "var(--danger)";
  return (
    <svg viewBox="0 0 46 46" className="w-12 h-12" aria-hidden="true">
      <circle cx="23" cy="23" r="19" fill="none" stroke="var(--border-color)" strokeWidth="5" />
      <circle cx="23" cy="23" r="19" fill="none" stroke={color} strokeWidth="5" strokeLinecap="round" strokeDasharray={c} strokeDashoffset={c * (1 - score / 100)} transform="rotate(-90 23 23)" />
    </svg>
  );
}

export function ArchControlPage({ projectId, onFix, onOpenMLDelivery, onOpenWBS }: { projectId: string; onFix?: (tab: FixTab, feedback: string) => void; onOpenMLDelivery?: () => void; onOpenWBS?: () => void }) {
  const [tab, setTab] = useState<Tab>("overview");
  const [data, setData] = useState<GraphResponse | null>(null);
  const [passport, setPassport] = useState<Passport | null>(null);
  const [revisions, setRevisions] = useState<Revision[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [extracting, setExtracting] = useState(false);
  const [picker, setPicker] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [mlFlag, setMlFlag] = useState("");
  const [mlEstimate, setMlEstimate] = useState(false); // документы утверждены, ждёт проверки оценка: это делается на странице WBS

  const load = useCallback(async () => {
    setError("");
    try {
      const [g, p, r] = await Promise.all([archControlApi.graph(projectId), archControlApi.passport(projectId), archControlApi.revisions(projectId)]);
      setData(g); setPassport(p); setRevisions(r);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, [projectId]);

  useEffect(() => { setLoading(true); load(); }, [load]);

  // Флаг ML Delivery: не блокирует ничего, только напоминает; ошибка загрузки его просто скрывает.
  useEffect(() => {
    let alive = true;
    setMlFlag(""); setMlEstimate(false);
    mlDeliveryApi.get(projectId).then(({ state }) => {
      if (alive && state.hasDS) { setMlFlag(mlFlagText(mlBadge(state))); setMlEstimate(mlBadge(state) === "estimate"); }
    }).catch(() => undefined);
    return () => { alive = false; };
  }, [projectId]);

  const run = async (fn: () => Promise<Passport | void>, done?: string) => {
    setBusy(true); setError("");
    try {
      const p = await fn();
      if (p) setPassport(p);
      await load();
      if (done) setNotice(done);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const extract = async (choice: ModelChoice) => {
    setPicker(false); setExtracting(true); setError("");
    try {
      setPassport(await archControlApi.extractPassport(projectId, choice));
      await load();
      setTab("passport");
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setExtracting(false);
    }
  };

  const fixBaseline = () => run(async () => {
    const { rev } = await archControlApi.snapshot(projectId, "baseline");
    await archControlApi.setBaseline(projectId, rev);
  }, "Текущая ревизия зафиксирована как база: дальше изменения без решения будут видны как ненормальный дрейф.");

  const changes = useMemo(() => data?.drift?.changes ?? [], [data]);
  const findings = useMemo(() => data?.findings ?? [], [data]);
  const trust = useMemo(() => trustIndex(findings, changes, passport), [findings, changes, passport]);
  const labels = useMemo(() => new Map((data?.graph.nodes ?? []).map((n) => [n.id, n.label])), [data]);
  const nodeLabel = (id: string) => labels.get(id) ?? id.replace(/^[a-z]+:/, "");

  // Паспорт, созданный решением из находки, ещё не извлечён из PRD.
  const built = !!passport && (passport.runs > 0 || passport.facts.length > 0 || passport.gaps.length > 0);
  const recordDecision = (d: DecisionDraft) => run(() => archControlApi.recordDecision(projectId, d),
    "Решение записано в паспорт: стало ограничением для генерации, граф пересчитан.");

  const queue: { text: string; go: Tab | "ml" | "wbs"; action: string }[] = [
    ...(mlFlag ? [{ text: mlFlag, go: (mlEstimate ? "wbs" : "ml") as "wbs" | "ml", action: "открыть" }] : []),
    ...(built ? [] : [{ text: "Паспорт PRD ещё не построен: схемам не на что опереться", go: "passport" as Tab, action: "построить" }]),
    ...(passport?.gaps.filter((g) => g.status === "open" && g.escalate).map((g) => ({ text: `Пробел ${g.id}: ${g.title}`, go: "passport" as Tab, action: "выбрать альтернативу" })) ?? []),
    ...findings.filter((f) => f.severity === "critical").map((f) => ({ text: f.message, go: "drift" as Tab, action: "критичный дрейф" })),
    ...(data && data.baselineRev === 0 ? [{ text: "База не зафиксирована: дрейф между прогонами не отслеживается", go: "overview" as Tab, action: "зафиксировать" }] : []),
  ];

  if (loading) {
    return <div className="h-full flex items-center justify-center text-secondary"><Loader2 className="w-5 h-5 animate-spin mr-2" />Загрузка графа проекта…</div>;
  }

  return (
    <div className="h-full overflow-y-auto bg-page">
      <div className="max-w-[1400px] mx-auto px-6 py-6 space-y-5">
        <header className="flex flex-wrap items-center gap-x-8 gap-y-3 rounded-lg border border-panel bg-panel px-5 py-4">
          <div className="min-w-0">
            <div className="text-[10.5px] font-mono uppercase tracking-wider text-muted">Контроль архитектуры</div>
            <h1 className="text-[18px] font-semibold text-heading">Доверие к схемам и WBS</h1>
          </div>
          <div className="flex items-center gap-3">
            <Gauge score={trust.score} />
            <div><div className="text-[10.5px] uppercase tracking-wider text-muted">Индекс доверия</div><div className="font-mono text-[18px] font-semibold text-primary">{trust.score} / 100</div></div>
          </div>
          <div><div className="text-[10.5px] uppercase tracking-wider text-muted">Ненормальные дрейфы</div><div className="font-mono text-[18px] font-semibold text-primary">{trust.abnormal} <span className="text-[12px] text-muted font-normal">{trust.critical} крит.</span></div></div>
          <div><div className="text-[10.5px] uppercase tracking-wider text-muted">Пробелы PRD</div><div className="font-mono text-[18px] font-semibold text-primary">{passport ? `${trust.openGaps} из ${passport.gaps.length}` : "—"}</div></div>
          <div><div className="text-[10.5px] uppercase tracking-wider text-muted">Ревизия</div><div className="font-mono text-[18px] font-semibold text-primary">r{data?.latestRev ?? 0} <span className="text-[12px] text-muted font-normal">{data?.baselineRev ? `база r${data.baselineRev}` : "база не задана"}</span></div></div>
          <div><div className="text-[10.5px] uppercase tracking-wider text-muted">Prod-пакет</div>{trust.gateOpen ? <span className="badge badge-success">можно выпускать</span> : <span className="badge badge-danger">заблокирован</span>}</div>
          <div className="ml-auto flex gap-2">
            <button type="button" onClick={() => setPicker(true)} disabled={extracting || busy} className="inline-flex items-center gap-1.5 h-8 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-primary hover:border-[var(--accent)] cursor-pointer disabled:opacity-50">
              {extracting ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <RefreshCw className="w-3.5 h-3.5" />}{built ? "Обновить паспорт" : "Построить паспорт"}
            </button>
            <button type="button" onClick={fixBaseline} disabled={busy} title="Сохранить текущий граф и сделать его базой: дальнейшие изменения сравниваются с ним" className="inline-flex items-center gap-1.5 h-8 px-3 rounded-md bg-[var(--accent)] text-[var(--accent-contrast)] text-[12.5px] font-medium cursor-pointer disabled:opacity-50">
              <Stamp className="w-3.5 h-3.5" /> Зафиксировать базу
            </button>
          </div>
        </header>

        {extracting && <p className="text-[12.5px] text-secondary flex items-center gap-2"><Loader2 className="w-3.5 h-3.5 animate-spin" />Строю паспорт: несколько прогонов модели и сверка цитат с PRD. Обычно 1–3 минуты.</p>}
        {error && <p className="flex items-center gap-2 text-[12.5px] text-danger"><AlertTriangle className="w-4 h-4" />{error}</p>}
        {notice && <p className="text-[12.5px] text-success">{notice}</p>}

        <nav className="flex gap-1 border-b border-[var(--border-subtle)]" role="tablist" aria-label="Разделы контроля">
          {TABS.map((t) => (
            <button key={t.id} type="button" role="tab" aria-selected={tab === t.id} onClick={() => { setTab(t.id); setNotice(""); }}
              className={`inline-flex items-center gap-1.5 px-3 h-9 text-[12.5px] border-b-2 -mb-px cursor-pointer ${tab === t.id ? "border-[var(--accent)] text-[var(--accent)]" : "border-transparent text-secondary hover:text-primary"}`}>
              {t.icon}{t.label}
              {t.id === "passport" && trust.openGaps > 0 && <span className="badge badge-warning">{trust.openGaps}</span>}
              {t.id === "drift" && trust.abnormal > 0 && <span className="badge badge-danger">{trust.abnormal}</span>}
            </button>
          ))}
        </nav>

        {tab === "overview" && (
          <div className="grid gap-5 lg:grid-cols-2">
            <section className="rounded-lg border border-panel bg-panel">
              <div className="px-4 py-3 border-b border-[var(--border-subtle)] flex justify-between"><h2 className="text-[16px] font-semibold text-heading">Ждёт вашего решения</h2><span className="badge badge-warning">{queue.length}</span></div>
              {queue.length === 0 ? <p className="p-4 text-[13px] text-success">Очередь пуста.</p> : (
                <ul>{queue.map((q, i) => (
                  <li key={i} className="flex items-center justify-between gap-3 px-4 py-2.5 border-t border-[var(--border-subtle)] first:border-t-0 text-[12.5px]">
                    <span className="text-primary">{q.text}</span>
                    <button type="button" onClick={() => (q.go === "ml" ? onOpenMLDelivery?.() : q.go === "wbs" ? onOpenWBS?.() : q.go === "overview" ? fixBaseline() : q.go === "passport" && !built ? setPicker(true) : setTab(q.go))} className="shrink-0 h-7 px-2.5 rounded-md border border-[var(--border-color)] text-secondary hover:text-primary cursor-pointer">{q.action}</button>
                  </li>
                ))}</ul>
              )}
            </section>
            <section className="rounded-lg border border-panel bg-panel">
              <div className="px-4 py-3 border-b border-[var(--border-subtle)]"><h2 className="text-[16px] font-semibold text-heading">Ревизии графа</h2></div>
              {revisions.length === 0 ? <p className="p-4 text-[13px] text-muted">Ревизий ещё нет: они появляются после генерации схем и решений по паспорту.</p> : (
                <ul className="max-h-80 overflow-y-auto">{revisions.map((r) => (
                  <li key={r.rev} className="flex items-center justify-between gap-3 px-4 py-2 border-t border-[var(--border-subtle)] first:border-t-0 text-[12.5px]">
                    <span className="font-mono text-primary">r{r.rev}</span>
                    <span className="flex-1 text-secondary truncate">{r.reason}{r.author && ` · ${r.author}`}</span>
                    <span className="text-muted font-mono">{r.nodes} узл.</span>
                    {r.baseline ? <span className="badge badge-info">база</span> : (
                      <button type="button" disabled={busy} onClick={() => run(() => archControlApi.setBaseline(projectId, r.rev).then(() => undefined), `База: r${r.rev}`)} className="h-6 px-2 rounded border border-[var(--border-color)] text-[11.5px] text-secondary hover:text-primary cursor-pointer disabled:opacity-50">сделать базой</button>
                    )}
                    <span className="text-muted">{new Date(r.createdAt).toLocaleString("ru-RU", { dateStyle: "short", timeStyle: "short" })}</span>
                  </li>
                ))}</ul>
              )}
            </section>
          </div>
        )}

        {tab === "passport" && (passport ? (
          <PassportView
            passport={passport}
            busy={busy}
            onDecide={(g, a, why) => run(() => archControlApi.decide(projectId, g, a, why), `${g}: выбор зафиксирован и стал ограничением для генерации.`)}
            onReopen={(g) => run(() => archControlApi.reopen(projectId, g))}
            onFact={(f, st) => run(() => archControlApi.setFact(projectId, f, st))}
            onRevoke={(id) => run(() => archControlApi.revokeDecision(projectId, id), `${id} отменено.`)}
          />
        ) : (
          <section className="rounded-lg border border-dashed border-[var(--border-color)] p-6 text-center space-y-3">
            <p className="text-[13px] text-secondary max-w-2xl mx-auto">Паспорт извлекает из PRD факты с цитатами и находит пробелы — решения, которых PRD не принимает. На каждый пробел будет не меньше трёх альтернатив с влиянием на PRD, часы и граф.</p>
            <button type="button" onClick={() => setPicker(true)} disabled={extracting} className="inline-flex items-center gap-1.5 h-9 px-4 rounded-md bg-[var(--accent)] text-[var(--accent-contrast)] text-[13px] font-medium cursor-pointer disabled:opacity-50"><FileSearch className="w-4 h-4" />Построить паспорт</button>
          </section>
        ))}

        {tab === "drift" && data && (
          <DriftView findings={findings} changes={changes} baselineRev={data.baselineRev} nodeLabel={nodeLabel} busy={busy}
            onFix={onFix} onDecide={recordDecision} onPlan={() => setTab("plan")} />
        )}
        {tab === "graph" && data && <GraphView graph={data.graph} />}
        {tab === "views" && <ControlViewsTab projectId={projectId} />}
        {tab === "plan" && <WbsPlanTab projectId={projectId} onChanged={load} />}
        {tab === "code" && <CodeDriftTab projectId={projectId} onChanged={load} />}
        {tab === "trace" && data && <TraceView graph={data.graph} />}
      </div>

      {picker && (
        <ModelPickerModal
          title="Модель для паспорта PRD"
          description="Паспорт строится несколькими прогонами модели; альтернативы сводятся по консенсусу, факты сверяются с текстом PRD."
          confirmLabel="Построить"
          onConfirm={extract}
          onClose={() => setPicker(false)}
        />
      )}
    </div>
  );
}
