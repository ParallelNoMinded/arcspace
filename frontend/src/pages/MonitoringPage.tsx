import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { Activity, BarChart3, Bell, Bot, FileJson, RefreshCw, ExternalLink, ShieldCheck, History, Waves } from "lucide-react";
import { fetchMonitoringStatus, fetchRecentJobs, checkConsistency, fetchConsistencyHistory } from "../services/api";
import type { MonitoringStatus, RecentJob } from "../types";
import type { ConsistencyReport, ConsistencyHistoryItem } from "../services/api";
import { useTheme } from "../context/ThemeContext";
import { useAuth } from "../hooks/useAuth";
import { useUIState } from "../context/DashboardContext";
import { useDiagramActions } from "../context/DiagramContext";
import { QualityCard, StabilityTabPanel, fmtTs, qVerdict } from "../components/QualityPanels";
import type { C4Tab } from "../types";
import { AlertsPanel, LlmCallsPanel, NativeOverview, ObservabilityStatus, stackSummary } from "../features/monitoring";

export type MonitorTab = "overview" | "alerts" | "jobs" | "llm" | "logs" | "consistency" | "stability";

const TABS: { id: MonitorTab; label: string; icon: ReactNode }[] = [
  { id: "overview", label: "Обзор", icon: <Activity className="w-3.5 h-3.5" /> },
  { id: "alerts", label: "Алерты", icon: <Bell className="w-3.5 h-3.5" /> },
  { id: "jobs", label: "Jobs", icon: <FileJson className="w-3.5 h-3.5" /> },
  { id: "llm", label: "LLM", icon: <Bot className="w-3.5 h-3.5" /> },
  { id: "logs", label: "Логи", icon: <BarChart3 className="w-3.5 h-3.5" /> },
  { id: "consistency", label: "Консистентность", icon: <ShieldCheck className="w-3.5 h-3.5" /> },
  { id: "stability", label: "Стабильность", icon: <Waves className="w-3.5 h-3.5" /> },
];

// Табы уровня проекта — доступны разработчику (остальные только админу).
const PROJECT_TABS: MonitorTab[] = ["consistency", "stability"];

const STATUS_COLOR: Record<string, string> = {
  done: "badge badge-success",
  failed: "badge badge-danger",
  running: "badge badge-info",
  queued: "badge badge-warning",
  canceled: "badge badge-neutral",
};

function grafanaExploreUrl(base: string, datasource: { type: string; uid: string }, query: Record<string, string>, from: string): string {
  const panes = { a: { datasource: datasource.uid, queries: [{ refId: "A", datasource, ...query }], range: { from, to: "now" } } };
  return `${base.replace(/\/$/, "")}/explore?schemaVersion=1&panes=${encodeURIComponent(JSON.stringify(panes))}`;
}

/** Трейс в Grafana Explore (источник Tempo): у Tempo нет своего интерфейса. */
function grafanaTraceUrl(base: string, traceId: string): string {
  return grafanaExploreUrl(base, { type: "tempo", uid: "tempo" }, { queryType: "traceql", query: traceId }, "now-24h");
}

/** GRAFANA_URL — корень Grafana; дашборд «ArcSpace — Overview» из deploy/observability. */
function grafanaOverviewUrl(base: string, theme: string): string {
  return `${base.replace(/\/$/, "")}/d/arcspace-overview?kiosk&theme=${theme}`;
}

function EmptyLokiPanel({ base }: { base: string }) {
  return (
    <div className="flex h-full flex-col gap-3 items-center justify-center text-center p-8">
      <div className="w-12 h-12 rounded-xl bg-cyan-500/10 border border-cyan-500/30 flex items-center justify-center">
        <BarChart3 className="w-5 h-5 text-cyan-400" />
      </div>
      <div className="text-sm font-mono text-secondary max-w-[420px]">
        Логи отображаются в Grafana Explore. Откройте в отдельной вкладке.
      </div>
      <a
        href={grafanaExploreUrl(base, { type: "loki", uid: "loki" }, { expr: '{service_name="arcspace"}' }, "now-1h")}
        target="_blank"
        rel="noreferrer"
        className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-mono rounded-lg border border-accent/30 text-accent hover:bg-accent/10 transition-colors"
      >
        <ExternalLink className="w-3.5 h-3.5" /> Открыть Explore в Grafana
      </a>
    </div>
  );
}


