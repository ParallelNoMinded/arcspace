// Вкладка «LLM» мониторинга: сводка по моделям и задачам, журнал вызовов с
// версией промпта и ошибками. Трейсы целиком — в Arize Phoenix.

import { useCallback, useEffect, useState } from "react";
import { ExternalLink, RefreshCw } from "lucide-react";
import { monitoringApi, type LLMCall, type LLMSpend, type LLMStat, type SpendBy } from "./api";
import { ModelPricesPanel } from "./ModelPricesPanel";

const HOURS = [1, 24, 24 * 7];
const SPEND_BY: { by: SpendBy; label: string }[] = [{ by: "project", label: "проектам" }, { by: "user", label: "пользователям" }, { by: "job", label: "прогонам" }];

const sec = (ms: number) => `${(ms / 1000).toFixed(1)} с`;
const usd = (x: number) => `$${x.toFixed(x < 1 ? 3 : 2)}`;

export function LlmCallsPanel({ phoenixUrl }: { phoenixUrl?: string }) {
  const [hours, setHours] = useState(24);
  const [onlyErrors, setOnlyErrors] = useState(false);
  const [stats, setStats] = useState<LLMStat[]>([]);
  const [calls, setCalls] = useState<LLMCall[]>([]);
  const [spendBy, setSpendBy] = useState<SpendBy>("project");
  const [spend, setSpend] = useState<LLMSpend[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [s, c, sp] = await Promise.all([
        monitoringApi.llmStats(hours),
        monitoringApi.llmCalls({ hours, outcome: onlyErrors ? "error" : "", limit: 200 }),
        monitoringApi.llmSpend(spendBy, hours),
      ]);
      setStats(s); setCalls(c); setSpend(sp); setError("");
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, [hours, onlyErrors, spendBy]);

  useEffect(() => { load(); }, [load]);

  const total = stats.reduce((acc, s) => ({ calls: acc.calls + s.calls, errors: acc.errors + s.errors, cost: acc.cost + s.costUsd }), { calls: 0, errors: 0, cost: 0 });

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center gap-2 text-[12px]">
        <div className="flex rounded-md border border-panel p-0.5" role="group" aria-label="Период">
          {HOURS.map((h) => (
            <button key={h} type="button" aria-pressed={hours === h} onClick={() => setHours(h)} className={`h-7 px-2.5 rounded cursor-pointer ${hours === h ? "bg-[var(--accent)]/15 text-[var(--accent)]" : "text-secondary"}`}>
              {h === 1 ? "1 ч" : h === 24 ? "24 ч" : "7 дней"}
            </button>
          ))}
        </div>
        <label className="inline-flex items-center gap-1.5 text-secondary cursor-pointer"><input type="checkbox" checked={onlyErrors} onChange={(e) => setOnlyErrors(e.target.checked)} />только ошибки</label>
        <span className="text-muted">вызовов {total.calls} · ошибок {total.errors} · {usd(total.cost)}</span>
        <div className="ml-auto flex items-center gap-2">
          {phoenixUrl && <a href={phoenixUrl} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 h-7 px-2.5 rounded-md border border-panel text-secondary hover:text-primary"><ExternalLink className="w-3 h-3" />Трейсы в Phoenix</a>}
          <button type="button" onClick={load} className="inline-flex items-center gap-1 h-7 px-2.5 rounded-md border border-panel text-secondary hover:text-primary cursor-pointer">
            <RefreshCw className={`w-3 h-3 ${loading ? "animate-spin" : ""}`} />Обновить
          </button>
        </div>
      </div>
      {error && <p className="text-[12.5px] text-danger">{error}</p>}

      <div className="overflow-x-auto rounded-lg border border-panel bg-card">
        <table className="w-full text-left text-[12.5px]">
          <thead className="text-muted text-[11.5px]">
            <tr>{["Модель", "Задача", "Вызовов", "Ошибок", "Среднее", "p95", "Токены", "Стоимость"].map((h) => <th key={h} className="px-3 py-2 font-normal">{h}</th>)}</tr>
          </thead>
          <tbody>
            {stats.length === 0 && !loading && <tr><td colSpan={8} className="px-3 py-4 text-secondary">За период вызовов нет.</td></tr>}
            {stats.map((s) => (
              <tr key={s.model + s.purpose} className="border-t border-[var(--border-subtle)]">
                <td className="px-3 py-1.5 font-mono">{s.model}</td>
                <td className="px-3 py-1.5">{s.purpose || "—"}</td>
                <td className="px-3 py-1.5">{s.calls}</td>
                <td className={`px-3 py-1.5 ${s.errors / s.calls >= 0.3 ? "text-danger" : s.errors ? "text-warning" : ""}`}>{s.errors}</td>
                <td className="px-3 py-1.5">{sec(s.avgMs)}</td>
                <td className="px-3 py-1.5">{sec(s.p95Ms)}</td>
                <td className="px-3 py-1.5">{s.tokens.toLocaleString("ru-RU")}</td>
                <td className="px-3 py-1.5">{usd(s.costUsd)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-sm font-semibold text-heading">Расход по</h3>
        <div className="flex rounded-md border border-panel p-0.5 text-[12px]" role="group" aria-label="Расход по">
          {SPEND_BY.map((o) => (
            <button key={o.by} type="button" aria-pressed={spendBy === o.by} onClick={() => setSpendBy(o.by)} className={`h-7 px-2.5 rounded cursor-pointer ${spendBy === o.by ? "bg-[var(--accent)]/15 text-[var(--accent)]" : "text-secondary"}`}>
              {o.label}
            </button>
          ))}
        </div>
      </div>
      <div className="overflow-x-auto rounded-lg border border-panel bg-card">
        <table className="w-full text-left text-[12.5px]">
          <thead className="text-muted text-[11.5px]">
            <tr>{["Кому", "Вызовов", "Токены", "Стоимость", "По $0"].map((h) => <th key={h} className="px-3 py-2 font-normal">{h}</th>)}</tr>
          </thead>
          <tbody>
            {spend.length === 0 && !loading && <tr><td colSpan={5} className="px-3 py-4 text-secondary">За период вызовов нет.</td></tr>}
            {spend.map((s) => (
              <tr key={s.key} className="border-t border-[var(--border-subtle)]">
                <td className="px-3 py-1.5 font-mono" title={s.key}>{s.key || <span className="text-muted font-sans">без атрибуции</span>}</td>
                <td className="px-3 py-1.5">{s.calls}</td>
                <td className="px-3 py-1.5">{s.tokens.toLocaleString("ru-RU")}</td>
                <td className="px-3 py-1.5">{usd(s.costUsd)}</td>
                <td className={`px-3 py-1.5 ${s.zeroCost ? "text-warning" : ""}`} title="Вызовы с токенами, записанные по $0: бесплатная модель или модель без цены">{s.zeroCost}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <ModelPricesPanel />

      <h3 className="text-sm font-semibold text-heading">Журнал вызовов</h3>
      <div className="overflow-x-auto rounded-lg border border-panel bg-card">
        <table className="w-full text-left text-[12px] font-mono">
          <thead className="text-muted text-[11px]">
            <tr>{["Время", "Модель", "Задача", "Кто", "Промпт", "Длительность", "Токены", "Исход"].map((h) => <th key={h} className="px-3 py-2 font-normal">{h}</th>)}</tr>
          </thead>
          <tbody>
            {calls.map((c, i) => (
              <tr key={i} className="border-t border-[var(--border-subtle)] align-top">
                <td className="px-3 py-1.5 whitespace-nowrap text-secondary">{new Date(c.at).toLocaleString("ru-RU")}</td>
                <td className="px-3 py-1.5">{c.model}</td>
                <td className="px-3 py-1.5">{c.purpose || "—"}</td>
                <td className="px-3 py-1.5 whitespace-nowrap" title={[c.projectId && `проект ${c.projectId}`, c.jobId && `прогон ${c.jobId}`].filter(Boolean).join(" · ")}>{c.user || "—"}</td>
                <td className="px-3 py-1.5">{c.promptVersion || "—"}</td>
                <td className="px-3 py-1.5">{sec(c.durationMs)}</td>
                <td className="px-3 py-1.5">{c.promptTokens + c.completionTokens}</td>
                <td className={`px-3 py-1.5 ${c.outcome === "ok" ? "text-success" : "text-danger"}`} title={c.error}>{c.outcome === "ok" ? "ok" : (c.error || "ошибка").slice(0, 120)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
