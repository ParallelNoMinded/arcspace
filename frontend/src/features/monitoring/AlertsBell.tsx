// Колокольчик алертов в шапке (admin): открытые алерты, подтверждение,
// переход к месту, где алерт решается.

import { useCallback, useEffect, useRef, useState } from "react";
import { Bell } from "lucide-react";
import { monitoringApi, SEVERITY_BADGE, SEVERITY_LABEL, type Alert } from "./api";

const POLL_MS = 60_000;

export function AlertsBell({ onOpen, onShowAll }: { onOpen: (link: string) => void; onShowAll: () => void }) {
  const [alerts, setAlerts] = useState<Alert[]>([]);
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  const load = useCallback(() => {
    monitoringApi.alerts().then(setAlerts).catch(() => undefined);
  }, []);

  useEffect(() => {
    load();
    const t = window.setInterval(load, POLL_MS);
    return () => window.clearInterval(t);
  }, [load]);

  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => { if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false); };
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);

  const unacked = alerts.filter((a) => !a.ackBy);
  const critical = unacked.some((a) => a.severity === "critical");

  const ack = async (id: number) => {
    await monitoringApi.ack(id).catch(() => undefined);
    load();
  };

  return (
    <div className="relative" ref={ref}>
      <button type="button" onClick={() => setOpen((v) => !v)} aria-label={`Алерты: ${unacked.length} новых`} aria-expanded={open}
        className="relative inline-flex items-center justify-center w-8 h-8 rounded-md text-secondary hover:text-primary cursor-pointer">
        <Bell className="w-4 h-4" />
        {unacked.length > 0 && (
          <span className={`absolute -top-0.5 -right-0.5 min-w-[16px] h-4 px-1 rounded-full text-[10px] leading-4 text-white ${critical ? "bg-[var(--danger)]" : "bg-[var(--warning)]"}`}>{unacked.length}</span>
        )}
      </button>
      {open && (
        <div role="dialog" aria-label="Алерты" className="absolute right-0 top-9 z-50 w-[380px] max-w-[calc(100vw-32px)] rounded-lg border border-panel bg-panel shadow-lg">
          <div className="flex items-center justify-between px-3 py-2 border-b border-[var(--border-subtle)]">
            <span className="text-[13px] font-semibold text-heading">Алерты</span>
            <button type="button" onClick={() => { setOpen(false); onShowAll(); }} className="text-[12px] text-[var(--accent)] cursor-pointer">вся история</button>
          </div>
          {alerts.length === 0 && <p className="px-3 py-4 text-[12.5px] text-secondary">Открытых алертов нет.</p>}
          <ul className="max-h-[420px] overflow-auto">
            {alerts.map((a) => (
              <li key={a.id} className={`px-3 py-2.5 border-t border-[var(--border-subtle)] first:border-t-0 text-[12.5px] space-y-1 ${a.ackBy ? "opacity-60" : ""}`}>
                <div className="flex items-start gap-2">
                  <span className={SEVERITY_BADGE[a.severity]}>{SEVERITY_LABEL[a.severity]}</span>
                  <span className="text-primary">{a.title}</span>
                </div>
                {a.detail && <p className="text-muted">{a.detail}</p>}
                <div className="flex items-center gap-3 text-[11.5px]">
                  <span className="text-muted">с {new Date(a.firedAt).toLocaleString("ru-RU")}</span>
                  {a.link && <button type="button" onClick={() => { setOpen(false); onOpen(a.link!); }} className="text-[var(--accent)] cursor-pointer">открыть</button>}
                  {a.ackBy ? <span className="text-muted">подтвердил {a.ackBy}</span>
                    : <button type="button" onClick={() => ack(a.id)} className="text-secondary hover:text-primary cursor-pointer">подтвердить</button>}
                </div>
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
