import { useCallback, useEffect, useState, type ReactNode } from "react";
import { Activity, BarChart3, Bot, FileJson, RefreshCw, ExternalLink } from "lucide-react";
import { fetchMonitoringStatus, fetchRecentJobs } from "../services/api";
import type { MonitoringStatus, RecentJob } from "../types";
import { useTheme } from "../context/ThemeContext";
import { useAuth } from "../hooks/useAuth";

type MonitorTab = "overview" | "jobs" | "llm" | "logs";

const TABS: { id: MonitorTab; label: string; icon: ReactNode }[] = [
  { id: "overview", label: "Обзор", icon: <Activity className="w-3.5 h-3.5" /> },
  { id: "jobs", label: "Jobs", icon: <FileJson className="w-3.5 h-3.5" /> },
  { id: "llm", label: "LLM", icon: <Bot className="w-3.5 h-3.5" /> },
  { id: "logs", label: "Логи", icon: <BarChart3 className="w-3.5 h-3.5" /> },
];

const STATUS_COLOR: Record<string, string> = {
  done: "bg-emerald-500/15 text-emerald-400 border-emerald-500/30",
  failed: "bg-red-500/15 text-red-400 border-red-500/30",
  running: "bg-cyan-500/15 text-cyan-300 border-cyan-500/30",
  queued: "bg-amber-500/15 text-amber-400 border-amber-500/30",
  canceled: "bg-slate-500/15 text-slate-400 border-slate-500/30",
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

export function MonitoringPage() {
  const [tab, setTab] = useState<MonitorTab>("overview");
  const [status, setStatus] = useState<MonitoringStatus | null>(null);
  const [jobs, setJobs] = useState<RecentJob[]>([]);
  const [jobsError, setJobsError] = useState<string | null>(null);
  const [loadingJobs, setLoadingJobs] = useState(false);
  const { theme } = useTheme();
  const { isAdmin } = useAuth();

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
      {/* Под-табы */}
      <div className="flex items-center gap-1 px-4 border-b border-panel bg-panel/60">
        {TABS.map((t) => (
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
              {status.grafana && <span className="text-emerald-400">● Grafana</span>}
              {status.phoenix && <span className="text-purple-400">● Phoenix</span>}
              {status.tempo && <span className="text-cyan-400">● Tempo</span>}
              {!status.grafana && !status.phoenix && (
                <span
                  className="text-amber-400"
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
              <div className="text-xs font-mono text-red-400 border border-red-500/30 bg-red-500/10 rounded-lg px-3 py-2">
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
                          <span className={`inline-block px-2 py-0.5 rounded-full border text-[10.5px] uppercase tracking-wide ${STATUS_COLOR[j.status] || "bg-slate-500/15 text-slate-400 border-slate-500/30"}`}>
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
                              className="text-cyan-400 hover:underline"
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
      </div>
    </div>
  );
}
