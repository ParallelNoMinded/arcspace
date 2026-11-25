// DS-задачи из ML Delivery Pipeline на странице WBS: кнопка в панели действий и диалог с итогом,
// решениями DS и отметкой «оценка проверена». Страница ML Delivery работает только с документами.

import { useCallback, useEffect, useState } from "react";
import { Loader2, Workflow } from "lucide-react";
import { waitForJobResult } from "../../services/api";
import { getWBSFlat } from "../../services/wbsFlatApi";
import * as wbsStore from "../../components/wbs/wbs-store";
import { Button } from "../../components/wbs/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "../../components/wbs/ui/dialog";
import { mlDeliveryApi, type DSTasksResponse, type MLDeliveryState } from "./api";

const fmt = (iso?: string) => (iso ? new Date(iso).toLocaleString("ru-RU") : "");
// Суммы часов приходят с хвостами двоичной арифметики (166.29999999999995).
const hrs = (n: number) => Math.round(n * 10) / 10;
const sign = (n: number) => (n >= 0 ? "+" : "") + hrs(n);
const btn = "h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-primary hover:bg-panel disabled:opacity-40 cursor-pointer";

export function DSTasksAction({ projectId }: { projectId: string }) {
  const [st, setSt] = useState<MLDeliveryState | null>(null);
  const [ds, setDs] = useState<DSTasksResponse | null>(null);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [note, setNote] = useState("");
  const [sel, setSel] = useState<string[]>([]);

  const load = useCallback(async () => {
    setSt((await mlDeliveryApi.get(projectId)).state);
    setDs(await mlDeliveryApi.tasks(projectId));
  }, [projectId]);

  useEffect(() => {
    let alive = true;
    setSt(null); setDs(null);
    mlDeliveryApi.get(projectId).then((d) => alive && setSt(d.state)).catch(() => undefined);
    mlDeliveryApi.tasks(projectId).then((t) => alive && setDs(t)).catch(() => undefined);
    return () => { alive = false; };
  }, [projectId]);

  // Кнопки нет у проектов без DS-части.
  if (!st?.hasDS) return null;
  const approved = st.docsStatus === "approved";

  // Задачи и решения меняют WBS на сервере: подтягиваем свежую версию в браузерное хранилище редактора.
  const refresh = async () => {
    try { wbsStore.replace(projectId, await getWBSFlat(projectId)); } catch { /* редактор подхватит при открытии */ }
    try { await load(); setSel([]); } catch (e) { setError((p) => p || (e instanceof Error ? e.message : String(e))); }
  };
  const guard = async (fn: () => Promise<void>) => {
    setBusy(true); setError(""); setNote("");
    try { await fn(); } catch (e) { setError(e instanceof Error ? e.message : String(e)); }
    await refresh();
    setBusy(false);
  };
  const runJob = () => guard(async () => {
    const r = await waitForJobResult<{ added: number; changed: number; removedDuplicates?: number; skipped: number; pending: number }>((await mlDeliveryApi.startTasks(projectId)).jobId);
    setNote(`Добавлено задач: ${r.added}, обновлено: ${r.changed}, пропущено дублей: ${r.skipped}, убрано дублей: ${r.removedDuplicates ?? 0}, ждут вашего решения: ${r.pending}`);
  });
  const apply = () => guard(async () => {
    const r = await mlDeliveryApi.applyTasks(projectId, sel);
    setNote(`Применено изменений: ${r.applied}`);
  });
  const review = (on: boolean) => guard(async () => { await mlDeliveryApi.reviewEstimate(projectId, on); });

  const e = ds?.estimate;
  return (
    <>
      <Button size="sm" variant="outline" onClick={() => setOpen(true)} disabled={!approved}
        title={approved ? undefined : "Сначала утвердите документы в ML Delivery Pipeline"}>
        <Workflow className="h-3.5 w-3.5" /> DS-задачи
      </Button>
      <Dialog open={open} onOpenChange={(o) => { if (!o && !busy) setOpen(false); }}>
        <DialogContent className="max-w-[760px] max-h-[85vh] overflow-auto">
          <DialogHeader><DialogTitle>DS-задачи из ML Delivery Pipeline</DialogTitle></DialogHeader>
          <div className="space-y-3 text-[13px]">
            <p className="text-[12.5px] text-secondary">
              Задачи составляются по утверждённым документам (компоненты 02, контракт 04, оценка качества 05, план 06) и добавляются в WBS с полным описанием и ссылкой на раздел документа. Задачи, похожие на существующие, не добавляются, а дубли среди уже добавленных убираются сами (правленные вами вручную не трогаются). Новые задачи помечены «ML Delivery Pipeline»; затем их проверяет DS. Обновление добавленных задач, которые вы правили вручную, и удаление устаревших — только по вашему решению ниже.
            </p>
            <div className="flex gap-2 flex-wrap">
              <button type="button" className={btn} disabled={busy || !approved} onClick={() => void runJob()}>
                {st.dsTasks?.appliedAt ? "Обновить DS-задачи по документам" : "Добавить DS-задачи по документам"}
              </button>
              {approved && (st.estimateReview
                ? <button type="button" className={btn} disabled={busy} onClick={() => void review(false)}>Снять отметку «оценка проверена»</button>
                : <button type="button" className={btn} disabled={busy} onClick={() => void review(true)}>Оценка DS-части проверена</button>)}
              {!!ds?.proposal?.changes.length && <button type="button" className={btn} disabled={busy || sel.length === 0 || ds.proposalStale} onClick={() => void apply()}>Применить выбранное ({sel.length})</button>}
            </div>
            {busy && <p className="text-[12.5px] text-secondary flex items-center gap-2"><Loader2 className="w-3.5 h-3.5 animate-spin" />Работаем с DS-задачами…</p>}
            {st.estimateReview
              ? <p className="text-[12.5px] text-success">Оценка DS-части проверена: {st.estimateReview.by}, {fmt(st.estimateReview.at)}</p>
              : <p className="text-[12.5px] text-warning">Оценка DS-части не проверена DS</p>}
            <p className="text-[12.5px] text-secondary">Задачи без норматива сначала подтвердите во вкладке «Риски». Они входят в итоги и сравнение «до/после» после подтверждения. Проверить существующую оценку можно и без добавления новых задач.</p>
            {note && <p className="text-[12.5px] text-success">{note}</p>}
            {error && <p className="text-[12.5px] text-danger">{error}</p>}
            {e?.before && (
              <p className="text-[12.5px] text-secondary">
                Оценка WBS, часы: до — полная {hrs(e.before.fullHours)}, AI {hrs(e.before.aiHours)}; сейчас — полная {hrs(e.after.fullHours)}, AI {hrs(e.after.aiHours)}
                {" "}(разница: полная {sign(e.after.fullHours - e.before.fullHours)}, AI {sign(e.after.aiHours - e.before.aiHours)})
              </p>
            )}
            {ds?.proposalStale && <p className="text-[12.5px] text-warning">Документы изменились после подготовки предложения: подготовьте его заново.</p>}
            {!!ds?.proposal?.warnings?.length && <p className="text-[12px] text-secondary">Отброшено моделью некорректных задач: {ds.proposal.warnings.length}</p>}
            {ds?.proposal && ds.proposal.changes.length === 0 && <p className="text-[12.5px] text-secondary">Решений не требуется: DS-задачи в WBS соответствуют документам.</p>}
            {!!ds?.proposal?.skipped?.length && (
              <details className="text-[12px] text-secondary">
                <summary className="cursor-pointer">Не добавлено как дубли: {ds.proposal.skipped.length}</summary>
                <ul className="mt-1 list-disc pl-5">{ds.proposal.skipped.map((k, i) => <li key={i}>«{k.name}» похожа на «{k.duplicateOf}»</li>)}</ul>
              </details>
            )}
            {!!ds?.proposal?.removed?.length && (
              <details className="text-[12px] text-secondary">
                <summary className="cursor-pointer">Убрано как дубли уже добавленных задач: {ds.proposal.removed.length}</summary>
                <ul className="mt-1 list-disc pl-5">{ds.proposal.removed.map((k, i) => <li key={i}>«{k.name}» дублировала «{k.duplicateOf}»</li>)}</ul>
              </details>
            )}
            {!!ds?.proposal?.changes.length && <p className="text-[12.5px] text-primary">Ждёт вашего решения:</p>}
            {!!ds?.proposal?.changes.length && (
              <ul className="divide-y divide-[var(--border-color)]">
                {ds.proposal.changes.map((c) => (
                  <li key={c.key} className="py-2 flex gap-2 items-start">
                    <input type="checkbox" aria-label={`Применить ${c.key}`} className="mt-1" checked={sel.includes(c.key)}
                      onChange={(ev) => setSel(ev.target.checked ? [...sel, c.key] : sel.filter((k) => k !== c.key))} />
                    <div className="space-y-0.5">
                      <div className="text-primary">
                        <b>{c.kind === "add" ? "Добавить" : c.kind === "change" ? "Изменить" : "Убрать"}</b>{" "}
                        {c.task?.name ?? c.before?.name}
                        {c.task && <span className="text-secondary"> · {c.task.hours} ч · {c.task.role || "ML-инженер"} · {c.task.mlRef}</span>}
                        {c.kind === "change" && c.before && <span className="text-secondary"> (было {c.before.hours} ч)</span>}
                        {c.kind === "remove" && c.before && <span className="text-secondary"> · {c.before.hours} ч · {c.before.mlRef}</span>}
                      </div>
                      {c.manual && <div className="text-[12px] text-warning">Задача правилась вручную после генерации: проверьте перед применением.</div>}
                      {c.task?.rationale && <div className="text-[12px] text-secondary">{c.task.rationale}</div>}
                      {c.task?.newStory && <div className="text-[12px] text-secondary">Новая история: {c.task.newStory}</div>}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
