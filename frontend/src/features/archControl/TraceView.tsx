import { useMemo } from "react";
import type { Graph } from "./types";
import { traceRows } from "./metrics";

export function TraceView({ graph }: { graph: Graph }) {
  const rows = useMemo(() => traceRows(graph), [graph]);
  const gaps = rows.filter((r) => r.gap).length;
  const none = <span className="badge badge-danger">нет</span>;
  return (
    <section className="rounded-lg border border-panel bg-panel">
      <div className="flex flex-wrap items-baseline justify-between gap-3 px-4 py-3 border-b border-[var(--border-subtle)]">
        <h2 className="text-[16px] font-semibold text-heading">Трассировка историй</h2>
        <span className="text-[12px] text-muted">{rows.length} историй · {gaps} с разрывом</span>
      </div>
      {rows.length === 0 ? (
        <p className="p-4 text-[13px] text-muted">В проекте ещё нет историй WBS.</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-[12.5px]">
            <thead>
              <tr className="text-left text-[10.5px] uppercase tracking-wider text-muted">
                <th className="px-3 py-2">История</th><th className="px-3 py-2">Операции API</th><th className="px-3 py-2">Элементы системы</th>
                <th className="px-3 py-2 text-right">Задачи</th><th className="px-3 py-2 text-right">Часы</th><th className="px-3 py-2">Статус</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.story.id} className="border-t border-[var(--border-subtle)] align-top">
                  <td className="px-3 py-2"><span className="font-mono text-[11px] text-[var(--accent)]">{r.story.id.replace("story:", "")}</span><div className="text-primary">{r.story.label}</div></td>
                  <td className="px-3 py-2 font-mono text-[11.5px] text-primary">{r.operations.length ? r.operations.map((o) => <div key={o.id}>{o.label}</div>) : none}</td>
                  <td className="px-3 py-2 text-primary">{r.elements.length ? r.elements.map((e) => e.label).join(", ") : <span className="text-muted">—</span>}</td>
                  <td className="px-3 py-2 text-right font-mono">{r.tasks || none}</td>
                  <td className="px-3 py-2 text-right font-mono">{r.hours || "—"}</td>
                  <td className="px-3 py-2">{r.gap ? <span className="badge badge-danger">разрыв</span> : <span className="badge badge-success">покрыто</span>}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
