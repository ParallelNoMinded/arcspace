// Вкладка «Алерты» мониторинга: открытые алерты и история с подтверждением.

import { useCallback, useEffect, useState } from "react";
import { RefreshCw } from "lucide-react";
import { monitoringApi, SEVERITY_BADGE, SEVERITY_LABEL, type Alert } from "./api";

const fmt = (s?: string) => (s ? new Date(s).toLocaleString("ru-RU") : "—");

export function AlertsPanel({ onOpen }: { onOpen?: (link: string) => void }) {
  const [alerts, setAlerts] = useState<Alert[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      setAlerts(await monitoringApi.alerts(true));
      setError("");
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  const ack = async (id: number) => {
    try {
      await monitoringApi.ack(id);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  };

  const firing = alerts.filter((a) => a.status === "firing");
  const resolved = alerts.filter((a) => a.status !== "firing");

  const rows = (list: Alert[]) => list.map((a) => (
    <tr key={a.id} className="border-t border-[var(--border-subtle)] align-top">
      <td className="px-3 py-2"><span className={SEVERITY_BADGE[a.severity]}>{SEVERITY_LABEL[a.severity]}</span></td>
      <td className="px-3 py-2">
        <div className="text-primary">{a.title}</div>
        {a.detail && <div className="text-muted">{a.detail}</div>}
      </td>
      <td className="px-3 py-2 text-secondary whitespace-nowrap">{fmt(a.firedAt)}</td>
      <td className="px-3 py-2 text-secondary whitespace-nowrap">{a.status === "firing" ? `видели ${fmt(a.lastSeenAt)}` : `закрыт ${fmt(a.resolvedAt)}`}</td>
      <td className="px-3 py-2 whitespace-nowrap">
        {a.ackBy ? <span className="text-muted">{a.ackBy}</span>
          : a.status === "firing" ? <button type="button" onClick={() => ack(a.id)} className="text-[var(--accent)] cursor-pointer">подтвердить</button> : "—"}
        {a.link && onOpen && <button type="button" onClick={() => onOpen(a.link!)} className="ml-3 text-secondary hover:text-primary cursor-pointer">открыть</button>}
      </td>
    </tr>
  ));

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-2">
        <h3 className="text-sm font-semibold text-heading">Открытые алерты: {firing.length}</h3>
        <span className="text-[12px] text-muted">Правила проверяются раз в минуту: ошибки и задержки LLM, бюджет, падения и зависания задач, дрейф архитектуры проектов</span>
        <button type="button" onClick={load} className="ml-auto inline-flex items-center gap-1 h-7 px-2.5 rounded-md border border-panel text-[12px] text-secondary hover:text-primary cursor-pointer">
          <RefreshCw className={`w-3 h-3 ${loading ? "animate-spin" : ""}`} />Обновить
        </button>
      </div>
      {error && <p className="text-[12.5px] text-danger">{error}</p>}
      <div className="overflow-x-auto rounded-lg border border-panel bg-card">
        <table className="w-full text-left text-[12.5px]">
          <thead className="text-muted text-[11.5px]">
            <tr><th className="px-3 py-2 font-normal">Важность</th><th className="px-3 py-2 font-normal">Алерт</th><th className="px-3 py-2 font-normal">Сработал</th><th className="px-3 py-2 font-normal">Состояние</th><th className="px-3 py-2 font-normal">Подтверждение</th></tr>
          </thead>
          <tbody>
            {firing.length === 0 && !loading && <tr><td colSpan={5} className="px-3 py-4 text-secondary">Открытых алертов нет.</td></tr>}
            {rows(firing)}
            {resolved.length > 0 && <tr><td colSpan={5} className="px-3 pt-4 pb-1 text-[11.5px] text-muted">История</td></tr>}
            {rows(resolved)}
          </tbody>
        </table>
      </div>
    </div>
  );
}
