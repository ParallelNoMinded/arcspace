// Раздел «Открытые вопросы DS» во вкладке «Риски»: незакрытые TBD из документов ML Delivery с владельцем
// и диапазоном часов, если он указан в «влиянии». Скрыт, если DS-части или вопросов нет.

import { useEffect, useState } from "react";
import { mlDeliveryApi, type MLTBD } from "./api";

const RANGE = /(\d+(?:[.,]\d+)?)\s*[–-]\s*(\d+(?:[.,]\d+)?)\s*ч/;
const SINGLE = /[+]?(\d+(?:[.,]\d+)?)\s*ч(?![а-яa-z])/i;
const num = (s: string) => Number(s.replace(",", "."));

/** Диапазон часов из текста влияния («+8–16 ч», «20 ч»); null — часов в тексте нет. */
export function hoursRange(impact: string): [number, number] | null {
  const r = RANGE.exec(impact);
  if (r) return [num(r[1]), num(r[2])];
  const s = SINGLE.exec(impact);
  return s ? [num(s[1]), num(s[1])] : null;
}

export function DSRiskPanel({ projectId }: { projectId: string | null | undefined }) {
  const [items, setItems] = useState<MLTBD[]>([]);
  const [approved, setApproved] = useState(false);
  useEffect(() => {
    if (!projectId || projectId === "saving...") return;
    let alive = true;
    Promise.all([mlDeliveryApi.get(projectId), mlDeliveryApi.artifacts(projectId)]).then(([{ state }, art]) => {
      if (!alive || !state.hasDS) return;
      setApproved(state.docsStatus === "approved");
      setItems(art.docs.filter((d) => !d.na).flatMap((d) => d.tbd ?? []));
    }).catch(() => undefined);
    return () => { alive = false; };
  }, [projectId]);
  if (items.length === 0) return null;

  const ranges = items.map((t) => hoursRange(t.impact)).filter((r): r is [number, number] => !!r);
  const lo = ranges.reduce((a, r) => a + r[0], 0), hi = ranges.reduce((a, r) => a + r[1], 0);
  return (
    <section className="m-4 mb-0 rounded-lg border border-panel bg-panel" aria-label="Открытые вопросы DS">
      <div className="px-4 py-3 border-b border-[var(--border-subtle)] flex flex-wrap items-center gap-2">
        <h2 className="text-[15px] font-semibold text-heading">Открытые вопросы DS</h2>
        <span className="badge badge-warning">{items.length}</span>
        {!approved && <span className="text-[12px] text-warning">документы ML Delivery не утверждены DS</span>}
        {ranges.length > 0 && <span className="text-[12px] text-secondary">Влияние на часы: {lo === hi ? `${lo}` : `${lo}–${hi}`} ч (по {ranges.length} из {items.length})</span>}
      </div>
      <ul className="max-h-72 overflow-y-auto">
        {items.map((t, i) => (
          <li key={i} className="px-4 py-2 border-t border-[var(--border-subtle)] first:border-t-0 text-[12.5px]">
            <span className="text-primary">{t.question}</span>
            <span className="text-secondary"> · документ {t.doc}{t.owner && `, владелец: ${t.owner}`}{t.impact && `, влияние: ${t.impact}`}</span>
          </li>
        ))}
      </ul>
    </section>
  );
}
