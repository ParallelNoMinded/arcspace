import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AlertTriangle, BookOpen, FileSpreadsheet, GraduationCap, ListChecks, Loader2, RefreshCw, Sparkles, Upload } from "lucide-react";
import { listProjects, streamJob, type ProjectListItem } from "../services/api";
import {
  analyzeCalibrationRun,
  createCalibrationRun,
  getCalibrationRun,
  listCalibrationRuns,
  type CalibGroupStat,
  type CalibrationProposal,
  type CalibrationRun,
} from "../services/calibrationApi";
import { renderPrdMarkdown } from "../components/PrdView";
import { ProposalList } from "../components/calibration/ProposalList";
import { EstimationGuideView } from "../components/calibration/EstimationGuideView";
import { usageDetails, usageLabel } from "../utils/hermesUsage";

// Калибровка Hermes (ADR-031): проект ArcSpace (PRD + WBS) против утверждённой
// оценки «Доли» (CSV). Сравнение — сразу и без ИИ; затем Hermes разбирает
// расхождения и предлагает правки руководства по оценке — их принимает или
// отклоняет человек (ADR-032).

const fmt = (h: number) => (Math.round(h * 10) / 10).toLocaleString("ru-RU");
const pct = (x: number) => `${Math.round(x * 100)}%`;
const signed = (x: number) => `${x > 0 ? "+" : ""}${x.toLocaleString("ru-RU")}%`;

const STATUS: Record<CalibrationRun["status"], { label: string; badge: string }> = {
  compared: { label: "сравнено", badge: "badge-neutral" },
  analyzing: { label: "Hermes анализирует", badge: "badge-info" },
  done: { label: "отчёт готов", badge: "badge-success" },
  failed: { label: "ошибка анализа", badge: "badge-warning" },
};

type DetailTab = "pairs" | "added" | "removed";
type View = "runs" | "guide";

