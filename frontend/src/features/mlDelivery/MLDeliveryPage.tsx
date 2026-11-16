// «ML Delivery Pipeline»: отметка «в проекте есть DS-часть» и привязка треда Opportunity
// из Rocket Chat, факты, документы 01–08 (черновик → утверждение DS). Влияние на оценку — следующие этапы.

import { useEffect, useState } from "react";
import { Download, Loader2 } from "lucide-react";
import { waitForJobResult } from "../../services/api";
import { getWBSFlat } from "../../services/wbsFlatApi";
import * as wbsStore from "../../components/wbs/wbs-store";
import { MarkdownDoc } from "./MarkdownDoc";
import { mlDeliveryApi, type DSTasksResponse, type MLArtifacts, type MLDeliveryResponse } from "./api";

const fmt = (iso?: string) => (iso ? new Date(iso).toLocaleString("ru-RU") : "");

export function MLDeliveryPage({ projectId }: { projectId: string }) {
  const [data, setData] = useState<MLDeliveryResponse | null>(null);
  const [link, setLink] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [art, setArt] = useState<MLArtifacts>({ facts: [], docs: [] });
  const [notes, setNotes] = useState("");
  const [job, setJob] = useState("");
  const [sel, setSel] = useState<string[]>([]);
  const [open, setOpen] = useState("");
  const [wikiNote, setWikiNote] = useState("");
  const [ds, setDs] = useState<DSTasksResponse | null>(null);
  const [dsSel, setDsSel] = useState<string[]>([]);
  const [dsNote, setDsNote] = useState("");
  const [parentUrl, setParentUrl] = useState("");

  const loadArt = () => mlDeliveryApi.artifacts(projectId).then(setArt);
  const loadDs = () => mlDeliveryApi.tasks(projectId).then(setDs);

  useEffect(() => {
    let alive = true;
    setError("");
    mlDeliveryApi.get(projectId)
      .then((d) => { if (alive) { setData(d); setLink(d.state.threadUrl ?? ""); setNotes(d.state.notes ?? ""); } })
      .catch((e) => alive && setError(e instanceof Error ? e.message : String(e)));
    mlDeliveryApi.artifacts(projectId).then((a) => alive && setArt(a)).catch(() => undefined);
    mlDeliveryApi.tasks(projectId).then((t) => alive && setDs(t)).catch(() => undefined);
    return () => { alive = false; };
  }, [projectId]);

  // Фоновая задача (факты или документы): ждём результат и перечитываем состояние и артефакты.
  // «Обновить DS-задачи»: сервер сам добавляет новые задачи в WBS (без дублей); здесь — итог и свежий WBS.
  const runDsJob = async () => {
    setBusy(true); setError(""); setDsNote(""); setJob("Готовим и добавляем DS-задачи…");
    try {
      const r = await waitForJobResult<{ added: number; changed: number; skipped: number; pending: number; warnings: number }>((await mlDeliveryApi.startTasks(projectId)).jobId);
      setDsNote(`Добавлено задач: ${r.added}, обновлено: ${r.changed}, пропущено дублей: ${r.skipped}, ждут вашего решения: ${r.pending}`);
    } catch (e) { setError(e instanceof Error ? e.message : String(e)); }
    try {
      wbsStore.replace(projectId, await getWBSFlat(projectId));
      setData(await mlDeliveryApi.get(projectId)); await loadDs(); setDsSel([]);
    } catch { /* WBS подтянется при открытии редактора */ }
    finally { setBusy(false); setJob(""); }
  };

  const runJob = async (start: () => Promise<{ jobId: string }>, label: string) => {
    setBusy(true); setError(""); setJob(label);
    try {
      await waitForJobResult((await start()).jobId);
    } catch (e) { setError(e instanceof Error ? e.message : String(e)); }
    try { setData(await mlDeliveryApi.get(projectId)); await loadArt(); await loadDs(); setDsSel([]); }
    catch (e) { setError((p) => p || (e instanceof Error ? e.message : String(e))); }
    finally { setBusy(false); setJob(""); }
  };

  // Применение выбранных DS-задач меняет WBS: подтягиваем свежую версию в браузерное хранилище редактора.
  const applyDs = async () => {
    setBusy(true); setError(""); setDsNote("");
    try {
      const r = await mlDeliveryApi.applyTasks(projectId, dsSel);
      setDsSel([]);
      setDsNote(`Применено изменений: ${r.applied}`);
      try { wbsStore.replace(projectId, await getWBSFlat(projectId)); } catch { /* редактор подхватит при открытии */ }
      setData(await mlDeliveryApi.get(projectId));
      await loadDs();
    } catch (e) { setError(e instanceof Error ? e.message : String(e)); }
    finally { setBusy(false); }
  };

  const run = async (fn: () => Promise<MLDeliveryResponse>) => {
    setBusy(true); setError("");
    try {
      const d = await fn(); setData(d); setLink(d.state.threadUrl ?? "");
      const notes: string[] = [];
      if (d.wikiError) notes.push(`Утверждено, но в SalesWiki не опубликовано: ${d.wikiError}`);
      else if (d.wikiPublished !== undefined) notes.push(`Опубликовано в SalesWiki: ${d.wikiPublished}`);
      if (d.passportNote) notes.push(d.passportNote);
      else if (d.passportFacts !== undefined) notes.push(`В паспорт PRD добавлено предложенных фактов из треда: ${d.passportFacts}`);
      if (notes.length) setWikiNote(notes.join(". "));
    }
    catch (e) { setError(e instanceof Error ? e.message : String(e)); }
    finally { setBusy(false); }
  };

  if (!data) {
    return error
      ? <div className="p-6 text-danger text-[13px]">{error}</div>
      : <div className="h-full flex items-center justify-center text-secondary"><Loader2 className="w-5 h-5 animate-spin mr-2" />Загрузка…</div>;
  }
  const st = data.state;
  return (
    <div className="h-full overflow-auto p-6 max-w-4xl space-y-5">
      <header>
        <h2 className="text-[16px] text-primary font-semibold">ML Delivery Pipeline</h2>
        <p className="text-[12.5px] text-secondary mt-1">
          Для проектов с DS-частью. Документы создаются по запросу пользователя, не автоматически.
        </p>
      </header>

      {st.stale && (
        <p className="rounded-md border border-amber-500/40 bg-amber-950/30 px-3 py-2 text-[12.5px] text-amber-300">
          Перенесено из прошлой версии PRD. Пересоберите факты, перепроверьте и заново утвердите документы.
        </p>
      )}

      <label className="flex items-center gap-2 text-[13px] text-primary cursor-pointer">
        <input type="checkbox" checked={st.hasDS} disabled={busy}
          onChange={(e) => void run(() => mlDeliveryApi.update(projectId, { hasDS: e.target.checked }))} />
        В проекте есть DS-часть
      </label>

      <section className="rounded-lg border border-panel bg-panel p-4 space-y-3">
        <h3 className="text-[13px] text-primary font-medium">Тред Opportunity в Rocket Chat</h3>
        {!data.rocketChatEnabled && (
          <p className="text-[12.5px] text-warning">Rocket Chat не настроен, обратитесь к администратору ArcSpace.</p>
        )}
        <div className="flex gap-2">
          <input value={link} onChange={(e) => setLink(e.target.value)} placeholder="Ссылка на сообщение-голову треда (…?msg=…)"
            aria-label="Ссылка на тред" className="flex-1 h-9 px-3 rounded-md border border-[var(--border-color)] bg-transparent text-[13px] text-primary" />
          <button type="button" disabled={busy || link.trim() === (st.threadUrl ?? "")}
            onClick={() => void run(() => mlDeliveryApi.update(projectId, { threadUrl: link.trim() }))}
            className="h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-secondary hover:text-primary disabled:opacity-40 cursor-pointer">
            Сохранить
          </button>
          <button type="button" disabled={busy || !st.threadUrl || !data.rocketChatEnabled}
            onClick={() => void run(() => mlDeliveryApi.fetchThread(projectId))}
            className="inline-flex items-center gap-1.5 h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-primary hover:bg-panel disabled:opacity-40 cursor-pointer">
            {busy ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Download className="w-3.5 h-3.5" />}Загрузить тред
          </button>
        </div>
        {st.threadFetchedAt ? (
          <p className="text-[12.5px] text-secondary">
            Загружено: «{st.threadTitle}», сообщений: {st.threadMessages}, {fmt(st.threadFetchedAt)}
          </p>
        ) : st.threadUrl ? <p className="text-[12.5px] text-secondary">Тред привязан, но ещё не загружен.</p> : null}
      </section>

      <section className="rounded-lg border border-panel bg-panel p-4 space-y-3">
        <h3 className="text-[13px] text-primary font-medium">Факты</h3>
        <textarea value={notes} onChange={(e) => setNotes(e.target.value)} rows={3} aria-label="Заметки DS"
          placeholder="Заметки DS: уточнения, которых нет в треде (добавляются к фактам)"
          className="w-full px-3 py-2 rounded-md border border-[var(--border-color)] bg-transparent text-[13px] text-primary" />
        <div className="flex gap-2 items-center">
          <button type="button" disabled={busy || notes === (st.notes ?? "")}
            onClick={() => void run(() => mlDeliveryApi.update(projectId, { notes }))}
            className="h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-secondary hover:text-primary disabled:opacity-40 cursor-pointer">
            Сохранить заметки
          </button>
          <button type="button" disabled={busy}
            onClick={() => void runJob(() => mlDeliveryApi.startFacts(projectId), "Собираем факты…")}
            className="h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-primary hover:bg-panel disabled:opacity-40 cursor-pointer">
            Собрать факты
          </button>
          <span className="text-[12.5px] text-secondary">
            {st.factsCount ? `Фактов: ${st.factsCount}, ${fmt(st.factsAt)}` : "Факты ещё не собраны"}
          </span>
        </div>
        {art.facts.length > 0 && (
          <details className="text-[12.5px] text-secondary">
            <summary className="cursor-pointer">Показать факты ({art.facts.length})</summary>
            <ul className="mt-2 space-y-1.5">
              {art.facts.map((f) => (
                <li key={f.id}><b className="text-primary">{f.id}</b> [{f.topic}] {f.statement}
                  <div className="opacity-70">«{f.quote}» — {f.source === "prd" ? `PRD, строка ${f.line}` : `тред, сообщение ${f.msgId}`}</div></li>
              ))}
            </ul>
          </details>
        )}
      </section>

      <section className="rounded-lg border border-panel bg-panel p-4 space-y-3">
        <div className="flex items-center gap-2 flex-wrap">
          <h3 className="text-[13px] text-primary font-medium">Документы 01–08</h3>
          {st.docsStatus === "approved"
            ? <span className="text-[12px] text-success">Утверждено: {st.approval?.by}, {fmt(st.approval?.at)} (версия {st.approval?.version})</span>
            : st.docsVersion ? <span className="text-[12px] text-warning">Черновик, не проверено DS</span> : null}
          {!!st.openTbd && <span className="text-[12px] text-secondary">Открытых TBD: {st.openTbd}</span>}
        </div>
        <div className="flex gap-2 flex-wrap">
          <button type="button" disabled={busy || (!st.factsCount && !st.notes)}
            onClick={() => void runJob(() => mlDeliveryApi.startDocs(projectId), "Создаём документы (до 10 минут)…")}
            className="h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-primary hover:bg-panel disabled:opacity-40 cursor-pointer">
            Создать все документы
          </button>
          <button type="button" disabled={busy || sel.length === 0}
            onClick={() => void runJob(() => mlDeliveryApi.startDocs(projectId, sel), "Пересоздаём выбранные документы…")}
            className="h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-primary hover:bg-panel disabled:opacity-40 cursor-pointer">
            Пересоздать выбранные ({sel.length})
          </button>
          {st.docsStatus === "approved"
            ? <button type="button" disabled={busy} onClick={() => void run(() => mlDeliveryApi.reopen(projectId))}
                className="h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-secondary hover:text-primary cursor-pointer">Снять утверждение</button>
            : <button type="button" disabled={busy || !st.docsVersion} onClick={() => void run(() => mlDeliveryApi.approve(projectId))}
                className="h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-primary hover:bg-panel disabled:opacity-40 cursor-pointer">Утвердить документы</button>}
        </div>
        {!!st.docsVersion && (
          <div className="space-y-1.5">
            <div className="flex gap-2 flex-wrap items-center">
              <input value={parentUrl} onChange={(e) => setParentUrl(e.target.value)} aria-label="Ссылка на родителя в SalesWiki"
                placeholder={st.wiki ? "Родитель выбран; другая ссылка заменит его" : "Родитель в SalesWiki: найдём по названию треда или вставьте ссылку"}
                className="flex-1 min-w-64 h-9 px-3 rounded-md border border-[var(--border-color)] bg-transparent text-[13px] text-primary" />
              <button type="button" disabled={busy || st.docsStatus !== "approved"} onClick={() => void run(() => mlDeliveryApi.publish(projectId, parentUrl.trim()))}
                className="h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-primary hover:bg-panel disabled:opacity-40 cursor-pointer">
                В SalesWiki
              </button>
            </div>
            {st.docsStatus !== "approved" && <p className="text-[12.5px] text-secondary">В SalesWiki публикуются только утверждённые документы: сначала нажмите «Утвердить документы».</p>}
            {st.wiki?.publishedAt && (
              <p className="text-[12.5px] text-secondary">
                В SalesWiki: версия {st.wiki.publishedVersion}, {fmt(st.wiki.publishedAt)}
                {st.wiki.parentUrl && <> · <a className="underline" href={st.wiki.parentUrl} target="_blank" rel="noopener noreferrer">родитель</a></>}
                {st.wiki.folderUrl && <> · <a className="underline" href={st.wiki.folderUrl} target="_blank" rel="noopener noreferrer">папка «ML Delivery Pipeline»</a></>}
              </p>
            )}
          </div>
        )}
        {wikiNote && <p className="text-[12.5px] text-secondary">{wikiNote}</p>}
        {job && <p className="text-[12.5px] text-secondary flex items-center gap-2"><Loader2 className="w-3.5 h-3.5 animate-spin" />{job}</p>}
        <ul className="divide-y divide-[var(--border-color)]">
          {art.docs.map((d) => (
            <li key={d.num} className="py-2">
              <div className="flex items-center gap-2 text-[13px]">
                <input type="checkbox" aria-label={`Выбрать ${d.num}`} checked={sel.includes(d.num)}
                  onChange={(e) => setSel(e.target.checked ? [...sel, d.num] : sel.filter((n) => n !== d.num))} />
                <button type="button" className="text-primary hover:underline cursor-pointer text-left"
                  onClick={() => setOpen(open === d.num ? "" : d.num)}>
                  {d.num} {d.title}
                </button>
                {d.na && <span className="text-[12px] text-secondary">N/A: {d.naReason}</span>}
                {!!d.tbd?.length && <span className="text-[12px] text-warning">TBD: {d.tbd.length}</span>}
              </div>
              {open === d.num && !d.na && (
                <div className="mt-2 space-y-2">
                  <MarkdownDoc markdown={d.markdown ?? ""} busy={busy} onSave={async (md) => {
                    setBusy(true); setError("");
                    try { await mlDeliveryApi.saveDoc(projectId, d.num, md); setData(await mlDeliveryApi.get(projectId)); await loadArt(); }
                    catch (e) { setError(e instanceof Error ? e.message : String(e)); throw e; }
                    finally { setBusy(false); }
                  }} />
                  {!!d.tbd?.length && (
                    <ul className="text-[12.5px] text-secondary list-disc pl-5">
                      {d.tbd.map((t, i) => <li key={i}>{t.question} <span className="opacity-70">(владелец: {t.owner}; {t.impact})</span></li>)}
                    </ul>
                  )}
                </div>
              )}
            </li>
          ))}
        </ul>
      </section>

      <section className="rounded-lg border border-panel bg-panel p-4 space-y-3">
        <div className="flex items-center gap-2 flex-wrap">
          <h3 className="text-[13px] text-primary font-medium">DS-задачи в WBS</h3>
          {st.dsTasks?.basis === "draft" && <span className="text-[12px] text-warning">Основано на непроверенных документах</span>}
          {st.dsTasks?.basis === "approved" && <span className="text-[12px] text-success">Основано на утверждённых документах</span>}
        </div>
        <p className="text-[12.5px] text-secondary">
          Составляет DS-задачи по документам (компоненты 02, контракт 04, оценка качества 05, план 06) и сразу добавляет их в WBS с полным описанием и ссылкой на раздел документа. Задачи, похожие на уже существующие, не добавляются. Задачи помечены «ML Delivery Pipeline»; проверяет их DS. Обновление уже добавленных задач, которые вы правили вручную, и удаление устаревших — только по вашему решению ниже.
        </p>
        <div className="flex gap-2 flex-wrap">
          <button type="button" disabled={busy || !st.docsVersion}
            onClick={() => void runDsJob()}
            className="h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-primary hover:bg-panel disabled:opacity-40 cursor-pointer">
            Обновить DS-задачи по документам
          </button>
          {st.dsTasks?.appliedAt && (st.estimateReview
            ? <button type="button" disabled={busy} onClick={() => void run(() => mlDeliveryApi.reviewEstimate(projectId, false))}
                className="h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-secondary hover:text-primary cursor-pointer">Снять отметку «оценка проверена»</button>
            : <button type="button" disabled={busy} onClick={() => void run(() => mlDeliveryApi.reviewEstimate(projectId, true))}
                className="h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-primary hover:bg-panel cursor-pointer">Оценка DS-части проверена</button>)}
          <button type="button" disabled={busy || dsSel.length === 0} onClick={() => void applyDs()}
            className="h-9 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-primary hover:bg-panel disabled:opacity-40 cursor-pointer">
            Применить выбранное ({dsSel.length})
          </button>
        </div>
        {st.estimateReview
          ? <p className="text-[12.5px] text-success">Оценка DS-части проверена: {st.estimateReview.by}, {fmt(st.estimateReview.at)}</p>
          : st.dsTasks?.appliedAt && <p className="text-[12.5px] text-warning">Оценка DS-части не проверена DS</p>}
        {dsNote && <p className="text-[12.5px] text-success">{dsNote}</p>}
        {ds?.estimate.before && (
          <p className="text-[12.5px] text-secondary">
            Оценка WBS, часы: до — полная {ds.estimate.before.fullHours}, AI {ds.estimate.before.aiHours}; сейчас — полная {ds.estimate.after.fullHours}, AI {ds.estimate.after.aiHours}
            {" "}(разница: полная {ds.estimate.after.fullHours - ds.estimate.before.fullHours >= 0 ? "+" : ""}{ds.estimate.after.fullHours - ds.estimate.before.fullHours}, AI {ds.estimate.after.aiHours - ds.estimate.before.aiHours >= 0 ? "+" : ""}{ds.estimate.after.aiHours - ds.estimate.before.aiHours})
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
        {!!ds?.proposal?.changes.length && <p className="text-[12.5px] text-primary">Ждёт вашего решения:</p>}
        {!!ds?.proposal?.changes.length && (
          <ul className="divide-y divide-[var(--border-color)]">
            {ds.proposal.changes.map((c) => (
              <li key={c.key} className="py-2 flex gap-2 items-start text-[13px]">
                <input type="checkbox" aria-label={`Применить ${c.key}`} className="mt-1" checked={dsSel.includes(c.key)}
                  onChange={(e) => setDsSel(e.target.checked ? [...dsSel, c.key] : dsSel.filter((k) => k !== c.key))} />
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
      </section>

      {error && <p className="text-[12.5px] text-danger">{error}</p>}
    </div>
  );
}
