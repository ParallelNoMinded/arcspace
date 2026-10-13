// «Код»: сверка спроектированного графа с реализацией. Модель кода приходит
// из внешнего инструмента (repowise export --format structurizr или любой
// другой экспортёр Structurizr DSL) и OpenAPI реализации. Находки попадают в
// матрицу дрейфов (колонка «Дизайн ↔ код») и в алерты.

import { useEffect, useState, type ChangeEvent } from "react";
import { Loader2, Upload } from "lucide-react";
import { archControlApi } from "./api";
import type { CodeDrift } from "./types";

const readFile = (e: ChangeEvent<HTMLInputElement>) => {
  const f = e.target.files?.[0];
  e.target.value = "";
  return f ? f.text().then((text) => ({ name: f.name, text })) : Promise.resolve(null);
};

export function CodeDriftTab({ projectId, onChanged }: { projectId: string; onChanged?: () => void }) {
  const [data, setData] = useState<CodeDrift | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [dsl, setDsl] = useState<{ name: string; text: string } | null>(null);
  const [openapi, setOpenapi] = useState<{ name: string; text: string } | null>(null);
  const [commit, setCommit] = useState("");

  useEffect(() => {
    let alive = true;
    archControlApi.codeDrift(projectId)
      .then((d) => alive && setData(d))
      .catch((e) => alive && setError(e instanceof Error ? e.message : String(e)))
      .finally(() => alive && setLoading(false));
    return () => { alive = false; };
  }, [projectId]);

  const upload = async () => {
    setBusy(true); setError("");
    try {
      setData(await archControlApi.uploadCodeModel(projectId, {
        structurizr: dsl?.text, openapi: openapi?.text, commit: commit.trim() || undefined, source: dsl ? "repowise" : undefined,
      }));
      setDsl(null); setOpenapi(null);
      onChanged?.();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const fileBtn = "inline-flex items-center gap-1 h-7 px-2.5 rounded-md border border-[var(--border-color)] text-[12px] text-secondary hover:text-primary cursor-pointer";
  return (
    <div className="grid gap-4 lg:grid-cols-[1fr_380px]">
      <section className="rounded-lg border border-panel bg-panel min-w-0">
        <div className="px-4 py-3 border-b border-[var(--border-subtle)]"><h2 className="text-[15px] font-semibold text-heading">Дизайн ↔ код</h2></div>
        {loading ? <p className="p-4 flex items-center gap-2 text-[12.5px] text-secondary"><Loader2 className="w-4 h-4 animate-spin" />Загрузка…</p>
          : !data ? <p className="p-4 text-[12.5px] text-secondary">Модель кода ещё не загружена. Загрузите выгрузку repowise (или другого экспортёра C4) и OpenAPI реализации — справа.</p>
          : (
            <div className="p-4 space-y-4 text-[12.5px]">
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                {[
                  ["Совпало элементов", `${data.matched.length} из ${data.designTotal}`],
                  ["Нет в коде", String(data.notInCode)],
                  ["Есть только в коде", String(data.codeOnly)],
                  ["Операции API", data.hasOpenapi ? `${data.matchedOps} из ${data.designOps} · в коде ${data.codeOps}` : "—"],
                ].map(([l, v]) => (
                  <div key={l}><div className="text-[11.5px] text-muted">{l}</div><div className="text-[16px] font-semibold text-heading">{v}</div></div>
                ))}
              </div>
              <p className="text-muted">
                Загружено {new Date(data.uploadedAt).toLocaleString("ru-RU")}{data.uploadedBy && ` · ${data.uploadedBy}`}{data.commit && <> · коммит <span className="font-mono">{data.commit}</span></>}
                {data.source && ` · ${data.source}`}. Находки — в «Дрейфах», колонка «Дизайн ↔ код».
              </p>
              {data.matched.length > 0 && (
                <table className="w-full text-[12px]">
                  <thead><tr className="text-muted text-left"><th className="font-normal py-1">В схемах</th><th className="font-normal">В коде</th></tr></thead>
                  <tbody>{data.matched.map((m) => (
                    <tr key={m.design} className="border-t border-[var(--border-subtle)]"><td className="py-1 text-primary">{m.name}</td><td className="text-secondary">{m.codeName}</td></tr>
                  ))}</tbody>
                </table>
              )}
              {data.findings.length > 0 && (
                <ul className="space-y-1">
                  {data.findings.map((f, i) => (
                    <li key={i} className="flex gap-2"><span className={`badge ${f.severity === "high" ? "badge-danger" : f.severity === "medium" ? "badge-warning" : "badge-neutral"}`}>{f.dim}</span><span className="text-primary">{f.message}</span></li>
                  ))}
                </ul>
              )}
            </div>
          )}
        {error && <p className="px-4 pb-4 text-[12.5px] text-danger">{error}</p>}
      </section>

      <aside className="rounded-lg border border-panel bg-panel min-w-0">
        <div className="px-4 py-3 border-b border-[var(--border-subtle)]"><h2 className="text-[15px] font-semibold text-heading">Загрузить модель кода</h2></div>
        <div className="p-4 space-y-3 text-[12.5px]">
          <p className="text-secondary">
            В репозитории проекта: <code className="font-mono text-[11.5px]">repowise init --yes --no-prose</code>, затем <code className="font-mono text-[11.5px]">repowise export --format structurizr</code>.
            Подойдёт и любой другой экспортёр Structurizr DSL. OpenAPI — спецификация, которую отдаёт реализованный сервис.
          </p>
          <div className="flex flex-wrap gap-2">
            <label className={fileBtn}><Upload className="w-3.5 h-3.5" />{dsl ? dsl.name : "Structurizr DSL"}
              <input type="file" accept=".dsl,.txt" className="sr-only" onChange={(e) => readFile(e).then(setDsl)} />
            </label>
            <label className={fileBtn}><Upload className="w-3.5 h-3.5" />{openapi ? openapi.name : "OpenAPI кода"}
              <input type="file" accept=".yaml,.yml,.json" className="sr-only" onChange={(e) => readFile(e).then(setOpenapi)} />
            </label>
          </div>
          <label className="grid gap-1"><span className="text-muted">Коммит (необязательно)</span>
            <input value={commit} onChange={(e) => setCommit(e.target.value)} className="h-7 px-2 rounded border border-[var(--border-color)] bg-transparent text-primary font-mono" />
          </label>
          <button type="button" disabled={busy || (!dsl && !openapi)} onClick={upload}
            className="inline-flex items-center gap-1 h-8 px-3 rounded-md bg-[var(--accent)] text-[var(--accent-contrast)] cursor-pointer disabled:opacity-50">
            {busy && <Loader2 className="w-3.5 h-3.5 animate-spin" />}Сверить с дизайном
          </button>
        </div>
      </aside>
    </div>
  );
}
