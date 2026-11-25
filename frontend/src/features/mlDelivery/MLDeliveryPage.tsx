// «ML Delivery Pipeline»: отметка «в проекте есть DS-часть» и привязка треда Opportunity
// из Rocket Chat, факты, документы 01–08 (черновик → утверждение DS) и публикация в SalesWiki.
// DS-задачи в WBS добавляются на странице WBS (DSTasksAction).

import { useEffect, useState } from "react";
import { Download, Loader2 } from "lucide-react";
import { waitForJobResult } from "../../services/api";
import { MarkdownDoc } from "./MarkdownDoc";
import { mlDeliveryApi, type MLArtifacts, type MLDeliveryResponse } from "./api";

const fmt = (iso?: string) => (iso ? new Date(iso).toLocaleString("ru-RU") : "");

export function MLDeliveryPage({ projectId, onFocusDoc }: { projectId: string; onFocusDoc?: (num: string) => void }) {
  const [data, setData] = useState<MLDeliveryResponse | null>(null);
  const [link, setLink] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [art, setArt] = useState<MLArtifacts>({ facts: [], docs: [] });
  const [notes, setNotes] = useState("");
  const [job, setJob] = useState("");
  const [sel, setSel] = useState<string[]>([]);
  const [open, setOpen] = useState("");
  const [rev, setRev] = useState(0);
  const [wikiNote, setWikiNote] = useState("");
  const [parentUrl, setParentUrl] = useState("");

  const loadArt = () => mlDeliveryApi.artifacts(projectId).then(setArt);

  // Помощник в чате видит открытый документ и может заменить его текст (событие шлёт сам чат после сохранения).
  useEffect(() => { onFocusDoc?.(open); return () => onFocusDoc?.(""); }, [open, onFocusDoc]);
  useEffect(() => {
    const changed = (e: Event) => {
      if ((e as CustomEvent<{ projectId?: string }>).detail?.projectId !== projectId) return;
      void mlDeliveryApi.get(projectId).then(setData).then(loadArt).then(() => setRev((r) => r + 1)).catch((err) => setError(err instanceof Error ? err.message : String(err)));
    };
    window.addEventListener("arcspace:ml-doc-changed", changed);
    return () => window.removeEventListener("arcspace:ml-doc-changed", changed);
  }, [projectId]);

  useEffect(() => {
    let alive = true;
    setError("");
    mlDeliveryApi.get(projectId)
      .then((d) => { if (alive) { setData(d); setLink(d.state.threadUrl ?? ""); setNotes(d.state.notes ?? ""); } })
      .catch((e) => alive && setError(e instanceof Error ? e.message : String(e)));
    mlDeliveryApi.artifacts(projectId).then((a) => alive && setArt(a)).catch(() => undefined);
    return () => { alive = false; };
  }, [projectId]);

  // Фоновая задача (факты или документы): ждём результат и перечитываем состояние и артефакты.
  const runJob = async (start: () => Promise<{ jobId: string }>, label: string) => {
    setBusy(true); setError(""); setWikiNote(""); setJob(label);
    try {
      const r = await waitForJobResult<{ resolved?: number; docs?: number }>((await start()).jobId);
      if (r?.resolved) setWikiNote(`Решения из паспорта подставлены вместо TBD: ${r.resolved}. Документов пересоздано: ${r.docs ?? 0}.`);
    } catch (e) { setError(e instanceof Error ? e.message : String(e)); }
    try { setData(await mlDeliveryApi.get(projectId)); await loadArt(); }
    catch (e) { setError((p) => p || (e instanceof Error ? e.message : String(e))); }
    finally { setBusy(false); setJob(""); }
  };

  // Замечания аудита к документу: каждая цитата-свидетельство — отдельная пометка в его тексте.
  // shortcut: пересоздаётся на каждый рендер, число замечаний мало; мемоизировать, если потребуется.
  const notesFor = (num: string) => (data?.state.audit?.findings ?? []).flatMap((f) => f.evidence.filter((e) => e.doc === num).map((e) => ({ message: f.message, quote: e.quote })));

  const run = async (fn: () => Promise<MLDeliveryResponse>) => {
    setBusy(true); setError("");
    try {
      const d = await fn(); setData(d); setLink(d.state.threadUrl ?? "");
      await loadArt();
      const notes: string[] = [];
      if (d.wikiPublished !== undefined) notes.push(`Опубликовано в SalesWiki: ${d.wikiPublished}`);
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
          Исходные данные изменились. Пересоберите факты, перепроверьте и заново утвердите документы.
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
          <button type="button" disabled={busy || art.docs.length !== 8}
            onClick={() => void runJob(() => mlDeliveryApi.startAudit(projectId), "Проверяем согласованность…")}
            className="h-9 px-3 rounded-md border border-panel text-[12.5px] disabled:opacity-40">Проверить согласованность</button>
          <button type="button" disabled={busy || !st.openTbd}
            onClick={() => void runJob(() => mlDeliveryApi.startGaps(projectId), "Готовим варианты решений…")}
            className="h-9 px-3 rounded-md border border-panel text-[12.5px] disabled:opacity-40">Предложить решения TBD</button>
        </div>
        {!!st.openTbd && <p className="text-[12.5px] text-secondary">Варианты для TBD появятся в пробелах паспорта PRD. Выберите решение в «Контроле архитектуры», отметьте документ и запустите пересоздание выбранных: решения подставятся вместо TBD без пересоздания текста. Затем обновите DS-задачи. Предлагаемые часы проверяет DS.</p>}
        {st.audit && <div className="text-[12.5px] text-secondary" aria-label="Проверка согласованности">
          <p>Проверка согласованности: {st.audit.status === "pass" ? "замечаний не найдено" : st.audit.status === "fail" ? "есть замечания" : "не завершена"} (версия {st.audit.version})</p>
          {st.audit.error && <p>{st.audit.error}</p>}
          {!!st.audit.findings?.length && <p>Замечания отмечены в текстах документов (счётчик рядом с названием).</p>}
        </div>}
        {art.quality && <div className="text-[12.5px] text-secondary" aria-label="Качество ML Delivery">
          <p>Фактов с цитатой: {art.quality.quotedFacts}/{art.quality.facts} ({Math.round(art.quality.quoteShare*100)}%). Открытых TBD: {art.quality.openTbd}.</p>
          <p>Правки DS: {art.quality.editedDocs} документов из {art.quality.trackedDocs} с сохранённым черновиком; добавлено слов {art.quality.addedWords}, убрано {art.quality.removedWords} (перестановки не учитываются); закрыто TBD: {art.quality.closedTbd}.</p>
          {art.quality.reviewSeconds !== undefined && <p>От начала проверки DS: {Math.round(art.quality.reviewSeconds/60)} мин календарного времени, включая перерывы.</p>}
        </div>}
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
        {st.docsStatus === "approved" && st.hasDS && <p className="text-[12.5px] text-secondary">DS-задачи по утверждённым документам добавляются на странице WBS, кнопка «DS-задачи».</p>}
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
                {!!notesFor(d.num).length && <span className="text-[12px] text-warning">замечаний: {notesFor(d.num).length}</span>}
              </div>
              {open === d.num && !d.na && (
                <div className="mt-2 space-y-2">
                  <MarkdownDoc key={`${d.num}:${rev}`} markdown={d.markdown ?? ""} notes={notesFor(d.num)} busy={busy} onSave={async (md) => {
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

      {error && <p className="text-[12.5px] text-danger">{error}</p>}
    </div>
  );
}
