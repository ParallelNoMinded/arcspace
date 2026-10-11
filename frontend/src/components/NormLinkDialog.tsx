import { useEffect, useMemo, useState } from "react";
import { ArrowRight, BookOpen, Link2, Search, Sparkles } from "lucide-react";
import type { NormItem, WBSTask } from "../types";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "./wbs/ui/dialog";
import { Button } from "./wbs/ui/button";
import {
  MAX_FREE_SCALE,
  MIN_FREE_SCALE,
  allowedScales,
  fitBreakdown,
  normHours,
  searchNorms,
  snapNormScale,
  suggestNorms,
} from "../domain/wbs/norm-link";

// Привязка работы без норматива к нормативу из каталога (вкладка «Риски», ADR-027).
// Часы пересчитываются по тем же правилам, что и при генерации: норматив × коэффициент.

const fmt = (h: number) => h.toLocaleString("ru-RU", { maximumFractionDigits: 1 });
/** Коэффициенты — с шагом 0.05, поэтому два знака. */
const fmtK = (k: number) => k.toLocaleString("ru-RU", { maximumFractionDigits: 2 });

/** Правка задачи при привязке: часы по нормативу, риск снят, разбивка приведена к новым часам. */
export function buildNormLinkPatch(task: WBSTask, norm: NormItem, scale: number, rationale: string) {
  const k = snapNormScale(scale, norm);
  const { full, ai } = normHours(norm, k);
  // У задачи набора AI-разработки (ADR-029) её часы — AI-оценка норматива.
  const hours = task.track === "ai" ? ai : full;
  // Недописанный черновик («…при разборе рисков: ») сохраняется законченной фразой.
  const text = rationale.trim().replace(/[\s:—-]+$/, "");
  return {
    normId: norm.id,
    normTitle: norm.title,
    normScale: k,
    estimatedHours: hours,
    aiHours: ai,
    normRisk: null,
    estimateRationale: text ? (/[.!?]$/.test(text) ? text : `${text}.`) : `Привязано к нормативу «${norm.title}» (${norm.id}) с коэффициентом ${fmtK(k)}.`,
    estimateDetails: fitBreakdown(task.estimateDetails ?? null, hours),
  };
}

interface NormLinkDialogProps {
  open: boolean;
  task: WBSTask | null;
  /** Название истории — для подбора похожих нормативов. */
  storyName?: string;
  norms: NormItem[];
  onClose: () => void;
  onLink: (patch: ReturnType<typeof buildNormLinkPatch>) => void | Promise<void>;
}

