// «ML Delivery Pipeline»: отметка «в проекте есть DS-часть» и привязка треда Opportunity
// из Rocket Chat. Генерация документов 01–08 и влияние на оценку — следующие этапы.

import { useEffect, useState } from "react";
import { Download, Loader2 } from "lucide-react";
import { mlDeliveryApi, type MLDeliveryResponse } from "./api";

const fmt = (iso?: string) => (iso ? new Date(iso).toLocaleString("ru-RU") : "");

export function MLDeliveryPage({ projectId }: { projectId: string }) {
  const [data, setData] = useState<MLDeliveryResponse | null>(null);
  const [link, setLink] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let alive = true;
    setError("");
    mlDeliveryApi.get(projectId)
      .then((d) => { if (alive) { setData(d); setLink(d.state.threadUrl ?? ""); } })
      .catch((e) => alive && setError(e instanceof Error ? e.message : String(e)));
    return () => { alive = false; };
  }, [projectId]);

  const run = async (fn: () => Promise<MLDeliveryResponse>) => {
    setBusy(true); setError("");
    try { const d = await fn(); setData(d); setLink(d.state.threadUrl ?? ""); }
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
    <div className="h-full overflow-auto p-6 max-w-3xl space-y-5">
      <header>
        <h2 className="text-[16px] text-primary font-semibold">ML Delivery Pipeline</h2>
        <p className="text-[12.5px] text-secondary mt-1">
          Для проектов с DS-частью. Документы создаются по запросу пользователя, не автоматически.
        </p>
      </header>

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

      {error && <p className="text-[12.5px] text-danger">{error}</p>}
    </div>
  );
}