export function CalibrationPage() {
  const [projects, setProjects] = useState<ProjectListItem[]>([]);
  const [projectId, setProjectId] = useState("");
  const [track, setTrack] = useState<"full" | "ai">("full");
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [runs, setRuns] = useState<CalibrationRun[]>([]);
  const [run, setRun] = useState<CalibrationRun | null>(null);
  const [progress, setProgress] = useState<string[]>([]);
  const [tab, setTab] = useState<DetailTab>("pairs");
  const [view, setView] = useState<View>("runs");
  const fileRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    listProjects().then(setProjects).catch(() => setProjects([]));
  }, []);

  const loadRuns = useCallback(() => {
    listCalibrationRuns(projectId || undefined).then(setRuns).catch(() => setRuns([]));
  }, [projectId]);
  useEffect(() => { loadRuns(); }, [loadRuns]);

  const openRun = useCallback(async (id: string) => {
    setError(null);
    try {
      setRun(await getCalibrationRun(id));
      setProgress([]);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, []);

  // Пока Hermes анализирует — ход работы из ленты задачи и опрос статуса прогона.
  useEffect(() => {
    if (!run || run.status !== "analyzing" || !run.jobId) return;
    let alive = true;
    (async () => {
      try {
        for await (const msg of streamJob(run.jobId!)) {
          if (!alive) return;
          const d = (msg.data ?? {}) as { message?: string };
          if (msg.event === "progress" && d.message) setProgress((p) => [...p.slice(-30), d.message!]);
          if (["done", "failed", "canceled"].includes(msg.event)) break;
        }
      } catch { /* поток оборвался — статус догонит опрос */ }
    })();
    const timer = window.setInterval(async () => {
      try {
        const next = await getCalibrationRun(run.id);
        if (!alive) return;
        if (next.status !== "analyzing") {
          setRun(next);
          loadRuns();
        }
      } catch { /* повторим */ }
    }, 5000);
    return () => { alive = false; window.clearInterval(timer); };
  }, [run, loadRuns]);

  const submit = async () => {
    if (!projectId || !file) return;
    setBusy(true);
    setError(null);
    try {
      const created = await createCalibrationRun(projectId, track, file);
      setRun(created);
      setProgress([]);
      setFile(null);
      if (fileRef.current) fileRef.current.value = "";
      loadRuns();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const reanalyze = async () => {
    if (!run) return;
    try {
      setRun(await analyzeCalibrationRun(run.id));
      setProgress([]);
      loadRuns();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  };

  const onDecided = useCallback((p: CalibrationProposal) => {
    setRun((r) => {
      if (!r || r.id !== p.runId) return r;
      const proposals = (r.proposals ?? []).map((x) => (x.id === p.id ? p : x));
      const count = (s: CalibrationProposal["status"]) => proposals.filter((x) => x.status === s).length;
      return { ...r, proposals, proposalStats: { pending: count("pending"), accepted: count("accepted"), rejected: count("rejected") } };
    });
    loadRuns();
  }, [loadRuns]);

  const projectsWithTitle = useMemo(
    () => projects.map((p) => ({ id: p.id, title: p.title || p.requirements.slice(0, 60) || p.id })),
    [projects],
  );

  return (
    <div className="h-full overflow-y-auto bg-page" data-testid="calibration-page">
      <div className="max-w-[1400px] mx-auto px-6 py-6 space-y-5">
        <header>
          <h1 className="flex items-center gap-2 text-[18px] font-semibold text-heading">
            <GraduationCap className="w-5 h-5 text-[var(--accent)]" /> Калибровка Hermes
          </h1>
          <p className="mt-1 text-[12.5px] text-secondary max-w-3xl leading-relaxed">
            Сравните WBS проекта ArcSpace с утверждённой экспертами оценкой из «Доли» (выгрузка проекта в CSV).
            ArcSpace сразу покажет расхождения, а Hermes разберёт их причины и предложит правила для руководства по оценке.
            Принятые вами правила Hermes применит в следующих оценках.
          </p>
          <div className="mt-3 flex gap-1 border-b border-[var(--border-subtle)]" role="tablist" aria-label="Раздел калибровки">
            {([["runs", "Прогоны", ListChecks], ["guide", "Руководство по оценке", BookOpen]] as const).map(([id, label, Icon]) => (
              <button key={id} type="button" role="tab" aria-selected={view === id} onClick={() => setView(id)}
                className={`inline-flex items-center gap-1.5 px-3 py-1.5 text-[12.5px] border-b-2 -mb-px cursor-pointer ${view === id ? "border-[var(--accent)] text-[var(--accent)]" : "border-transparent text-secondary hover:text-primary"}`}>
                <Icon className="w-3.5 h-3.5" /> {label}
              </button>
            ))}
          </div>
        </header>

        {view === "guide" ? <EstimationGuideView /> : (
        <div className="grid gap-5 lg:grid-cols-[340px_1fr]">
          <aside className="space-y-4 min-w-0">
            <section className="rounded-lg border border-panel bg-panel p-4 space-y-3" aria-label="Новый прогон">
              <label className="block">
                <span className="text-[10.5px] font-mono uppercase tracking-wider text-muted">Проект ArcSpace (PRD и WBS)</span>
                <select value={projectId} onChange={(e) => setProjectId(e.target.value)} aria-label="Проект"
                  className="mt-1 w-full h-9 rounded-md border border-[var(--border-color)] bg-[var(--bg-input)] px-2 text-[12.5px] text-primary">
                  <option value="">— выберите проект —</option>
                  {projectsWithTitle.map((p) => <option key={p.id} value={p.id}>{p.title}</option>)}
                </select>
              </label>
              <div>
                <span className="text-[10.5px] font-mono uppercase tracking-wider text-muted">С какой оценкой ArcSpace сравнивать</span>
                <div className="mt-1 flex gap-1 rounded-md border border-[var(--border-color)] p-0.5" role="radiogroup" aria-label="Набор задач">
                  {(["full", "ai"] as const).map((t) => (
                    <button key={t} type="button" role="radio" aria-checked={track === t} onClick={() => setTrack(t)}
                      className={`flex-1 px-2 py-1 rounded text-[12px] cursor-pointer ${track === t ? "bg-[var(--accent-bg)] text-[var(--accent)]" : "text-secondary hover:text-primary"}`}>
                      {t === "full" ? "Полная разработка" : "AI-разработка"}
                    </button>
                  ))}
                </div>
              </div>
              <label className="block">
                <span className="text-[10.5px] font-mono uppercase tracking-wider text-muted">Оценка «Доли» (CSV)</span>
                <span className="mt-1 flex items-center gap-2 rounded-md border border-dashed border-[var(--border-color)] px-3 py-2 text-[12.5px] text-secondary cursor-pointer hover:border-[var(--accent)]">
                  <FileSpreadsheet className="w-4 h-4 shrink-0" />
                  <span className="truncate">{file ? file.name : "Выбрать файл…"}</span>
                  <input ref={fileRef} type="file" accept=".csv,text/csv" className="sr-only" aria-label="CSV из Доли"
                    onChange={(e) => setFile(e.target.files?.[0] ?? null)} />
                </span>
              </label>
              <button type="button" onClick={submit} disabled={!projectId || !file || busy}
                className="w-full inline-flex items-center justify-center gap-1.5 h-9 rounded-md bg-[var(--accent)] text-[var(--accent-contrast)] text-[12.5px] font-medium disabled:opacity-50 cursor-pointer disabled:cursor-not-allowed">
                {busy ? <Loader2 className="w-4 h-4 animate-spin" /> : <Upload className="w-4 h-4" />} Сравнить и обучить Hermes
              </button>
              {error && <p role="alert" className="text-[12px] text-danger">{error}</p>}
            </section>

            <section className="rounded-lg border border-panel bg-panel p-3" aria-label="История прогонов">
              <div className="flex items-center justify-between mb-2">
                <span className="text-[10.5px] font-mono uppercase tracking-wider text-muted">{projectId ? "Прогоны проекта" : "Последние прогоны"}</span>
                <button type="button" onClick={loadRuns} className="text-muted hover:text-primary p-0.5 cursor-pointer" aria-label="Обновить"><RefreshCw className="w-3.5 h-3.5" /></button>
              </div>
              {runs.length === 0 ? (
                <p className="text-[12px] text-muted">Прогонов пока нет.</p>
              ) : (
                <ul className="space-y-1">
                  {runs.map((r) => (
                    <li key={r.id}>
                      <button type="button" onClick={() => openRun(r.id)}
                        className={`w-full text-left rounded-md border px-2.5 py-1.5 cursor-pointer ${run?.id === r.id ? "border-[var(--accent)] bg-[var(--accent-bg)]" : "border-[var(--border-subtle)] hover:border-[var(--border-color)]"}`}>
                        <span className="flex items-center gap-1.5">
                          <span className="text-[12.5px] text-primary truncate flex-1">{r.projectTitle || r.fileName}</span>
                          <span className={`badge ${STATUS[r.status].badge} leading-none`}>{STATUS[r.status].label}</span>
                        </span>
                        <span className="block text-[11px] font-mono text-muted">
                          {new Date(r.createdAt).toLocaleString("ru-RU", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" })}
                          {r.comparison && <> · {signed(r.comparison.metrics.deltaPercent)} к экспертам</>}
                          {r.proposalStats?.pending > 0 && <> · <span className="text-[var(--info)]">ждут решения: {r.proposalStats.pending}</span></>}
                        </span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </section>
          </aside>

          <main className="min-w-0">
            {!run ? (
              <div className="rounded-lg border border-dashed border-panel p-12 text-center text-[12.5px] text-muted">
                Выберите проект и загрузите CSV из «Доли» — или откройте прогон из истории.
              </div>
            ) : (
              <RunView run={run} progress={progress} tab={tab} setTab={setTab} onReanalyze={reanalyze} onDecided={onDecided} />
            )}
          </main>
        </div>
        )}
      </div>
    </div>
  );
}

function RunView({ run, progress, tab, setTab, onReanalyze, onDecided }: {
  run: CalibrationRun;
  progress: string[];
  tab: DetailTab;
  setTab: (t: DetailTab) => void;
  onReanalyze: () => void;
  onDecided: (p: CalibrationProposal) => void;
}) {
  const c = run.comparison;
  const m = c?.metrics;
  const report = useMemo(() => (run.report ? renderPrdMarkdown(run.report).html : ""), [run.report]);
  const pairs = useMemo(
    () => [...(c?.pairs ?? [])].sort((a, b) => Math.abs(b.arcHours - b.expertHours) - Math.abs(a.arcHours - a.expertHours)),
    [c?.pairs],
  );
  return (
    <div className="space-y-4" data-testid="calibration-run">
      <div className="flex flex-wrap items-center gap-2 text-[12.5px] text-secondary">
        <span className="text-primary font-medium">{run.projectTitle}</span>
        <span>против «{run.expertProjectName || run.fileName}»</span>
        <span className="badge badge-neutral">{run.track === "ai" ? "AI-разработка" : "полная разработка"}</span>
        <span className={`badge ${STATUS[run.status].badge}`}>{STATUS[run.status].label}</span>
        {c?.mlDelivery && <span className="badge badge-neutral">ML Delivery при загрузке CSV: {c.mlDelivery.hasDS ? c.mlDelivery.approved ? `утверждён, версия ${c.mlDelivery.docsVersion}` : "не утверждён" : "DS-части нет"}</span>}
        {usageLabel(run.usage) && (
          <span className="text-[12px] text-muted" title={usageDetails(run.usage)} data-testid="calibration-usage">Hermes: {usageLabel(run.usage)}</span>
        )}
      </div>

      {m && (
        <div className="grid gap-2 grid-cols-2 md:grid-cols-4" aria-label="Метрики">
          <Metric label="Часы ArcSpace / экспертов" value={`${fmt(m.arcHours)} / ${fmt(m.expertHours)}`} hint={`${signed(m.deltaPercent)} к экспертам`} tone={Math.abs(m.deltaPercent) > 25 ? "warn" : "ok"} />
          <Metric label="Задач ArcSpace / экспертов" value={`${m.arcTasks} / ${m.expertTasks}`} hint={`на историю: ${fmt(m.arcTasksPerStory)} / ${fmt(m.expertTasksPerStory)}`} />
          <Metric label="Медиана часов задачи" value={`${fmt(m.arcMedianHours)} / ${fmt(m.expertMedianHours)}`} hint={m.pairMedianRatio ? `в парах ArcSpace ×${fmt(m.pairMedianRatio)}` : undefined} />
          <Metric label="Полнота / точность" value={`${pct(m.recall)} / ${pct(m.precision)}`} hint={`сопоставлено задач: ${m.matchedTasks}, историй: ${m.matchedStories}`} />
        </div>
      )}

      {run.status === "analyzing" && (
        <div className="rounded-lg border border-[var(--info-border)] bg-[var(--info-bg)] px-3 py-2 text-[12.5px] text-[var(--info)]" role="status">
          <p className="flex items-center gap-2"><Loader2 className="w-3.5 h-3.5 animate-spin" /> Hermes разбирает расхождения и готовит предложения к руководству…</p>
          {progress.length > 0 && <ul className="mt-1 space-y-0.5 text-[12px]">{progress.slice(-5).map((p, i) => <li key={i}>· {p}</li>)}</ul>}
        </div>
      )}
      {run.status === "failed" && (
        <div className="rounded-lg border border-[var(--warning-border)] bg-[var(--warning-bg)] px-3 py-2 text-[12.5px] text-[var(--warning)] flex items-start gap-2" role="alert">
          <AlertTriangle className="w-3.5 h-3.5 mt-0.5 shrink-0" />
          <span className="flex-1">Анализ не удался: {run.error}</span>
          <button type="button" onClick={onReanalyze} className="underline cursor-pointer shrink-0">Повторить</button>
        </div>
      )}
      {run.status === "compared" && (
        <div className="rounded-lg border border-panel bg-panel px-3 py-2 text-[12.5px] text-secondary flex items-center gap-2">
          <span className="flex-1">Сравнение готово. Hermes ещё не анализировал этот прогон.</span>
          <button type="button" onClick={onReanalyze} className="inline-flex items-center gap-1 text-[var(--accent)] cursor-pointer"><Sparkles className="w-3.5 h-3.5" /> Обучить Hermes</button>
        </div>
      )}

      {run.status === "done" && (
        <section className="rounded-lg border border-panel bg-panel" aria-label="Отчёт Hermes">
          <h2 className="flex items-center gap-2 px-4 pt-3 text-[13px] font-semibold text-heading"><Sparkles className="w-4 h-4 text-[var(--accent)]" /> Отчёт Hermes</h2>
          <article className="prd-markdown px-4 py-3" dangerouslySetInnerHTML={{ __html: report }} />
        </section>
      )}

      {run.status === "done" && <ProposalList proposals={run.proposals ?? []} onDecided={onDecided} />}

      {c && (
        <div className="grid gap-4 xl:grid-cols-2">
          <GroupTable title="По ролям" rows={c.byRole ?? []} />
          <GroupTable title="По эпикам (названия экспертов)" rows={c.byEpic ?? []} />
        </div>
      )}

      {c && (
        <section className="rounded-lg border border-panel bg-panel" aria-label="Задачи">
          <div className="flex gap-1 px-3 pt-2 border-b border-[var(--border-subtle)]" role="tablist">
            {([["pairs", `Пары (${c.pairs?.length ?? 0})`], ["added", `Добавили эксперты (${c.added?.length ?? 0})`], ["removed", `Убрали эксперты (${c.removed?.length ?? 0})`]] as const).map(([id, label]) => (
              <button key={id} type="button" role="tab" aria-selected={tab === id} onClick={() => setTab(id)}
                className={`px-3 py-1.5 text-[12px] border-b-2 -mb-px cursor-pointer ${tab === id ? "border-[var(--accent)] text-[var(--accent)]" : "border-transparent text-secondary hover:text-primary"}`}>
                {label}
              </button>
            ))}
          </div>
          <div className="max-h-[480px] overflow-y-auto">
            {tab === "pairs" ? (
              <table className="w-full text-[12px]">
                <thead className="sticky top-0 bg-[var(--bg-elevated)] text-muted text-left">
                  <tr><th className="px-3 py-1.5 font-normal">История</th><th className="px-3 py-1.5 font-normal">ArcSpace</th><th className="px-3 py-1.5 font-normal text-right">ч</th><th className="px-3 py-1.5 font-normal">Эксперты</th><th className="px-3 py-1.5 font-normal text-right">ч</th></tr>
                </thead>
                <tbody>
                  {pairs.map((p, i) => (
                    <tr key={i} className="border-t border-[var(--border-subtle)] align-top">
                      <td className="px-3 py-1.5 text-muted">{p.story}</td>
                      <td className="px-3 py-1.5 text-primary">{p.arcTask}</td>
                      <td className={`px-3 py-1.5 text-right font-mono ${p.arcHours > p.expertHours ? "text-warning" : p.arcHours < p.expertHours ? "text-[var(--info)]" : ""}`}>{fmt(p.arcHours)}</td>
                      <td className="px-3 py-1.5 text-primary">{p.expertTask}</td>
                      <td className="px-3 py-1.5 text-right font-mono">{fmt(p.expertHours)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            ) : (
              <TaskList rows={(tab === "added" ? c.added : c.removed) ?? []} />
            )}
          </div>
        </section>
      )}
    </div>
  );
}

function Metric({ label, value, hint, tone }: { label: string; value: string; hint?: string; tone?: "ok" | "warn" }) {
  return (
    <div className={`rounded-lg border px-3 py-2 ${tone === "warn" ? "border-[var(--warning-border)] bg-[var(--warning-bg)]" : "border-panel bg-panel"}`}>
      <p className="text-[10.5px] font-mono uppercase tracking-wider text-muted">{label}</p>
      <p className="mt-0.5 font-mono text-[16px] font-semibold text-heading">{value}</p>
      {hint && <p className="text-[11.5px] text-secondary">{hint}</p>}
    </div>
  );
}

function GroupTable({ title, rows }: { title: string; rows: CalibGroupStat[] }) {
  return (
    <section className="rounded-lg border border-panel bg-panel" aria-label={title}>
      <h3 className="px-3 pt-2 text-[11px] font-mono uppercase tracking-wider text-muted">{title}</h3>
      <table className="w-full text-[12px] mt-1">
        <thead className="text-muted text-left">
          <tr><th className="px-3 py-1 font-normal"></th><th className="px-3 py-1 font-normal text-right">ArcSpace, ч</th><th className="px-3 py-1 font-normal text-right">Эксперты, ч</th><th className="px-3 py-1 font-normal text-right">Задач</th></tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.name} className="border-t border-[var(--border-subtle)]">
              <td className="px-3 py-1.5 text-primary">{r.name}</td>
              <td className={`px-3 py-1.5 text-right font-mono ${r.arcHours > r.expertHours * 1.25 ? "text-warning" : r.arcHours < r.expertHours * 0.75 ? "text-[var(--info)]" : ""}`}>{fmt(r.arcHours)}</td>
              <td className="px-3 py-1.5 text-right font-mono">{fmt(r.expertHours)}</td>
              <td className="px-3 py-1.5 text-right font-mono text-secondary">{r.arcTasks} / {r.expertTasks}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

function TaskList({ rows }: { rows: { epic: string; story: string; task: string; role?: string; hours: number }[] }) {
  if (rows.length === 0) return <p className="px-3 py-4 text-[12px] text-muted">Нет.</p>;
  return (
    <table className="w-full text-[12px]">
      <thead className="sticky top-0 bg-[var(--bg-elevated)] text-muted text-left">
        <tr><th className="px-3 py-1.5 font-normal">История</th><th className="px-3 py-1.5 font-normal">Задача</th><th className="px-3 py-1.5 font-normal">Роль</th><th className="px-3 py-1.5 font-normal text-right">ч</th></tr>
      </thead>
      <tbody>
        {rows.map((r, i) => (
          <tr key={i} className="border-t border-[var(--border-subtle)] align-top">
            <td className="px-3 py-1.5 text-muted">{r.story}</td>
            <td className="px-3 py-1.5 text-primary">{r.task}</td>
            <td className="px-3 py-1.5 text-secondary">{r.role}</td>
            <td className="px-3 py-1.5 text-right font-mono">{fmt(r.hours)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
