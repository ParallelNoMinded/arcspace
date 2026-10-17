import { useCallback, useEffect, useState } from "react";
import { GitCompare, RefreshCw } from "lucide-react";
import { fetchGenerationRuns, fetchRunsDrift } from "../services/api";
import type { DriftSection, GenerationRun, QualityReport, RunsDriftResult } from "../services/api";
import { useUIState } from "../context/DashboardContext";

// Метрики качества Q и дрейфа D (ADR-039, ADR-050) в интерфейсе мониторинга.

const Q_VERDICT: Record<string, { label: string; cls: string }> = {
  pass: { label: "принят", cls: "text-emerald-400" },
  warn: { label: "есть замечания", cls: "text-amber-400" },
  fail: { label: "не принят", cls: "text-red-400" },
  blocked: { label: "заблокирован", cls: "text-red-400" },
  insufficient: { label: "мало данных", cls: "text-muted" },
};

const D_VERDICT: Record<string, { label: string; cls: string }> = {
  excellent: { label: "отлично", cls: "text-emerald-400" },
  ok: { label: "норма", cls: "text-emerald-400" },
  warn: { label: "заметный дрейф", cls: "text-amber-400" },
  alarm: { label: "сильный дрейф", cls: "text-red-400" },
  insufficient: { label: "мало данных", cls: "text-muted" },
};

const INPUT_LABEL: Record<string, string> = {
  prd: "PRD",
  prompts: "промпты",
  norms: "нормативы",
  pipeline: "пайплайн",
};

const KIND_LABEL: Record<string, string> = {
  analyze: "анализ",
  reanalyze: "переанализ",
  diagram: "диаграмма",
  diagram_all: "все диаграммы",
  wbs_tasks: "задачи WBS",
  wbs_hermes: "WBS (Hermes)",
};

function kindLabel(k: string) {
  if (k.startsWith("diagram:")) return `диаграмма ${k.slice(8).toUpperCase()}`;
  return KIND_LABEL[k] ?? k;
}

export function qVerdict(v: string) {
  return Q_VERDICT[v] ?? { label: v, cls: "text-muted" };
}

export function dVerdict(v: string) {
  return D_VERDICT[v] ?? { label: v, cls: "text-muted" };
}

function inputLabel(k: string) {
  return k.startsWith("route:") ? `модель ${k.slice(6)}` : INPUT_LABEL[k] ?? k;
}

/** created_at::text из Postgres («2026-10-11 17:16:00.123+03») → «2026-10-11 17:16». */
export function fmtTs(ts: string) {
  return ts ? ts.replace("T", " ").slice(0, 16) : "—";
}

function pct(v: number) {
  return `${Math.round(v * 100)}%`;
}

function barColor(v: number) {
  return v >= 0.85 ? "bg-emerald-500/70" : v >= 0.6 ? "bg-amber-500/70" : "bg-red-500/70";
}

function Bar({ value }: { value: number }) {
  return (
    <div className="h-1.5 w-full rounded-full bg-elevated overflow-hidden">
      <div className={`h-full ${barColor(value)}`} style={{ width: `${Math.max(0, Math.min(1, value)) * 100}%` }} />
    </div>
  );
}

