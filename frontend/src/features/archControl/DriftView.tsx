import { useMemo, useState } from "react";
import type { Change, Finding } from "./types";
import { CLASS_LABEL, MATRIX_COLUMNS, SEVERITY_LABEL, columnOf, driftMatrix, matrixRows, type MatrixColumn } from "./metrics";

interface Props {
  findings: Finding[];
  changes: Change[];
  baselineRev: number;
  nodeLabel: (id: string) => string;
}

type Filter = "all" | "abnormal" | "normal";

const SEV_BADGE: Record<string, string> = { critical: "badge-danger", high: "badge-danger", medium: "badge-warning", low: "badge-neutral" };

function cellClass(abnormal: number, normal: number, worst: string | null): string {
  if (abnormal && (worst === "critical" || worst === "high")) return "bg-[var(--danger-bg)] text-danger";
  if (abnormal) return "bg-[var(--warning-bg)] text-warning";
  if (normal) return "bg-[var(--info-bg)] text-[var(--info)]";
  return "bg-[var(--success-bg)] text-success";
}

export function DriftView({ findings, changes, baselineRev, nodeLabel }: Props) {
  const [cell, setCell] = useState<[string, MatrixColumn] | null>(null);
  const [filter, setFilter] = useState<Filter>("all");
  const matrix = useMemo(() => driftMatrix(findings, changes), [findings, changes]);
  const rows = matrixRows(matrix).filter((r) => matrix[r]);

  const shownFindings = findings.filter((f) => (!cell || (f.dim === cell[0] && columnOf(f) === cell[1])) && filter !== "normal");
  const shownChanges = changes.filter((c) =>
    (!cell || (c.dim === cell[0] && cell[1] === "baseline")) && (filter === "all" || (filter === "normal") === c.normal));

  return (
    <div className="space-y-5">
      <p className="text-[12.5px] text-secondary max-w-4xl">
        Нормальный дрейф — изменение, за которым стоит решение архитектора (развитие стека, данных, инфраструктуры).
        Ненормальный — без решения: элемент без источника, нарушение PRD, противоречие схем, разрыв между историями, схемами и WBS.
      </p>
      <section className="rounded-lg border border-panel bg-panel">
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 border-b border-[var(--border-subtle)]">
          <h2 className="text-[16px] font-semibold text-heading">Матрица: измерение × проверка</h2>
          {cell ? (
            <button type="button" onClick={() => setCell(null)} className="h-7 px-2.5 rounded-md border border-[var(--border-color)] text-[12px] text-secondary hover:text-primary cursor-pointer">Сбросить: {cell[0]}</button>
          ) : <span className="text-[12px] text-muted">нажмите ячейку, чтобы увидеть находки</span>}
        </div>
        {rows.length === 0 ? (
          <p className="p-4 text-[13px] text-success">Находок нет: схемы, PRD и WBS согласованы.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-[12px]">
              <thead>
                <tr className="text-[10.5px] uppercase tracking-wider text-muted">
                  <th className="px-3 py-2 text-left">Измерение</th>
                  {MATRIX_COLUMNS.map((c) => <th key={c.id} className="px-2 py-2 text-center whitespace-nowrap" title={c.hint}>{c.label}</th>)}
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r} className="border-t border-[var(--border-subtle)]">
                    <td className="px-3 py-1.5 text-primary whitespace-nowrap">{r}</td>
                    {MATRIX_COLUMNS.map((c) => {
                      const v = matrix[r][c.id];
                      const active = cell?.[0] === r && cell?.[1] === c.id;
                      const label = v.abnormal ? String(v.abnormal) : v.normal ? `↗${v.normal}` : "✓";
                      return (
                        <td key={c.id} className="px-2 py-1.5 text-center">
                          <button
                            type="button"
                            aria-pressed={active}
                            onClick={() => setCell(active ? null : [r, c.id])}
                            className={`min-w-[44px] px-2 py-0.5 rounded font-mono font-semibold cursor-pointer border ${active ? "border-[var(--text-primary)]" : "border-transparent"} ${cellClass(v.abnormal, v.normal, v.worst)}`}
                          >{label}</button>
                        </td>
                      );
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <section className="rounded-lg border border-panel bg-panel">
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 border-b border-[var(--border-subtle)]">
          <h2 className="text-[16px] font-semibold text-heading">Находки <span className="text-muted font-normal text-[13px]">{shownFindings.length + shownChanges.length}</span></h2>
          <div className="flex rounded-md border border-[var(--border-color)] p-0.5" role="group" aria-label="Класс дрейфа">
            {([["all", "Все"], ["abnormal", "Ненормальные"], ["normal", "Нормальные"]] as [Filter, string][]).map(([k, l]) => (
              <button key={k} type="button" aria-pressed={filter === k} onClick={() => setFilter(k)} className={`h-7 px-2.5 rounded text-[12px] cursor-pointer ${filter === k ? "bg-[var(--accent)]/15 text-[var(--accent)]" : "text-secondary"}`}>{l}</button>
            ))}
          </div>
        </div>
        <ul>
          {shownFindings.map((f, i) => (
            <li key={`f${i}`} className="grid grid-cols-[4px_1fr] border-t border-[var(--border-subtle)] first:border-t-0">
              <span className={f.severity === "critical" || f.severity === "high" ? "bg-[var(--danger)]" : f.severity === "medium" ? "bg-[var(--warning)]" : "bg-[var(--border-color)]"} />
              <div className="px-4 py-2.5 space-y-1">
                <div className="flex flex-wrap gap-1.5">
                  <span className={`badge ${SEV_BADGE[f.severity]}`}>{SEVERITY_LABEL[f.severity]}</span>
                  <span className="badge badge-neutral">{CLASS_LABEL[f.class]}</span>
                  <span className="badge badge-neutral">{f.dim}</span>
                </div>
                <p className="text-[13px] text-primary">{f.message}</p>
              </div>
            </li>
          ))}
          {shownChanges.map((c, i) => {
            const target = c.nodeId ? nodeLabel(c.nodeId) : c.edge ? `${nodeLabel(c.edge.from)} → ${nodeLabel(c.edge.to)}` : "";
            const what = c.op === "added" ? "Добавлено" : c.op === "removed" ? "Удалено" : `Изменено «${c.field}»`;
            return (
              <li key={`c${i}`} className="grid grid-cols-[4px_1fr] border-t border-[var(--border-subtle)]">
                <span className={c.normal ? "bg-[var(--info)]" : "bg-[var(--warning)]"} />
                <div className="px-4 py-2.5 space-y-1">
                  <div className="flex flex-wrap gap-1.5">
                    {c.normal ? <span className="badge badge-info">нормальный · {c.reason?.replace("decision:", "")}</span> : <span className="badge badge-warning">без решения</span>}
                    <span className="badge badge-neutral">к базе r{baselineRev}</span>
                    <span className="badge badge-neutral">{c.dim}</span>
                  </div>
                  <p className="text-[13px] text-primary">{what}: <b>{target}</b>{c.op === "changed" && <span className="text-secondary"> — «{c.before}» → «{c.after}»</span>}</p>
                </div>
              </li>
            );
          })}
          {shownFindings.length + shownChanges.length === 0 && <li className="p-4 text-[13px] text-muted">В этой выборке находок нет.</li>}
        </ul>
      </section>
    </div>
  );
}