const SEV_STYLE: Record<string, string> = {
  blocker: "border-red-500/50 bg-red-950/20 text-red-300",
  major: "border-amber-500/40 bg-amber-950/20 text-amber-300",
  minor: "border-panel text-muted bg-card",
};

function ConsistencyTabPanel() {
  const { projectId } = useUIState();
  const { onRegenerateTab } = useDiagramActions();
  const [report, setReport] = useState<ConsistencyReport | null>(null);
  const [history, setHistory] = useState<ConsistencyHistoryItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [sevFilter, setSevFilter] = useState<string>("all");

  const loadHistory = useCallback(async () => {
    if (!projectId) return;
    try {
      setHistory(await fetchConsistencyHistory(projectId));
    } catch {
      // истории может не быть — не шумим
    }
  }, [projectId]);

  const runCheck = useCallback(async () => {
    if (!projectId) {
      setError("Откройте проект, чтобы проверить консистентность");
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const rep = await checkConsistency(projectId);
      setReport(rep);
      await loadHistory();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, [projectId, loadHistory]);

  useEffect(() => {
    loadHistory();
  }, [loadHistory]);

  // Без ручной проверки показываем последнюю сохранённую — с разбором Q и находками.
  const [pickedId, setPickedId] = useState<string | null>(null);
  const shown: ConsistencyReport | null = report ?? (() => {
    const h = history.find((x) => x.id === pickedId) ?? history[0];
    return h ? { score: h.score, verdict: h.verdict, findings: h.findings, quality: h.quality } : null;
  })();

  const tabForLocation = (loc?: string): C4Tab | null => {
    if (!loc) return null;
    const head = loc.split(":")[0].trim().toLowerCase();
    const tabs: C4Tab[] = ["c1", "c2", "c3", "deploy", "sequence", "er", "api"];
    if ((tabs as string[]).includes(head)) return head as C4Tab;
    if (head.includes("openapi") || head.includes("spec")) return "api";
    return null;
  };

  const findings = (shown?.findings ?? []).filter(
    (f) => sevFilter === "all" || f.severity === sevFilter
  );
  const scoreColor =
    shown == null
      ? "text-muted"
      : shown.score >= 85 && shown.verdict === "pass"
        ? "text-emerald-400"
        : shown.score >= 60
          ? "text-amber-400"
          : "text-red-400";

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-2">
        <h3 className="text-sm font-semibold text-heading font-mono uppercase tracking-wider">
          Консистентность артефактов
        </h3>
        <button
          onClick={runCheck}
          disabled={loading || !projectId}
          className="ml-auto px-2.5 py-1.5 text-[11px] font-mono rounded-lg border border-panel text-secondary hover:text-accent transition-colors flex items-center gap-1 disabled:opacity-50"
          title="Перепроверить текущее состояние проекта"
        >
          <RefreshCw className={`w-3 h-3 ${loading ? "animate-spin" : ""}`} />
          {loading ? "Проверка..." : "Перепроверить"}
        </button>
      </div>
      <p className="text-[12px] font-mono text-muted">
        Оценка (0–100) — насколько схемы, контракт API и WBS согласованы между собой и с PRD: 100 — противоречий не найдено, принимается от 85 без блокеров.
        Q — полнота и качество артефактов по измерениям (покрытие PRD, связность схем, трассировка в WBS, нормативы): pass от 85. Нажмите измерение, чтобы увидеть, что тянет Q вниз.
      </p>
      {!projectId && (
        <div className="text-xs font-mono text-muted border border-dashed border-panel rounded-lg px-3 py-4 text-center">
          Откройте проект, чтобы проверить консистентность его артефактов.
        </div>
      )}
      {error && (
        <div className="text-xs font-mono text-red-400 border border-red-800/40 bg-red-950/20 rounded-lg px-3 py-2">
          {error}
        </div>
      )}
      {shown && (
        <div className="rounded-xl border border-panel bg-card p-4 flex items-center gap-4">
          <div className={`text-4xl font-mono font-bold ${scoreColor}`}>{shown.score}</div>
          <div>
            <div className={`text-xs font-mono uppercase tracking-wider ${scoreColor}`}>
              {shown.verdict === "pass" ? "принят" : "не принят"}
            </div>
            <div className="text-[11px] font-mono text-muted mt-1">
              порог 85 без блокеров · находок: {shown.findings.length}{!report && " · последняя сохранённая проверка"}
            </div>
          </div>
          <div className="ml-auto flex items-center gap-1">
            {(["all", "blocker", "major", "minor"] as const).map((s) => (
              <button
                key={s}
                onClick={() => setSevFilter(s)}
                className={`px-2 py-1 text-[10.5px] font-mono rounded border transition-colors ${
                  sevFilter === s
                    ? "border-cyan-500/60 text-cyan-300"
                    : "border-panel text-muted hover:text-primary"
                }`}
              >
                {s === "all" ? "все" : s}
              </button>
            ))}
          </div>
        </div>
      )}
      {shown?.quality && <QualityCard quality={shown.quality} />}
      {shown && shown.findings.length === 0 && (
        <p className="text-[12px] font-mono text-muted">Противоречий нет. Если Q ниже 85 — причина в полноте артефактов, а не в противоречиях: смотрите измерения Q выше.</p>
      )}
      {findings.map((f, i) => {
        const tab = tabForLocation(f.location);
        return (
          <div key={i} className={`rounded-lg border px-3 py-2 ${SEV_STYLE[f.severity] ?? SEV_STYLE.minor}`}>
            <div className="flex items-center gap-2">
              <span className="text-[10px] font-mono uppercase tracking-wider opacity-80">
                {f.severity} · {f.category}
              </span>
              {tab && onRegenerateTab && (
                <button
                  onClick={() => onRegenerateTab(tab)}
                  className="ml-auto text-[10.5px] font-mono underline hover:text-accent"
                  title="Перегенерировать диаграмму"
                >
                  Перегенерировать
                </button>
              )}
            </div>
            <div className="text-[12px] font-mono mt-1">{f.message}</div>
            {f.location && <div className="text-[11px] font-mono opacity-80 mt-0.5">{f.location}</div>}
            {f.suggestion && <div className="text-[11px] font-mono opacity-80 mt-0.5">→ {f.suggestion}</div>}
          </div>
        );
      })}
      {history.length > 0 && (
        <div className="mt-1">
          <div className="flex items-center gap-1.5 mb-2 text-[11px] font-mono uppercase tracking-wider text-muted">
            <History className="w-3 h-3" /> История проверок
          </div>
          <div className="flex flex-col gap-1">
            {history.map((h) => (
              <button type="button" key={h.id} onClick={() => { setReport(null); setPickedId(h.id); }}
                aria-pressed={!report && (pickedId ?? history[0]?.id) === h.id}
                className={`flex items-center gap-2 text-left text-[11.5px] font-mono text-secondary border rounded-lg px-3 py-1.5 cursor-pointer hover:text-primary ${!report && (pickedId ?? history[0]?.id) === h.id ? "border-cyan-500/60" : "border-panel"}`}>
                <span className={h.verdict === "pass" ? "text-emerald-400" : "text-red-400"}>
                  {h.score}
                </span>
                <span className="text-muted">{h.verdict}</span>
                {h.quality && (
                  <span className={qVerdict(h.quality.verdict).cls} title="Качество Q">
                    Q {Math.round(h.quality.q)}
                  </span>
                )}
                <span className="ml-auto text-muted">{h.findings.length} находок · {fmtTs(h.createdAt)}</span>
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

export function MonitoringPage({ initialTab, onOpenLink }: { initialTab?: MonitorTab; onOpenLink?: (link: string) => void }) {
  const [tab, setTab] = useState<MonitorTab>("overview");
  const [status, setStatus] = useState<MonitoringStatus | null>(null);
  const [jobs, setJobs] = useState<RecentJob[]>([]);
  const [jobsError, setJobsError] = useState<string | null>(null);
  const [loadingJobs, setLoadingJobs] = useState(false);
  const { theme } = useTheme();
  const { isAdmin } = useAuth();
  // Разработчику мониторинг недоступен: видны только табы проекта —
  // Консистентность и Стабильность (ADR-044). Остальные табы — только админ.
  const visibleTabs = isAdmin ? TABS : TABS.filter((t) => PROJECT_TABS.includes(t.id));

  const loadStatus = useCallback(async () => {
    try {
      setStatus(await fetchMonitoringStatus());
    } catch {
      setStatus(null);
    }
  }, []);

  // Опрос раз в 15 с не ставит новый запрос, пока не завершился предыдущий.
  const jobsInFlight = useRef(false);
  const loadJobs = useCallback(async () => {
    if (jobsInFlight.current) return;
    jobsInFlight.current = true;
    setLoadingJobs(true);
    try {
      setJobs(await fetchRecentJobs(100));
      setJobsError(null);
    } catch (e) {
      setJobsError(e instanceof Error ? e.message : String(e));
    } finally {
      jobsInFlight.current = false;
      setLoadingJobs(false);
    }
  }, []);

  useEffect(() => {
    loadStatus();
  }, [loadStatus]);

  useEffect(() => {
    if (initialTab && (isAdmin || PROJECT_TABS.includes(initialTab))) setTab(initialTab);
    else if (!isAdmin) setTab("consistency");
  }, [initialTab, isAdmin]);

  useEffect(() => {
    if (tab !== "jobs" || !isAdmin) return;
    loadJobs();
    const timer = window.setInterval(loadJobs, 15000);
    return () => window.clearInterval(timer);
  }, [tab, isAdmin, loadJobs]);

  const grafana = status?.urls.grafana || "";
  const phoenix = status?.urls.phoenix || "";
  const isDark = theme === "dark";

  return (
    <div className="h-full min-h-0 flex flex-col overflow-hidden">
      {/* Под-табы (разработчик видит только Консистентность) */}
      <div className="flex items-center gap-1 px-4 border-b border-panel bg-panel/60">
        {visibleTabs.map((t) => (
          <button
            key={t.id}
            onClick={() => setTab(t.id)}
            className={`px-4 py-2.5 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 flex items-center gap-1.5 ${
              tab === t.id
                ? "border-cyan-400 text-cyan-300 bg-cyan-950/20"
                : "border-transparent text-secondary hover:text-primary"
            }`}
          >
            {t.icon}
            {t.label}
          </button>
        ))}
        <div className="ml-auto text-[11px] font-mono text-muted mr-2">
          {status ? (
            <button type="button" onClick={() => setTab("overview")} className="flex items-center gap-2 cursor-pointer"
              title="Состояние каждого компонента — во вкладке «Обзор»">
              {(status.components ?? []).filter((c) => c.id !== "builtin").map((c) => (
                <span key={c.id} className={c.state === "ok" ? "text-success" : c.state === "unreachable" ? "text-danger" : "text-muted"}>● {c.name.split(" ")[0]}</span>
              ))}
              <span className={stackSummary(status.components).ok ? "text-success" : "text-warning"}>{stackSummary(status.components).text}</span>
            </button>
          ) : (
            <span className="text-amber-400">статус недоступен: сервер не ответил на /api/monitoring/status</span>
          )}
        </div>
      </div>

      <div className="flex-1 min-h-0 p-4 overflow-auto">
        {/* Обзор: iframe Grafana kiosk */}
        {tab === "overview" && (
          <div className="h-full w-full">
            {status?.grafana ? (
              <iframe
                title="Grafana Overview"
                src={grafanaOverviewUrl(grafana, isDark ? "dark" : "light")}
                className="w-full h-full rounded-xl border-2 border-panel bg-card"
                sandbox="allow-scripts allow-same-origin allow-forms"
              />
            ) : (
              // Без Grafana — сводка из данных ArcSpace и почему внешний стек не работает.
              <div className="flex flex-col gap-4 max-w-5xl">
                <NativeOverview onOpenTab={(t) => setTab(t)} />
                <div>
                  <h3 className="text-sm font-semibold text-heading mb-2">Наблюдаемость: что работает и почему</h3>
                  {status?.components ? <ObservabilityStatus components={status.components} />
                    : <p className="text-[12.5px] text-warning">Сервер не вернул состояние компонентов.</p>}
                </div>
              </div>
            )}
          </div>
        )}
        {/* Jobs: нативная панель из БД */}
        {tab === "jobs" && (
          <div className="flex flex-col gap-3">
            <div className="flex items-center gap-2">
              <h3 className="text-sm font-semibold text-heading font-mono uppercase tracking-wider">Последние AI-job</h3>
              <button
                onClick={loadJobs}
                className="ml-auto px-2.5 py-1.5 text-[11px] font-mono rounded-lg border border-panel text-secondary hover:text-accent transition-colors flex items-center gap-1"
              >
                <RefreshCw className={`w-3 h-3 ${loadingJobs ? "animate-spin" : ""}`} /> Обновить
              </button>
            </div>

            {jobsError && (
              <div className="text-xs font-mono text-danger border border-danger-border bg-danger-bg rounded-lg px-3 py-2">
                {jobsError}
              </div>
            )}

            {!isAdmin ? (
              <div className="text-xs font-mono text-muted border border-dashed border-panel rounded-lg px-3 py-4 text-center">
                Список job доступен только администраторам (роль admin).
              </div>
            ) : jobs.length === 0 && !jobsError && (
              <div className="text-xs font-mono text-muted border border-dashed border-panel rounded-lg px-3 py-4 text-center">
                Пока нет AI-job. Запустите генерацию анализа или диаграммы.
              </div>
            )}

            {jobs.length > 0 && (
              <div className="overflow-x-auto rounded-xl border border-panel bg-card">
                <table className="w-full text-left text-[12px] font-mono">
                  <thead className="text-muted uppercase text-[10.5px] border-b border-panel">
                    <tr>
                      <th className="px-3 py-2">ID</th>
                      <th className="px-3 py-2">Тип</th>
                      <th className="px-3 py-2">Автор</th>
                      <th className="px-3 py-2">Статус</th>
                      <th className="px-3 py-2">Ошибка</th>
                      <th className="px-3 py-2">Trace</th>
                    </tr>
                  </thead>
                  <tbody>
                    {jobs.map((j) => (
                      <tr key={j.id} className="border-b border-panel/50 hover:bg-elevated/40">
                        <td className="px-3 py-2 text-secondary">{j.id.slice(0, 8)}</td>
                        <td className="px-3 py-2">{j.type}</td>
                        <td className="px-3 py-2 text-muted max-w-[160px] truncate">{j.author}</td>
                        <td className="px-3 py-2">
                          <span className={`inline-block px-2 py-0.5 rounded-full border text-[10.5px] uppercase tracking-wide ${STATUS_COLOR[j.status] || "bg-elevated text-muted border-panel"}`}>
                            {j.status}
                          </span>
                        </td>
                        <td className="px-3 py-2 text-red-400/90 max-w-[300px] truncate" title={j.error}>{j.error || "—"}</td>
                        <td className="px-3 py-2">
                          {j.traceId && (status?.grafana || status?.tempo) ? (
                            <a
                              href={status?.grafana ? grafanaTraceUrl(status.urls.grafana, j.traceId) : `${status!.urls.tempo}/#/explore/use/${j.traceId}`}
                              target="_blank"
                              rel="noreferrer"
                              className="text-accent hover:underline"
                              title={j.traceId}
                            >
                              ►
                            </a>
                          ) : (
                            <span className="text-muted">—</span>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        )}
        {/* Алерты: правила бэкенда, подтверждение */}
        {tab === "alerts" && isAdmin && <AlertsPanel onOpen={onOpenLink} />}
        {/* LLM: журнал вызовов из БД; трейсы целиком — Phoenix */}
        {tab === "llm" && isAdmin && <LlmCallsPanel phoenixUrl={status?.phoenix ? phoenix : undefined} />}

        {/* Логи: Grafana Explore */}
        {tab === "logs" && (
          <div className="h-full w-full">
            {status?.grafana ? (
              <EmptyLokiPanel base={grafana} />
            ) : (
              <div className="flex flex-col gap-3 max-w-3xl">
                <p className="text-[12.5px] text-secondary">
                  Логи ArcSpace идут цепочкой: сервер → otel-collector → Loki → Grafana Explore. Сейчас цепочка не работает — ниже, на каком шаге.
                  Пока её нет, ошибки моделей видны во вкладке «LLM», ошибки задач генерации — в «Jobs».
                </p>
                {status?.components && <ObservabilityStatus components={status.components} only={["otlp", "grafana"]} />}
              </div>
            )}
          </div>
        )}
        {/* Консистентность: метрика дрейфа артефактов */}
        {tab === "consistency" && <ConsistencyTabPanel />}
        {/* Стабильность: история прогонов и дрейф D */}
        {tab === "stability" && <StabilityTabPanel />}
      </div>
    </div>
  );
}
