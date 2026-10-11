import { useCallback, useEffect, useState, type ReactNode } from "react";
import { Activity, BarChart3, Bot, FileJson, RefreshCw, ExternalLink, ShieldCheck, History, Waves } from "lucide-react";
import { fetchMonitoringStatus, fetchRecentJobs, checkConsistency, fetchConsistencyHistory } from "../services/api";
import type { MonitoringStatus, RecentJob } from "../types";
import type { ConsistencyReport, ConsistencyHistoryItem } from "../services/api";
import { useTheme } from "../context/ThemeContext";
import { useAuth } from "../hooks/useAuth";
import { useUIState } from "../context/DashboardContext";
import { useDiagramActions } from "../context/DiagramContext";
import { QualityCard, StabilityTabPanel, fmtTs, qVerdict } from "../components/QualityPanels";
import type { C4Tab } from "../types";

export type MonitorTab = "overview" | "jobs" | "llm" | "logs" | "consistency" | "stability";

const TABS: { id: MonitorTab; label: string; icon: ReactNode }[] = [
  { id: "overview", label: "Обзор", icon: <Activity className="w-3.5 h-3.5" /> },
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

function grafanaKioskUrl(base: string, theme: string): string {
  const sep = base.includes("?") ? "&" : "?";
  return `${base}${sep}kiosk&theme=${theme}`;
}

function EmptyLokiPanel({ base }: { base: string }) {
  const sep = base.includes("?") ? "&" : "?";
  return (
    <div className="flex h-full flex-col gap-3 items-center justify-center text-center p-8">
      <div className="w-12 h-12 rounded-xl bg-cyan-500/10 border border-cyan-500/30 flex items-center justify-center">
        <BarChart3 className="w-5 h-5 text-cyan-400" />
      </div>
      <div className="text-sm font-mono text-secondary max-w-[420px]">
        Логи отображаются в Grafana Explore. Откройте в отдельной вкладке.
      </div>
      <a
        href={`${base}${sep}orgId=1&var-datasource=loki`}
        target="_blank"
        rel="noreferrer"
        className="inline-flex items-center gap-1.5 px-3 py-1.5 text-xs font-mono rounded-lg border border-accent/30 text-accent hover:bg-accent/10 transition-colors"
      >
        <ExternalLink className="w-3.5 h-3.5" /> Открыть Explore в Grafana
      </a>
    </div>
  );
}

function EmptyState({ title, hint }: { title: string; hint: string }) {
  return (
    <div className="flex h-full flex-col gap-3 items-center justify-center text-center p-8">
      <div className="w-12 h-12 rounded-xl bg-amber-500/10 border border-amber-500/30 flex items-center justify-center">
        <Activity className="w-5 h-5 text-amber-400" />
      </div>
      <div className="text-sm font-mono text-heading">{title}</div>
      <div className="text-xs font-mono text-muted max-w-[420px]">{hint}</div>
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

  const tabForLocation = (loc?: string): C4Tab | null => {
    if (!loc) return null;
    const head = loc.split(":")[0].trim().toLowerCase();
    const tabs: C4Tab[] = ["c1", "c2", "c3", "deploy", "sequence", "er", "api"];
    if ((tabs as string[]).includes(head)) return head as C4Tab;
    if (head.includes("openapi") || head.includes("spec")) return "api";
    return null;
  };

  const findings = (report?.findings ?? []).filter(
    (f) => sevFilter === "all" || f.severity === sevFilter
  );
  const scoreColor =
    report == null
      ? "text-muted"
      : report.score >= 85 && report.verdict === "pass"
        ? "text-emerald-400"
        : report.score >= 60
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
      {report && (
        <div className="rounded-xl border border-panel bg-card p-4 flex items-center gap-4">
          <div className={`text-4xl font-mono font-bold ${scoreColor}`}>{report.score}</div>
          <div>
            <div className={`text-xs font-mono uppercase tracking-wider ${scoreColor}`}>
              {report.verdict === "pass" ? "принят" : "не принят"}
            </div>
            <div className="text-[11px] font-mono text-muted mt-1">
              порог 85 без блокеров · находок: {report.findings.length}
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
      {report?.quality && <QualityCard quality={report.quality} />}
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
              <div key={h.id} className="flex items-center gap-2 text-[11.5px] font-mono text-secondary border border-panel rounded-lg px-3 py-1.5">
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
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

export function MonitoringPage({ initialTab }: { initialTab?: MonitorTab }) {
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

  const loadJobs = useCallback(async () => {
    setLoadingJobs(true);
    try {
      setJobs(await fetchRecentJobs(100));
      setJobsError(null);
    } catch (e) {
      setJobsError(e instanceof Error ? e.message : String(e));
    } finally {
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
    <div className="flex-1 min-h-0 flex flex-col overflow-hidden">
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
            <span className="flex items-center gap-2">
              {status.grafana && <span className="text-success">● Grafana</span>}
              {status.phoenix && <span className="text-info">● Phoenix</span>}
              {status.tempo && <span className="text-accent">● Tempo</span>}
              {!status.grafana && !status.phoenix && (
                <span
                  className="text-warning"
                  title="Поднимите стек: docker compose -f docker-compose.yml -f docker-compose.observability.yml up -d, затем добавьте GRAFANA_URL/PHOENIX_URL/TEMPO_URL в .env и перезапустите сервер"
                >
                  observability-стек не подключён
                </span>
              )}
            </span>
          ) : (
            <span className="text-amber-400">статус недоступен</span>
          )}
        </div>
      </div>

      <div className="flex-1 min-h-0 p-4 overflow-auto">
        {/* Обзор: iframe Grafana kiosk */}
        {tab === "overview" && (
          <div className="h-full w-full">
            {grafana ? (
              <iframe
                title="Grafana Overview"
                src={grafanaKioskUrl(grafana, isDark ? "dark" : "light")}
                className="w-full h-full rounded-xl border-2 border-panel bg-card"
                sandbox="allow-scripts allow-same-origin allow-forms"
              />
            ) : (
              <EmptyState
                title="Grafana не настроена"
                hint="Поднимите стек: docker compose -f docker-compose.yml -f docker-compose.observability.yml up -d, затем добавьте GRAFANA_URL=http://localhost:4181 в .env и перезапустите сервер."
              />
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
                          {j.traceId && status?.tempo ? (
                            <a
                              href={`${status.urls.tempo}/#/explore/use/${j.traceId}`}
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
        {/* LLM: iframe Phoenix */}
        {tab === "llm" && (
          <div className="h-full w-full">
            {phoenix ? (
              <iframe
                title="Phoenix LLM Traces"
                src={phoenix}
                className="w-full h-full rounded-xl border-2 border-panel bg-card"
                sandbox="allow-scripts allow-same-origin allow-forms"
              />
            ) : (
              <EmptyState
                title="Phoenix не настроен"
                hint="Поднимите стек (см. вкладку «Обзор») и добавьте PHOENIX_URL=http://localhost:4182 в .env — здесь появятся LLM-трейсы (Arize Phoenix OSS)."
              />
            )}
          </div>
        )}

        {/* Логи: Grafana Explore */}
        {tab === "logs" && (
          <div className="h-full w-full">
            {grafana ? (
              <EmptyLokiPanel base={grafana} />
            ) : (
              <EmptyState
                title="Grafana не настроена"
                hint="Логи ArcSpace (slog → otel-collector → Loki) смотрятся через Grafana Explore. Поднимите стек и добавьте GRAFANA_URL=http://localhost:4181 в .env."
              />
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
