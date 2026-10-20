// Цены моделей (FinOps): администратор задаёт цену $ за 1M токенов, она
// перекрывает встроенную таблицу и AI_PRICING_JSON и сразу применяется к
// новым вызовам. Сверху — модели, чьи вызовы за 7 дней записаны по $0 без цены.

import { useCallback, useEffect, useMemo, useState } from "react";
import { monitoringApi, type ModelPrice, type UnpricedModel } from "./api";

const SOURCE_LABEL: Record<ModelPrice["source"], string> = { default: "в коде", file: "AI_PRICING_JSON", admin: "администратор" };

interface Draft { model: string; prompt: string; completion: string }

const parsePrice = (s: string) => {
  const v = Number(s.replace(",", ".").trim());
  return s.trim() !== "" && Number.isFinite(v) && v >= 0 && v <= 1000 ? v : null;
};

export function ModelPricesPanel() {
  const [prices, setPrices] = useState<ModelPrice[]>([]);
  const [unpriced, setUnpriced] = useState<UnpricedModel[]>([]);
  const [filter, setFilter] = useState("");
  const [draft, setDraft] = useState<Draft | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const r = await monitoringApi.prices();
      setPrices(r.prices); setUnpriced(r.unpriced); setError("");
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  const shown = useMemo(() => {
    const q = filter.trim().toLowerCase();
    return q ? prices.filter((p) => p.model.toLowerCase().includes(q)) : prices;
  }, [prices, filter]);

  const edit = (model: string, p?: ModelPrice) =>
    setDraft({ model, prompt: p ? String(p.promptUsdPerM) : "", completion: p ? String(p.completionUsdPerM) : "" });

  const save = async () => {
    if (!draft) return;
    const prompt = parsePrice(draft.prompt), completion = parsePrice(draft.completion);
    if (!draft.model.trim() || prompt === null || completion === null) {
      setError("Укажите модель и обе цены: число от 0 до 1000 $ за 1M токенов");
      return;
    }
    setBusy(true);
    try {
      await monitoringApi.setPrice(draft.model.trim(), prompt, completion);
      setDraft(null);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const reset = async (model: string) => {
    setBusy(true);
    try {
      await monitoringApi.resetPrice(model);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const input = "h-7 w-20 px-2 rounded-md border border-panel bg-transparent text-[12px]";

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-sm font-semibold text-heading">Цены моделей</h3>
        <span className="text-[12px] text-muted">$ за 1M токенов; цена администратора применяется к новым вызовам сразу</span>
        <div className="ml-auto flex items-center gap-2 text-[12px]">
          <input aria-label="Поиск модели" placeholder="поиск модели" value={filter} onChange={(e) => setFilter(e.target.value)} className="h-7 px-2 rounded-md border border-panel bg-transparent" />
          <button type="button" onClick={() => edit("")} className="h-7 px-2.5 rounded-md border border-panel text-secondary hover:text-primary cursor-pointer">Добавить модель</button>
        </div>
      </div>
      {error && <p className="text-[12.5px] text-danger">{error}</p>}

      {unpriced.length > 0 && (
        <div className="rounded-lg border border-[var(--warning)]/40 bg-card px-3 py-2 text-[12.5px]">
          <p className="text-warning mb-1">Нет цены: вызовы за 7 дней учтены как $0</p>
          <ul className="flex flex-col gap-1">
            {unpriced.map((u) => (
              <li key={u.model} className="flex items-center gap-2">
                <span className="font-mono">{u.model}</span>
                <span className="text-muted">{u.calls} вызовов · {u.tokens.toLocaleString("ru-RU")} токенов</span>
                <button type="button" onClick={() => edit(u.model)} className="ml-auto text-[var(--accent)] cursor-pointer">задать цену</button>
              </li>
            ))}
          </ul>
        </div>
      )}

      {draft && (
        <form className="flex flex-wrap items-center gap-2 rounded-lg border border-panel bg-card px-3 py-2 text-[12px]" onSubmit={(e) => { e.preventDefault(); save(); }}>
          <input aria-label="Модель" placeholder="provider/model" value={draft.model} onChange={(e) => setDraft({ ...draft, model: e.target.value })} className={`${input} w-64 font-mono`} />
          <label className="inline-flex items-center gap-1 text-secondary">вход <input aria-label="Цена входа" inputMode="decimal" value={draft.prompt} onChange={(e) => setDraft({ ...draft, prompt: e.target.value })} className={input} /></label>
          <label className="inline-flex items-center gap-1 text-secondary">выход <input aria-label="Цена выхода" inputMode="decimal" value={draft.completion} onChange={(e) => setDraft({ ...draft, completion: e.target.value })} className={input} /></label>
          <button type="submit" disabled={busy} className="h-7 px-2.5 rounded-md bg-[var(--accent)]/15 text-[var(--accent)] cursor-pointer disabled:opacity-50">Сохранить</button>
          <button type="button" onClick={() => setDraft(null)} className="h-7 px-2.5 rounded-md text-secondary cursor-pointer">Отмена</button>
        </form>
      )}

      <div className="overflow-x-auto rounded-lg border border-panel bg-card max-h-80">
        <table className="w-full text-left text-[12.5px]">
          <thead className="text-muted text-[11.5px]">
            <tr>{["Модель", "Вход", "Выход", "Источник", ""].map((h) => <th key={h} className="px-3 py-2 font-normal">{h}</th>)}</tr>
          </thead>
          <tbody>
            {shown.map((p) => (
              <tr key={p.model} className="border-t border-[var(--border-subtle)]">
                <td className="px-3 py-1.5 font-mono">{p.model}</td>
                <td className="px-3 py-1.5">{p.promptUsdPerM}</td>
                <td className="px-3 py-1.5">{p.completionUsdPerM}</td>
                <td className="px-3 py-1.5 text-secondary" title={p.updatedBy ? `${p.updatedBy}, ${p.updatedAt ? new Date(p.updatedAt).toLocaleString("ru-RU") : ""}` : undefined}>{SOURCE_LABEL[p.source]}</td>
                <td className="px-3 py-1.5 whitespace-nowrap text-right">
                  <button type="button" onClick={() => edit(p.model, p)} className="text-[var(--accent)] cursor-pointer">изменить</button>
                  {p.source === "admin" && <button type="button" disabled={busy} onClick={() => reset(p.model)} className="ml-3 text-secondary hover:text-primary cursor-pointer" title="Вернуть цену из таблицы или AI_PRICING_JSON">сбросить</button>}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
