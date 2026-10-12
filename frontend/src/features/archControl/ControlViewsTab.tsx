import { useEffect, useState } from "react";
import { Loader2 } from "lucide-react";
import { renderPuml } from "../../services/api";
import { useTheme } from "../../context/ThemeContext";
import { archControlApi } from "./api";
import type { ControlView, ControlViewKind } from "./types";

const KINDS: [ControlViewKind, string][] = [["security", "Безопасность"], ["observability", "Наблюдаемость"], ["pipelines", "Пайплайны"]];

export function ControlViewsTab({ projectId }: { projectId: string }) {
  const { theme } = useTheme();
  const [kind, setKind] = useState<ControlViewKind>("security");
  const [view, setView] = useState<ControlView | null>(null);
  const [svg, setSvg] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let alive = true;
    setLoading(true); setError(""); setSvg("");
    archControlApi.view(projectId, kind)
      .then(async (v) => {
        if (!alive) return;
        setView(v);
        const out = await renderPuml(v.puml, theme);
        if (alive) setSvg(out);
      })
      .catch((e) => alive && setError(e instanceof Error ? e.message : String(e)))
      .finally(() => alive && setLoading(false));
    return () => { alive = false; };
  }, [projectId, kind, theme]);

  return (
    <div className="grid gap-4 lg:grid-cols-[1fr_340px]">
      <section className="rounded-lg border border-panel bg-panel min-w-0">
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 border-b border-[var(--border-subtle)]">
          <div className="flex rounded-md border border-[var(--border-color)] p-0.5" role="group" aria-label="Схема контроля">
            {KINDS.map(([k, l]) => (
              <button key={k} type="button" aria-pressed={kind === k} onClick={() => setKind(k)} className={`h-7 px-2.5 rounded text-[12px] cursor-pointer ${kind === k ? "bg-[var(--accent)]/15 text-[var(--accent)]" : "text-secondary"}`}>{l}</button>
            ))}
          </div>
          {view && <span className="text-[12px] text-muted">{view.summary}</span>}
        </div>
        <div className="p-4 overflow-auto min-h-[420px]">
          {loading && <p className="flex items-center gap-2 text-[12.5px] text-secondary"><Loader2 className="w-4 h-4 animate-spin" />Строю схему из графа проекта…</p>}
          {error && <p className="text-[12.5px] text-danger">{error}</p>}
          {svg && <div className="[&_svg]:max-w-full [&_svg]:h-auto" dangerouslySetInnerHTML={{ __html: svg }} />}
        </div>
      </section>
      <aside className="rounded-lg border border-panel bg-panel min-w-0">
        <div className="px-4 py-3 border-b border-[var(--border-subtle)]"><h2 className="text-[15px] font-semibold text-heading">Обязательные меры</h2></div>
        <ul>
          {view?.controls.map((c) => (
            <li key={c.id} className="px-4 py-2.5 border-t border-[var(--border-subtle)] first:border-t-0 text-[12.5px] space-y-0.5">
              <div className="flex items-center justify-between gap-2">
                <span className="text-primary font-medium">{c.name}</span>
                {c.present ? <span className="badge badge-success">задано</span> : <span className="badge badge-danger">пробел</span>}
              </div>
              {c.present ? (
                <p className="text-secondary">{c.detail}{c.source && <span className="ml-1.5 font-mono text-[11px] text-[var(--accent)]">{c.source}</span>}</p>
              ) : (
                <p className="text-muted">Нет ни в PRD, ни в решениях. Закройте решением в паспорте или добавьте в PRD.</p>
              )}
            </li>
          ))}
        </ul>
      </aside>
    </div>
  );
}