export function NormLinkDialog({ open, task, storyName, norms, onClose, onLink }: NormLinkDialogProps) {
  const [query, setQuery] = useState("");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [scaleInput, setScaleInput] = useState("1");
  const [rationale, setRationale] = useState("");
  const [rationaleTouched, setRationaleTouched] = useState(false);
  const [saving, setSaving] = useState(false);

  const suggestions = useMemo(
    () => (task ? suggestNorms(`${task.name} ${task.description ?? ""} ${storyName ?? ""}`, norms, 5) : []),
    [task, storyName, norms],
  );
  const results = useMemo(() => searchNorms(query, norms, 50), [query, norms]);
  const selected = useMemo(() => norms.find((n) => n.id === selectedId) ?? null, [norms, selectedId]);
  const scales = selected ? allowedScales(selected) : null;
  const k = selected ? snapNormScale(Number(scaleInput.replace(",", ".")), selected) : 1;
  const hours = selected ? normHours(selected, k) : null;

  // Сброс при открытии на новую задачу; лучшая подсказка выбирается сразу.
  useEffect(() => {
    if (!open || !task) return;
    setQuery("");
    setScaleInput("1");
    setRationaleTouched(false);
    setSaving(false);
    setSelectedId(suggestions[0]?.norm.id ?? null);
  }, [open, task?.id]);

  // Черновик обоснования следует за выбором, пока пользователь его не правил.
  useEffect(() => {
    if (rationaleTouched || !selected) return;
    setRationale(`Привязано к нормативу «${selected.title}» (${selected.id}) с коэффициентом ${fmtK(k)} при разборе рисков: `);
  }, [selected, k, rationaleTouched]);

  if (!task) return null;
  const current = task.estimatedHours ?? 0;
  const aiTask = task.track === "ai";
  const target = hours ? (aiTask ? hours.ai : hours.full) : 0;
  const delta = hours ? target - current : 0;

  const normRow = (n: NormItem, score?: number) => {
    const active = n.id === selectedId;
    const own = allowedScales(n);
    return (
      <button
        key={n.id}
        type="button"
        onClick={() => { setSelectedId(n.id); setScaleInput("1"); }}
        aria-pressed={active}
        className={`w-full text-left rounded-md border px-2.5 py-1.5 transition-colors cursor-pointer focus-ring ${
          active
            ? "border-[color-mix(in_srgb,var(--accent)_55%,transparent)] bg-[var(--accent-bg)]"
            : "border-[var(--border-subtle)] bg-[var(--bg-panel)] hover:border-[var(--border-color)]"
        }`}
      >
        <span className="flex items-center gap-1.5 flex-wrap">
          <span className="badge badge-neutral font-mono leading-none">{n.id}</span>
          <span className="text-[12.5px] text-primary leading-snug">{n.title}</span>
        </span>
        <span className="mt-0.5 flex items-center gap-2 text-[11px] font-mono text-muted flex-wrap">
          {n.category && <span>{n.category}</span>}
          <span>{fmt(n.baseHours)} ч</span>
          {own && <span>× {own.map(fmtK).join(" / ")}</span>}
          {typeof score === "number" && <span className="text-[var(--accent)]">совпадений: {score}</span>}
        </span>
      </button>
    );
  };

  const submit = async () => {
    if (!selected || saving) return;
    setSaving(true);
    try {
      await onLink(buildNormLinkPatch(task, selected, k, rationale));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={(o) => { if (!o && !saving) onClose(); }}>
      <DialogContent className="max-w-4xl max-h-[88vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2"><Link2 className="h-4 w-4" /> Привязать к нормативу</DialogTitle>
          <DialogDescription>
            «{task.name}» — сейчас {aiTask ? `${fmt(current)} ч AI-разработки` : <>{fmt(current)} ч полная{typeof task.aiHours === "number" ? ` · ${fmt(task.aiHours)} ч AI` : ""}</>} (экспертная оценка ИИ).
            После привязки часы пересчитываются по нормативу, риск снимается, задача входит в итоги.
          </DialogDescription>
        </DialogHeader>

        {norms.length === 0 ? (
          <p role="alert" className="text-[12.5px] text-warning">
            Каталог нормативов недоступен — проверьте подключение к справочнику нормирования.
          </p>
        ) : (
          <div className="grid gap-4 md:grid-cols-2">
            <div className="space-y-3 min-w-0">
              {suggestions.length > 0 && (
                <div>
                  <p className="text-[10.5px] font-mono uppercase tracking-wider text-muted mb-1.5 flex items-center gap-1">
                    <Sparkles className="h-3 w-3" /> Похожие на эту работу
                  </p>
                  <div className="space-y-1.5" aria-label="Похожие нормативы">{suggestions.map((s) => normRow(s.norm, s.score))}</div>
                </div>
              )}
              <div>
                <p className="text-[10.5px] font-mono uppercase tracking-wider text-muted mb-1.5">Весь каталог</p>
                <label className="relative block mb-1.5">
                  <Search className="absolute left-2 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted" />
                  <input
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    placeholder="Поиск по id, названию, категории"
                    aria-label="Поиск норматива"
                    className="w-full h-8 rounded-md border border-[var(--border-color)] bg-[var(--bg-input)] pl-7 pr-2 text-[12.5px] text-primary outline-none focus:border-[var(--accent)]"
                  />
                </label>
                <div className="space-y-1.5 max-h-64 overflow-y-auto pr-1" aria-label="Каталог нормативов">
                  {results.length ? results.map((n) => normRow(n)) : (
                    <p className="text-[12px] text-muted italic">Ничего не найдено</p>
                  )}
                </div>
              </div>
            </div>

            <div className="space-y-3 min-w-0">
              {selected && hours ? (
                <>
                  <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-panel)] p-3">
                    <p className="text-[10.5px] font-mono uppercase tracking-wider text-muted mb-1 flex items-center gap-1">
                      <BookOpen className="h-3 w-3" /> Выбранный норматив
                    </p>
                    <p className="text-[13px] text-primary">{selected.title} <span className="font-mono text-muted">({selected.id})</span></p>
                    {selected.scaleDescription && <p className="mt-1 text-[12px] text-secondary leading-snug">Масштаб: {selected.scaleDescription}</p>}
                  </div>

                  <div>
                    <p className="text-[10.5px] font-mono uppercase tracking-wider text-muted mb-1.5">Коэффициент масштаба</p>
                    {scales ? (
                      <div className="flex flex-wrap gap-1.5" role="radiogroup" aria-label="Коэффициент норматива">
                        {scales.map((m) => {
                          const desc = (selected.scalingCoefficients ?? []).find((c) => c.multiplier === m)?.description;
                          const active = m === k;
                          return (
                            <button
                              key={m}
                              type="button"
                              role="radio"
                              aria-checked={active}
                              onClick={() => setScaleInput(String(m))}
                              title={desc || (m === 1 ? "Базовый объём" : undefined)}
                              className={`rounded-md border px-2.5 py-1 text-left cursor-pointer focus-ring ${
                                active ? "border-[var(--accent)] bg-[var(--accent-bg)] text-[var(--accent)]" : "border-[var(--border-color)] text-secondary hover:text-primary"
                              }`}
                            >
                              <span className="font-mono text-[12.5px]">× {fmtK(m)}</span>
                              <span className="block text-[11px] text-muted max-w-[220px] leading-snug">{desc || (m === 1 ? "базовый объём" : "")}</span>
                            </button>
                          );
                        })}
                      </div>
                    ) : (
                      <label className="flex items-center gap-2 text-[12px] text-secondary">
                        <input
                          type="number"
                          min={MIN_FREE_SCALE}
                          max={MAX_FREE_SCALE}
                          step={0.05}
                          value={scaleInput}
                          onChange={(e) => setScaleInput(e.target.value)}
                          onBlur={() => setScaleInput(String(k))}
                          aria-label="Коэффициент"
                          className="w-24 h-8 rounded-md border border-[var(--border-color)] bg-[var(--bg-input)] px-2 font-mono text-primary outline-none focus:border-[var(--accent)]"
                        />
                        у норматива нет своих коэффициентов — от {fmtK(MIN_FREE_SCALE)} до {fmtK(MAX_FREE_SCALE)}
                      </label>
                    )}
                  </div>

                  <div className="rounded-md border border-[color-mix(in_srgb,var(--accent)_40%,transparent)] bg-[var(--accent-bg)] p-3" aria-label="Предпросмотр оценки">
                    <p className="font-mono text-[13px] text-heading">
                      {aiTask
                        ? <>AI-разработка: {fmt(selected.vibecodingHours > 0 ? selected.vibecodingHours : selected.baseHours * 0.125)} ч × {fmtK(k)} = {fmt(hours.ai)} ч</>
                        : <>{fmt(selected.baseHours)} ч × {fmtK(k)} = {fmt(hours.full)} ч <span className="text-secondary">· AI {fmt(hours.ai)} ч</span></>}
                    </p>
                    <p className="mt-1 text-[12px] text-secondary flex items-center gap-1.5 flex-wrap">
                      было {fmt(current)} ч <ArrowRight className="h-3 w-3" /> станет {fmt(target)} ч
                      {Math.abs(delta) >= 0.05 && (
                        <span className={delta > 0 ? "text-warning" : "text-success"}>({delta > 0 ? "+" : "−"}{fmt(Math.abs(delta))} ч)</span>
                      )}
                    </p>
                  </div>

                  <label className="block">
                    <span className="text-[10.5px] font-mono uppercase tracking-wider text-muted">Обоснование привязки</span>
                    <textarea
                      value={rationale}
                      onChange={(e) => { setRationale(e.target.value); setRationaleTouched(true); }}
                      rows={3}
                      className="mt-1 w-full rounded-md border border-[var(--border-color)] bg-[var(--bg-input)] px-2.5 py-2 text-[12.5px] text-primary outline-none focus:border-[var(--accent)]"
                    />
                  </label>
                  {task.estimateRationale && (
                    <p className="text-[11.5px] text-muted leading-snug">Прежнее обоснование ИИ: {task.estimateRationale}</p>
                  )}
                </>
              ) : (
                <p className="text-[12.5px] text-muted">Выберите норматив слева — здесь появится расчёт часов.</p>
              )}
            </div>
          </div>
        )}

        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={saving}>Отмена</Button>
          <Button onClick={submit} disabled={!selected || saving}>
            <Link2 className="h-3.5 w-3.5 mr-1" /> {saving ? "Привязка…" : "Привязать"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
