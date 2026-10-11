import { useCallback, useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { AlertTriangle, BookOpen, CheckCircle2, Info } from "lucide-react";
import {
  formatHours,
  hasAiHours,
  isAiFallback,
  isPendingNorm,
  taskHours,
  type EstimateInfo,
  type EstimateMode,
} from "@/domain/wbs/estimate";
import { SHOW_FINANCIALS } from "@/domain/financials";
import { ConfidenceBadge, RationaleDetails, hasRationaleDetails } from "./EstimateRationale";

// Всплывающее «Обоснование оценки» у часов задачи (ADR-027): обе оценки, норматив
// с коэффициентом, текст обоснования и статус риска «нет норматива».
// Открывается наведением, фокусом с клавиатуры или кликом (клик закрепляет);
// закрывается по Esc, клику вне окна или уходу курсора (если не закреплено).

const cn = (...parts: (string | false | null | undefined)[]) => parts.filter(Boolean).join(" ");

const POPOVER_WIDTH = 420;
const GAP = 6;
const OPEN_DELAY = 180;
const CLOSE_DELAY = 140;

function isFocusVisible(el: Element): boolean {
  try { return el.matches(":focus-visible"); } catch { return false; }
}

/** Содержимое окна — отдельно, чтобы переиспользовать и тестировать. */
export function EstimateDetails({ info, mode }: { info: EstimateInfo; mode: EstimateMode }) {
  const pending = isPendingNorm(info);
  const confirmed = info.normRisk === "confirmed";
  const hasNorm = !!(info.normId || info.normTitle);
  const ai = hasAiHours(info) ? info.aiHours : null;
  const rationale = info.estimateRationale?.trim();
  const details = info.estimateDetails;
  const full = info.estimatedHours ?? 0;
  // Формула «норматив × коэффициент = полная оценка» (базовые часы восстанавливаются из итога).
  const scale = typeof info.normScale === "number" && info.normScale > 0 ? info.normScale : null;
  const baseHours = hasNorm && scale ? Math.round((full / scale) * 10) / 10 : null;

  const tile = (label: string, value: string, active: boolean, hint?: string) => (
    <div
      className={cn(
        "flex-1 rounded-md border px-2.5 py-1.5",
        active ? "border-[color-mix(in_srgb,var(--accent)_45%,transparent)] bg-[var(--accent-bg)]" : "border-[var(--border-subtle)] bg-[var(--bg-panel)]",
      )}
    >
      <p className={cn("text-[10px] font-mono uppercase tracking-wider", active ? "text-[var(--accent)]" : "text-muted")}>
        {label}{active && " · в итогах"}
      </p>
      <p className={cn("font-mono font-semibold text-[15px] leading-tight mt-0.5", value === "—" ? "text-muted" : "text-heading")}>{value}</p>
      {hint && <p className="text-[10.5px] text-muted leading-snug mt-0.5">{hint}</p>}
    </div>
  );

  return (
    <div className="space-y-2.5">
      <div className="flex items-center justify-between gap-x-2 gap-y-1 flex-wrap">
        <p className="text-[10.5px] font-mono font-bold uppercase tracking-wider text-secondary whitespace-nowrap">Обоснование оценки</p>
        <span className="flex items-center gap-1 flex-wrap">
          <ConfidenceBadge confidence={details?.confidence} />
          {pending && <span className="badge badge-warning leading-none whitespace-nowrap">Риск: нет норматива</span>}
          {confirmed && <span className="badge badge-success leading-none whitespace-nowrap">Риск подтверждён</span>}
        </span>
      </div>

      <div className="flex gap-2">
        {info.track === "ai" ? (
          // Задача AI-трека: своя декомпозиция, оценка — только AI-разработка.
          tile("AI-разработка", `${formatHours(info.estimatedHours ?? 0)} ч`, !pending, "задача набора AI-разработки")
        ) : (
          <>
            {tile("Полная", `${formatHours(info.estimatedHours ?? 0)} ч`, mode === "full" && !pending)}
            {tile(
              "AI",
              ai === null ? "—" : `${formatHours(ai)} ч`,
              mode === "ai" && !pending,
              ai === null ? "нет AI-оценки" : undefined,
            )}
          </>
        )}
      </div>

      <div className="rounded-md border border-[var(--border-subtle)] bg-[var(--bg-panel)] px-2.5 py-2">
        <p className="text-[10px] font-mono uppercase tracking-wider text-muted mb-1 flex items-center gap-1">
          <BookOpen className="h-3 w-3" /> Норматив
        </p>
        {hasNorm ? (
          <div className="text-[12.5px] text-primary leading-snug">
            <span>{info.normTitle || "Без названия"}</span>
            <span className="flex items-center gap-1.5 flex-wrap mt-1">
              {info.normId && <span className="badge badge-neutral font-mono leading-none">{info.normId}</span>}
              {typeof info.normScale === "number" && (
                <span className="badge badge-info font-mono leading-none" title="Коэффициент масштабирования">
                  × {formatHours(info.normScale)}
                </span>
              )}
            </span>
            {baseHours !== null && scale !== null && (
              <span className="block mt-1.5 font-mono text-[11.5px] text-secondary" aria-label="Расчёт по нормативу">
                {formatHours(baseHours)} ч × {formatHours(scale)} = <span className="text-heading">{formatHours(full)} ч</span>
                {ai !== null && <> · AI {formatHours(ai)} ч</>}
              </span>
            )}
          </div>
        ) : (
          <p className="text-[12.5px] text-warning">Норматива нет — экспертная оценка</p>
        )}
      </div>

      <div>
        <p className="text-[10px] font-mono uppercase tracking-wider text-muted mb-1">Почему столько часов</p>
        {rationale ? (
          <p className="text-[12.5px] text-primary leading-relaxed whitespace-pre-line">{rationale}</p>
        ) : (
          <p className="text-[12.5px] text-muted italic">Обоснование не указано</p>
        )}
      </div>

      {hasRationaleDetails(details) ? (
        <RationaleDetails details={details} totalHours={full} />
      ) : (
        <p className="text-[11px] text-muted italic">
          Подробной декомпозиции нет — задача сгенерирована до улучшения обоснований. Перегенерируйте задачи, чтобы получить разбивку по работам.
        </p>
      )}

      {pending && (
        <div className="rounded-md border border-[var(--warning-border)] bg-[var(--warning-bg)] px-2.5 py-2 text-[12px] leading-snug text-warning flex gap-1.5">
          <AlertTriangle className="h-3.5 w-3.5 shrink-0 mt-px" />
          <span>Не входит в итоги{SHOW_FINANCIALS ? " и стоимость" : ""}, пока риск не подтверждён во вкладке «Риски».</span>
        </div>
      )}
      {confirmed && (
        <div className="rounded-md border border-[var(--success-border)] bg-[var(--success-bg)] px-2.5 py-2 text-[12px] leading-snug text-success flex gap-1.5">
          <CheckCircle2 className="h-3.5 w-3.5 shrink-0 mt-px" />
          <span>Работа без норматива, риск подтверждён — входит в итоги.</span>
        </div>
      )}
      {!pending && isAiFallback(info, mode) && (
        <div className="rounded-md border border-[var(--info-border)] bg-[var(--info-bg)] px-2.5 py-2 text-[12px] leading-snug text-info flex gap-1.5">
          <Info className="h-3.5 w-3.5 shrink-0 mt-px" />
          <span>AI-оценки нет — в итогах учтена полная. Перегенерируйте задачи или задайте AI-часы вручную.</span>
        </div>
      )}
    </div>
  );
}

interface EstimateHoursProps {
  info: EstimateInfo;
  mode: EstimateMode;
  /** Часы, которые показывает кнопка; по умолчанию — по режиму. */
  hours?: number | null;
  className?: string;
  /** Подпись для скринридера, например имя задачи. */
  label?: string;
}

/**
 * Часы задачи — кнопка, открывающая «Обоснование оценки». Задача без норматива
 * показана зачёркнутой (не в итогах); AI без aiHours — со звёздочкой (fallback).
 */
export function EstimateHours({ info, mode, hours, className, label }: EstimateHoursProps) {
  const [open, setOpen] = useState(false);
  const [pinned, setPinned] = useState(false);
  const [pos, setPos] = useState<{ top: number; left: number; placement: "bottom" | "top"; maxHeight: number } | null>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const popRef = useRef<HTMLDivElement>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const popId = useId();

  const pending = isPendingNorm(info);
  const fallback = hours === undefined && isAiFallback(info, mode);
  const shown = hours === undefined ? taskHours(info, mode) : hours;

  const clearTimer = () => { if (timer.current) { clearTimeout(timer.current); timer.current = null; } };
  const schedule = (fn: () => void, ms: number) => { clearTimer(); timer.current = setTimeout(fn, ms); };
  useEffect(() => clearTimer, []);

  const close = useCallback((returnFocus = false) => {
    clearTimer();
    setOpen(false);
    setPinned(false);
    if (returnFocus) triggerRef.current?.focus();
  }, []);

  const place = useCallback(() => {
    const el = triggerRef.current;
    if (!el) return;
    const r = el.getBoundingClientRect();
    // Естественная высота окна (без ограничения) — чтобы выбрать сторону.
    const h = popRef.current?.scrollHeight ?? 260;
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    const width = Math.min(POPOVER_WIDTH, vw - 16);
    const left = Math.max(8, Math.min(r.right - width, vw - width - 8));
    const below = r.bottom + GAP;
    const spaceBelow = vh - below - 8;
    const spaceAbove = r.top - GAP - 8;
    // Помещается снизу → снизу; иначе сверху, если там помещается; иначе — где
    // места больше, а высота ограничивается видимой областью (внутри прокрутка).
    const placement: "bottom" | "top" =
      h <= spaceBelow ? "bottom" : h <= spaceAbove ? "top" : spaceBelow >= spaceAbove ? "bottom" : "top";
    const maxHeight = Math.max(160, placement === "bottom" ? spaceBelow : spaceAbove);
    const shown = Math.min(h, maxHeight);
    setPos({ top: placement === "bottom" ? below : r.top - GAP - shown, left, placement, maxHeight });
  }, []);

  useLayoutEffect(() => {
    if (!open) return;
    place();
    // Второй проход — после того как окно отрисовано и известна его высота.
    const raf = requestAnimationFrame(place);
    return () => cancelAnimationFrame(raf);
  }, [open, place]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") { e.stopPropagation(); close(true); }
    };
    const onDown = (e: MouseEvent) => {
      const t = e.target as Node;
      if (triggerRef.current?.contains(t) || popRef.current?.contains(t)) return;
      close();
    };
    window.addEventListener("keydown", onKey, true);
    document.addEventListener("mousedown", onDown);
    window.addEventListener("scroll", place, true);
    window.addEventListener("resize", place);
    return () => {
      window.removeEventListener("keydown", onKey, true);
      document.removeEventListener("mousedown", onDown);
      window.removeEventListener("scroll", place, true);
      window.removeEventListener("resize", place);
    };
  }, [open, close, place]);

  const onEnter = () => { if (!open) schedule(() => setOpen(true), OPEN_DELAY); else clearTimer(); };
  const onLeave = () => { if (!pinned) schedule(() => setOpen(false), CLOSE_DELAY); else clearTimer(); };

  const title = pending
    ? "Нет норматива — не входит в итоги. Показать обоснование"
    : fallback
      ? "AI-оценки нет, показана полная. Показать обоснование"
      : "Показать обоснование оценки";

  return (
    <>
      <button
        ref={triggerRef}
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-controls={open ? popId : undefined}
        aria-label={`${label ? `${label}: ` : ""}${shown === null ? "нет оценки" : `${formatHours(shown)} ч`}. ${title}`}
        title={open ? undefined : title}
        onMouseEnter={onEnter}
        onMouseLeave={onLeave}
        onFocus={(e) => { if (isFocusVisible(e.currentTarget)) { clearTimer(); setOpen(true); } }}
        onBlur={(e) => { if (!pinned && !popRef.current?.contains(e.relatedTarget as Node)) schedule(() => setOpen(false), CLOSE_DELAY); }}
        onClick={(e) => {
          e.stopPropagation();
          if (open && pinned) close();
          else { clearTimer(); setOpen(true); setPinned(true); }
        }}
        className={cn(
          "wbs-est-trigger font-mono cursor-help rounded px-1 -mx-1 focus-ring",
          pending && "wbs-est-pending",
          fallback && "wbs-est-fallback",
          open && "wbs-est-open",
          className,
        )}
      >
        {shown === null ? "—" : `${formatHours(shown)}ч`}
        {fallback && <span aria-hidden className="wbs-est-mark">*</span>}
      </button>
      {open && createPortal(
        <div className="wbs-ui">
          <div
            ref={popRef}
            id={popId}
            role="dialog"
            aria-label="Обоснование оценки"
            onMouseEnter={() => clearTimer()}
            onMouseLeave={onLeave}
            onMouseDown={(e) => e.stopPropagation()}
            onDoubleClick={(e) => e.stopPropagation()}
            className="wbs-est-popover fixed z-[60] rounded-lg border border-[var(--border-color)] bg-[var(--bg-elevated)] text-[var(--text-primary)] p-3 text-left font-sans overflow-y-auto overscroll-contain"
            style={{
              width: Math.min(POPOVER_WIDTH, typeof window === "undefined" ? POPOVER_WIDTH : window.innerWidth - 16),
              top: pos?.top ?? -9999,
              left: pos?.left ?? -9999,
              maxHeight: pos?.maxHeight,
            }}
            data-placement={pos?.placement}
          >
            <EstimateDetails info={info} mode={mode} />
          </div>
        </div>,
        document.body,
      )}
    </>
  );
}
