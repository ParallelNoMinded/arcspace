// «Обзор» из собственных данных ArcSpace — работает без Grafana: открытые
// алерты, LLM-вызовы за сутки, упавшие задачи.

import { useEffect, useState } from "react";
import { fetchRecentJobs } from "../../services/api";
import type { RecentJob } from "../../types";
import { monitoringApi, SEVERITY_BADGE, SEVERITY_LABEL, type Alert, type LLMStat } from "./api";

export function NativeOverview({ onOpenTab }: { onOpenTab?: (tab: "alerts" | "llm" | "jobs") => void }) {
  const [alerts, setAlerts] = useState<Alert[]>([]);
  const [stats, setStats] = useState<LLMStat[]>([]);
  const [jobs, setJobs] = useState<RecentJob[]>([]);

  useEffect(() => {
    monitoringApi.alerts().then(setAlerts).catch(() => undefined);
    monitoringApi.llmStats(24).then(setStats).catch(() => undefined);
    fetchRecentJobs(50).then(setJobs).catch(() => undefined);
  }, []);

  const llm = stats.reduce((a, s) => ({ calls: a.calls + s.calls, errors: a.errors + s.errors, cost: a.cost + s.costUsd }), { calls: 0, errors: 0, cost: 0 });
  const failed = jobs.filter((j) => j.status === "failed");
  const card = "rounded-lg border border-panel bg-card px-4 py-3";
  const link = "text-[11.5px] text-[var(--accent)] cursor-pointer";

  return (
    <div className="grid gap-3 md:grid-cols-3">
      <section className={card}>
        <div className="flex items-center justify-between"><h3 className="text-[13px] font-semibold text-heading">Открытые алерты</h3>
          {onOpenTab && <button type="button" className={link} onClick={() => onOpenTab("alerts")}>все</button>}</div>
        <div className="text-[24px] font-semibold text-heading">{alerts.length}</div>
        <ul className="space-y-1 text-[12px]">
          {alerts.slice(0, 4).map((a) => (
            <li key={a.id} className="flex gap-1.5"><span className={SEVERITY_BADGE[a.severity]}>{SEVERITY_LABEL[a.severity]}</span><span className="text-secondary truncate" title={a.title}>{a.title}</span></li>
          ))}
          {alerts.length === 0 && <li className="text-muted">Всё спокойно.</li>}
        </ul>
      </section>
      <section className={card}>
        <div className="flex items-center justify-between"><h3 className="text-[13px] font-semibold text-heading">LLM за 24 часа</h3>
          {onOpenTab && <button type="button" className={link} onClick={() => onOpenTab("llm")}>журнал</button>}</div>
        <div className="text-[24px] font-semibold text-heading">{llm.calls}</div>
        <p className="text-[12px] text-secondary">ошибок {llm.errors}{llm.calls ? ` (${Math.round((llm.errors / llm.calls) * 100)}%)` : ""} · ${llm.cost.toFixed(2)}</p>
        {stats.length === 0 && <p className="text-[12px] text-muted">Вызовов не было.</p>}
      </section>
      <section className={card}>
        <div className="flex items-center justify-between"><h3 className="text-[13px] font-semibold text-heading">Задачи генерации</h3>
          {onOpenTab && <button type="button" className={link} onClick={() => onOpenTab("jobs")}>все</button>}</div>
        <div className="text-[24px] font-semibold text-heading">{jobs.length}</div>
        <p className="text-[12px] text-secondary">упало {failed.length} из последних {jobs.length}</p>
        <ul className="space-y-1 text-[12px]">
          {failed.slice(0, 3).map((j) => <li key={j.id} className="text-danger truncate" title={j.error}>{j.type}: {j.error || "ошибка"}</li>)}
        </ul>
      </section>
    </div>
  );
}
