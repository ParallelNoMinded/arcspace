// «План работ»: что граф архитектуры требует от WBS (контейнеры, хранилища,
// среды, меры безопасности, наблюдаемость, поставка), что уже покрыто
// задачами, сколько часов не хватает по нормативам, и калибровка WBS по
// эталону архитектора.

import { useEffect, useMemo, useState, type ChangeEvent } from "react";
import { Loader2, Plus, Upload } from "lucide-react";
import { archControlApi } from "./api";
import type { PlanItem, WBSPlanResponse } from "./types";

const hours = (h: number) => `${Math.round(h * 10) / 10} ч`;

function ratioClass(r: number): string {
  if (r === 0) return "text-muted";
  if (r > 1.3 || r < 0.7) return "text-danger";
  if (r > 1.1 || r < 0.9) return "text-warning";
  return "text-success";
}

export function WbsPlanTab({ projectId, onChanged }: { projectId: string; onChanged?: () => void }) {
  const [data, setData] = useState<WBSPlanResponse | null>(null);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [onlyMissing, setOnlyMissing] = useState(true);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    let alive = true;
    setLoading(true); setError("");
    archControlApi.wbsPlan(projectId)
      .then((d) => alive && setData(d))
      .catch((e) => alive && setError(e instanceof Error ? e.message : String(e)))
      .finally(() => alive && setLoading(false));
    return () => { alive = false; };
  }, [projectId]);

  const groups = useMemo(() => {
    const out = new Map<string, PlanItem[]>();
    for (const it of data?.plan.items ?? []) {
      if (onlyMissing && it.coveredBy?.length) continue;
      out.set(it.area, [...(out.get(it.area) ?? []), it]);
    }
    return [...out.entries()];
  }, [data, onlyMissing]);

  const toggle = (id: string) => setSelected((s) => {
    const n = new Set(s);
    if (n.has(id)) n.delete(id); else n.add(id);
    return n;
  });

  const apply = async (ids: string[]) => {
    setBusy(true); setError(""); setNotice("");
    try {
      const r = await archControlApi.applyPlan(projectId, ids);
      setData({ plan: r.plan, calibration: r.calibration, referenceTasks: data?.referenceTasks ?? 0 });
      setSelected(new Set());
      setNotice(r.added ? `В WBS добавлено задач: ${r.added} (эпик «Платформа и эксплуатация»)` : "Нечего добавлять: выбранные работы уже покрыты");
      onChanged?.();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const upload = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    setBusy(true); setError(""); setNotice("");
    try {
      setData(await archControlApi.setReference(projectId, JSON.parse(await file.text())));
      setNotice(`Эталон загружен: ${file.name}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  if (loading) return <p className="flex items-center gap-2 text-[12.5px] text-secondary"><Loader2 className="w-4 h-4 animate-spin" />Считаю обязательные работы по графу…</p>;
  if (!data) return <p className="text-[12.5px] text-danger">{error || "План недоступен"}</p>;
  const { plan, calibration: cal } = data;

  return (
    <div className="space-y-4">
      {(error || notice) && <p className={`text-[12.5px] ${error ? "text-danger" : "text-success"}`}>{error || notice}</p>}
      <div className="grid gap-3 sm:grid-cols-4">
        {[
          ["Работ по графу", String(plan.items.length)],
          ["Покрыто WBS", String(plan.covered)],
          ["Не хватает", `${plan.missing} · ${hours(plan.missingHours)}`],
          ["Ждут решения", String(plan.undecided)],
        ].map(([l, v]) => (
          <div key={l} className="rounded-lg border border-panel bg-panel px-4 py-3">
            <div className="text-[11.5px] text-muted">{l}</div>
            <div className="text-[18px] font-semibold text-heading">{v}</div>
          </div>
        ))}
      </div>

      <div className="grid gap-4 lg:grid-cols-[1fr_380px]">
        <section className="rounded-lg border border-panel bg-panel min-w-0">
          <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 border-b border-[var(--border-subtle)]">
            <h2 className="text-[15px] font-semibold text-heading">Обязательные работы</h2>
            <div className="flex flex-wrap items-center gap-2 text-[12px]">
              <label className="inline-flex items-center gap-1.5 text-secondary cursor-pointer">
                <input type="checkbox" checked={onlyMissing} onChange={(e) => setOnlyMissing(e.target.checked)} />только непокрытые
              </label>
              <button type="button" disabled={busy || selected.size === 0} onClick={() => apply([...selected])}
                className="inline-flex items-center gap-1 h-7 px-2.5 rounded-md border border-[var(--border-color)] text-secondary hover:text-primary disabled:opacity-50 cursor-pointer">
                <Plus className="w-3.5 h-3.5" />Добавить выбранные ({selected.size})
              </button>
              <button type="button" disabled={busy || plan.missing === plan.undecided} onClick={() => apply([])}
                className="inline-flex items-center gap-1 h-7 px-2.5 rounded-md bg-[var(--accent)] text-white disabled:opacity-50 cursor-pointer">
                {busy ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Plus className="w-3.5 h-3.5" />}Добавить все решённые
              </button>
            </div>
          </div>
          {groups.length === 0 && <p className="px-4 py-6 text-[12.5px] text-secondary">Все обязательные работы покрыты задачами WBS.</p>}
          {groups.map(([area, items]) => {
            const total = plan.areas.find((a) => a.area === area);
            return (
              <div key={area} className="border-t border-[var(--border-subtle)] first:border-t-0">
                <div className="flex items-center justify-between px-4 pt-3 pb-1 text-[12px]">
                  <span className="font-semibold text-heading">{area}</span>
                  {total && <span className="text-muted">покрыто {total.covered}/{total.items} · не хватает {hours(total.missingHours)}</span>}
                </div>
                <ul>
                  {items.map((it) => {
                    const covered = !!it.coveredBy?.length;
                    return (
                      <li key={it.id} className="flex items-start gap-2.5 px-4 py-2 text-[12.5px]">
                        <input type="checkbox" className="mt-0.5" aria-label={it.work} disabled={covered} checked={selected.has(it.id)} onChange={() => toggle(it.id)} />
                        <div className="min-w-0 flex-1 space-y-0.5">
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="text-primary">{it.work}</span>
                            {covered ? <span className="badge badge-success">покрыто</span>
                              : it.decided ? <span className="badge badge-warning">нет в WBS</span>
                              : <span className="badge badge-danger">мера не решена</span>}
                          </div>
                          <p className="text-muted">
                            {it.normId ? <>норматив <span className="font-mono">{it.normId}</span> {it.normTitle} · {hours(it.hours)}</> : "норматив не найден — оценка вручную"}
                            {it.basis && it.basis !== "norm" && <span className="ml-1.5 font-mono text-[11px] text-[var(--accent)]">{it.basis}</span>}
                            {covered && <span className="ml-1.5">задачи: {it.coveredBy!.map((t) => t.replace(/^task:/, "")).join(", ")}</span>}
                          </p>
                        </div>
                      </li>
                    );
                  })}
                </ul>
              </div>
            );
          })}
        </section>

        <aside className="rounded-lg border border-panel bg-panel min-w-0">
          <div className="flex items-center justify-between gap-2 px-4 py-3 border-b border-[var(--border-subtle)]">
            <h2 className="text-[15px] font-semibold text-heading">Калибровка по эталону</h2>
            <label className="inline-flex items-center gap-1 h-7 px-2.5 rounded-md border border-[var(--border-color)] text-[12px] text-secondary hover:text-primary cursor-pointer">
              <Upload className="w-3.5 h-3.5" />{cal ? "Заменить" : "Загрузить"} JSON
              <input type="file" accept="application/json,.json" className="sr-only" onChange={upload} disabled={busy} />
            </label>
          </div>
          {!cal ? (
            <p className="px-4 py-4 text-[12.5px] text-secondary">
              Загрузите итоговый WBS архитектора (выгрузка WBS проекта или список задач с фазой и часами) — покажу, где генерация расходится с эталоном по часам, фазам и областям.
            </p>
          ) : (
            <div className="px-4 py-3 space-y-3 text-[12.5px]">
              <div className="grid grid-cols-3 gap-2">
                <div><div className="text-muted text-[11.5px]">Сгенерировано</div><div className="font-semibold text-heading">{hours(cal.generatedHours)}</div></div>
                <div><div className="text-muted text-[11.5px]">Эталон</div><div className="font-semibold text-heading">{hours(cal.referenceHours)}</div></div>
                <div><div className="text-muted text-[11.5px]">Эталон / ген.</div><div className={`font-semibold ${ratioClass(cal.ratio)}`}>×{cal.ratio}</div></div>
              </div>
              <p className="text-secondary">Фаз: сгенерировано {cal.generatedPhases}, в эталоне {cal.referencePhases}</p>
              <table className="w-full text-[12px]">
                <thead><tr className="text-muted text-left"><th className="font-normal py-1">Область</th><th className="font-normal text-right">ген.</th><th className="font-normal text-right">эталон</th><th className="font-normal text-right">×</th></tr></thead>
                <tbody>
                  {cal.areas.map((a) => (
                    <tr key={a.area} className="border-t border-[var(--border-subtle)]">
                      <td className="py-1 text-primary">{a.area}</td>
                      <td className="text-right">{a.generated}</td>
                      <td className="text-right">{a.reference}</td>
                      <td className={`text-right ${ratioClass(a.ratio)}`}>{a.generated === 0 && a.reference > 0 ? "нет" : a.ratio}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
              {cal.unmatched.length > 0 && (
                <div>
                  <div className="font-semibold text-heading mb-1">Нет в сгенерированном WBS · {hours(cal.unmatchedHours)}</div>
                  <ul className="space-y-0.5">
                    {cal.unmatched.map((t, i) => (
                      <li key={i} className="flex justify-between gap-2"><span className="text-secondary truncate" title={[t.phase, t.epic, t.story].filter(Boolean).join(" › ")}>{t.name}</span><span className="text-muted shrink-0">{hours(t.hours)}</span></li>
                    ))}
                  </ul>
                </div>
              )}
            </div>
          )}
        </aside>
      </div>
    </div>
  );
}