/** Карточка метрики Q: итог, измерения и компоненты с промахами. */
export function QualityCard({ quality }: { quality: QualityReport }) {
  const [open, setOpen] = useState<string | null>(null);
  const v = qVerdict(quality.verdict);
  return (
    <div className="rounded-xl border border-panel bg-card p-4 flex flex-col gap-3">
      <div className="flex items-center gap-4">
        <div className={`text-4xl font-mono font-bold ${v.cls}`}>{Math.round(quality.q)}</div>
        <div>
          <div className="text-[11px] font-mono uppercase tracking-wider text-muted">Качество Q</div>
          <div className={`text-xs font-mono uppercase tracking-wider ${v.cls}`}>{v.label}</div>
          <div className="text-[11px] font-mono text-muted mt-1">pass ≥ 85 · fail &lt; 70 или измерение &lt; 60%</div>
        </div>
      </div>
      {quality.violations && quality.violations.length > 0 && (
        <div className="text-[11.5px] font-mono text-amber-300 border border-amber-500/40 bg-amber-950/20 rounded-lg px-3 py-2">
          {quality.violations.map((x, i) => (
            <div key={i}>• {x}</div>
          ))}
        </div>
      )}
      <div className="flex flex-col gap-1.5">
        {quality.dimensions.map((d) => (
          <div key={d.key}>
            <button
              onClick={() => setOpen(open === d.key ? null : d.key)}
              disabled={!d.applicable}
              className="w-full grid grid-cols-[minmax(0,1fr)_120px_44px] items-center gap-3 text-left text-[11.5px] font-mono text-secondary hover:text-primary disabled:opacity-50"
              title={d.applicable ? "Показать компоненты" : "Измерение неприменимо к проекту"}
            >
              <span className="truncate">{d.title}</span>
              {d.applicable ? <Bar value={d.value} /> : <span className="text-muted">н/п</span>}
              <span className="text-right">{d.applicable ? pct(d.value) : ""}</span>
            </button>
            {open === d.key && (
              <div className="ml-3 mt-1 mb-2 flex flex-col gap-1 border-l border-panel pl-3">
                {d.components.map((c) => (
                  <div key={c.key} className="text-[11px] font-mono text-muted">
                    <div className="flex items-center gap-2">
                      <span className="truncate">{c.title}</span>
                      <span className="ml-auto">
                        {!c.applicable ? "н/п" : c.den ? `${c.num ?? 0}/${c.den} · ${pct(c.value)}` : pct(c.value)}
                      </span>
                    </div>
                    {c.misses && c.misses.length > 0 && (
                      <div className="opacity-80 truncate" title={c.misses.join("\n")}>
                        промахи: {c.misses.join(", ")}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
        ))}
      </div>
    </div>
  );
}

function DriftSectionView({ title, section }: { title: string; section: DriftSection }) {
  if (!section.applicable) return null;
  return (
    <div className="flex flex-col gap-1">
      <div className="text-[11px] font-mono uppercase tracking-wider text-muted">
        {title} · дрейф {pct(section.drift)}
      </div>
      {section.components
        .filter((c) => c.applicable)
        .map((c) => (
          <div key={c.key} className="text-[11px] font-mono text-secondary">
            <div className="grid grid-cols-[minmax(0,1fr)_120px_44px] items-center gap-3">
              <span className="truncate">{c.title}</span>
              <Bar value={c.similarity} />
              <span className="text-right">{pct(c.similarity)}</span>
            </div>
            {((c.onlyA?.length ?? 0) > 0 || (c.onlyB?.length ?? 0) > 0) && (
              <div className="text-muted ml-2">
                {c.onlyA && c.onlyA.length > 0 && <div className="truncate" title={c.onlyA.join("\n")}>− было: {c.onlyA.join(", ")}</div>}
                {c.onlyB && c.onlyB.length > 0 && <div className="truncate" title={c.onlyB.join("\n")}>+ стало: {c.onlyB.join(", ")}</div>}
              </div>
            )}
          </div>
        ))}
    </div>
  );
}

/** Вкладка «Стабильность»: история прогонов генерации и дрейф между ними. */
export function StabilityTabPanel() {
  const { projectId } = useUIState();
  const [runs, setRuns] = useState<GenerationRun[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [picked, setPicked] = useState<string[]>([]);
  const [cmp, setCmp] = useState<RunsDriftResult | null>(null);
  const [cmpLoading, setCmpLoading] = useState(false);

  const validProject = !!projectId && projectId !== "saving...";

  const load = useCallback(async () => {
    if (!validProject) return;
    setLoading(true);
    setError(null);
    try {
      setRuns(await fetchGenerationRuns(projectId));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, [projectId, validProject]);

  useEffect(() => {
    setRuns([]);
    setPicked([]);
    setCmp(null);
    load();
  }, [load]);

  const togglePick = (id: string) => {
    setCmp(null);
    setPicked((p) => (p.includes(id) ? p.filter((x) => x !== id) : [...p.slice(-1), id]));
  };

  const compare = async () => {
    if (picked.length !== 2) return;
    // A — более ранний прогон: список отсортирован от новых к старым.
    const [a, b] = [...picked].sort((x, y) => runs.findIndex((r) => r.id === y) - runs.findIndex((r) => r.id === x));
    setCmpLoading(true);
    setError(null);
    try {
      setCmp(await fetchRunsDrift(a, b));
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setCmpLoading(false);
    }
  };

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-center gap-2">
        <h3 className="text-sm font-semibold text-heading font-mono uppercase tracking-wider">Стабильность генерации</h3>
        <button
          onClick={compare}
          disabled={picked.length !== 2 || cmpLoading}
          className="ml-auto px-2.5 py-1.5 text-[11px] font-mono rounded-lg border border-panel text-secondary hover:text-accent transition-colors flex items-center gap-1 disabled:opacity-50"
          title="Отметьте два прогона, чтобы сравнить их"
        >
          <GitCompare className="w-3 h-3" />
          {cmpLoading ? "Сравнение..." : `Сравнить (${picked.length}/2)`}
        </button>
        <button
          onClick={load}
          disabled={loading || !validProject}
          className="px-2.5 py-1.5 text-[11px] font-mono rounded-lg border border-panel text-secondary hover:text-accent transition-colors flex items-center gap-1 disabled:opacity-50"
        >
          <RefreshCw className={`w-3 h-3 ${loading ? "animate-spin" : ""}`} /> Обновить
        </button>
      </div>
      {!validProject && (
        <div className="text-xs font-mono text-muted border border-dashed border-panel rounded-lg px-3 py-4 text-center">
          Откройте сохранённый проект, чтобы увидеть историю его генераций.
        </div>
      )}
      {error && (
        <div className="text-xs font-mono text-red-400 border border-red-800/40 bg-red-950/20 rounded-lg px-3 py-2">{error}</div>
      )}
      <p className="text-[12px] font-mono text-muted">
        Каждая генерация (анализ, схема, WBS) записывается прогоном. Дрейф — насколько прогон отличается от предыдущего при тех же вводных:
        если PRD и модель не менялись, а результат другой — генерация нестабильна. Отметьте два прогона и нажмите «Сравнить».
      </p>
      {validProject && !loading && runs.length === 0 && !error && (
        <div className="text-xs font-mono text-muted border border-dashed border-panel rounded-lg px-3 py-4 text-center">
          Прогонов пока нет. Они записываются при анализе и перегенерации артефактов.
        </div>
      )}
      {validProject && !loading && runs.length === 1 && (
        <div className="text-xs font-mono text-muted border border-dashed border-panel rounded-lg px-3 py-3">
          Пока один прогон — сравнивать не с чем, поэтому дрейф и часы пустые. Перегенерируйте схему или WBS: появится второй прогон и его дрейф к этому.
        </div>
      )}

      {cmp && (
        <div className="rounded-xl border border-panel bg-card p-4 flex flex-col gap-3">
          <div className="flex items-center gap-4">
            <div className={`text-4xl font-mono font-bold ${dVerdict(cmp.drift.verdict).cls}`}>
              {Math.round(cmp.drift.stability)}
            </div>
            <div>
              <div className="text-[11px] font-mono uppercase tracking-wider text-muted">Стабильность · D = {cmp.drift.drift.toFixed(2)}</div>
              <div className={`text-xs font-mono uppercase tracking-wider ${dVerdict(cmp.drift.verdict).cls}`}>
                {dVerdict(cmp.drift.verdict).label}
              </div>
              <div className="text-[11px] font-mono text-muted mt-1">
                часы: {Math.round(cmp.drift.hoursA)} → {Math.round(cmp.drift.hoursB)} ({cmp.drift.hoursDeltaPct >= 0 ? "+" : ""}
                {cmp.drift.hoursDeltaPct.toFixed(1)}%)
                {cmp.qualityA && cmp.qualityB && ` · Q: ${Math.round(cmp.qualityA.q)} → ${Math.round(cmp.qualityB.q)}`}
              </div>
            </div>
          </div>
          <div className="text-[11px] font-mono text-muted">
            {cmp.inputsChanged && cmp.inputsChanged.length > 0
              ? `Вводные отличаются: ${cmp.inputsChanged.map(inputLabel).join(", ")}`
              : "Вводные совпадают — расхождение даёт только сама генерация."}
          </div>
          <DriftSectionView title="Архитектура" section={cmp.drift.arch} />
          <DriftSectionView title="WBS" section={cmp.drift.wbs} />
        </div>
      )}

      {runs.length > 0 && (
        <div className="overflow-x-auto rounded-xl border border-panel bg-card">
          <table className="w-full text-left text-[12px] font-mono">
            <thead className="text-muted uppercase text-[10.5px] border-b border-panel">
              <tr>
                <th className="px-3 py-2 w-8" />
                <th className="px-3 py-2">Дата</th>
                <th className="px-3 py-2">Тип</th>
                <th className="px-3 py-2">Q</th>
                <th className="px-3 py-2">Дрейф к прошлому</th>
                <th className="px-3 py-2">Часы</th>
                <th className="px-3 py-2">Что изменилось</th>
              </tr>
            </thead>
            <tbody>
              {runs.map((r) => {
                const dp = r.driftPrev;
                return (
                  <tr
                    key={r.id}
                    onClick={() => togglePick(r.id)}
                    className={`border-b border-panel/50 cursor-pointer hover:bg-elevated/40 ${picked.includes(r.id) ? "bg-cyan-950/20" : ""}`}
                  >
                    <td className="px-3 py-2">
                      <input type="checkbox" readOnly checked={picked.includes(r.id)} aria-label="Выбрать для сравнения" />
                    </td>
                    <td className="px-3 py-2 text-secondary whitespace-nowrap">{fmtTs(r.createdAt)}</td>
                    <td className="px-3 py-2">
                      {kindLabel(r.kind)}
                      {r.fresh && <span className="ml-1 text-muted" title="Без кэша LLM">· fresh</span>}
                    </td>
                    <td className={`px-3 py-2 ${r.quality ? qVerdict(r.quality.verdict).cls : "text-muted"}`}>
                      {r.quality ? Math.round(r.quality.q) : "—"}
                    </td>
                    <td className={`px-3 py-2 ${dp ? dVerdict(dp.verdict).cls : "text-muted"}`}>
                      {dp ? `${dp.drift.toFixed(2)} · ${dVerdict(dp.verdict).label}` : "—"}
                    </td>
                    <td className="px-3 py-2 text-muted">
                      {dp ? `${dp.hoursDeltaPct >= 0 ? "+" : ""}${dp.hoursDeltaPct.toFixed(1)}%` : "—"}
                    </td>
                    <td className="px-3 py-2 text-muted max-w-[260px] truncate">
                      {dp ? (dp.inputsChanged?.length ? dp.inputsChanged.map(inputLabel).join(", ") : "ничего") : "—"}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
