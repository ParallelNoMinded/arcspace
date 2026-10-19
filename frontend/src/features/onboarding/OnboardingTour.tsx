import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { ArrowLeft, ArrowRight, Check, GraduationCap, Loader2, X } from "lucide-react";
import type { TourStep } from "./tours";

// Тур обучения (ADR-049): всплывающие окна по шагам, элемент шага
// подсвечивается. forced — первый проход: закрыть или пропустить нельзя,
// только «Назад» / «Далее» / «Завершить».

interface Props {
  steps: TourStep[];
  /** Подпись над заголовком: «Обучение» (первый вход) или «Раздел». */
  label?: string;
  forced: boolean;
  /** Последний шаг: отметить прохождение (forced) — ошибка показывается в окне. */
  onFinish: () => Promise<void> | void;
  onClose: () => void;
}

interface Rect { top: number; left: number; width: number; height: number }

const PAD = 6;
const CARD_W = 400;
const GAP = 14;

function findTarget(selector?: string): Rect | null {
  if (!selector) return null;
  const el = document.querySelector(selector);
  if (!el) return null;
  const r = el.getBoundingClientRect();
  if (r.width === 0 && r.height === 0) return null;
  return { top: r.top - PAD, left: r.left - PAD, width: r.width + PAD * 2, height: r.height + PAD * 2 };
}

/** Окно под элементом, если помещается, иначе над ним; по горизонтали — в пределах экрана. */
function cardPosition(rect: Rect | null, cardH: number): React.CSSProperties {
  if (!rect) return { top: "50%", left: "50%", transform: "translate(-50%, -50%)" };
  const vw = window.innerWidth;
  const vh = window.innerHeight;
  const w = Math.min(CARD_W, vw - 32);
  const left = Math.max(16, Math.min(rect.left + rect.width / 2 - w / 2, vw - w - 16));
  const below = rect.top + rect.height + GAP;
  const top = below + cardH <= vh - 16 ? below : Math.max(16, rect.top - GAP - cardH);
  return { top, left, width: w };
}

export function OnboardingTour({ steps, label = "Обучение", forced, onFinish, onClose }: Props) {
  const [idx, setIdx] = useState(0);
  const [rect, setRect] = useState<Rect | null>(null);
  const [cardH, setCardH] = useState(240);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const cardRef = useRef<HTMLDivElement>(null);
  const step = steps[idx];
  const last = idx === steps.length - 1;

  // Элемент мог ещё не отрисоваться или сдвинуться — переискиваем.
  const measure = useCallback(() => {
    const r = findTarget(step.target);
    setRect((prev) =>
      prev && r && prev.top === r.top && prev.left === r.left && prev.width === r.width && prev.height === r.height ? prev : r,
    );
  }, [step.target]);

  useEffect(() => {
    measure();
    if (step.target) document.querySelector(step.target)?.scrollIntoView?.({ block: "nearest" });
    const t = window.setInterval(measure, 400);
    window.addEventListener("resize", measure);
    window.addEventListener("scroll", measure, true);
    return () => {
      window.clearInterval(t);
      window.removeEventListener("resize", measure);
      window.removeEventListener("scroll", measure, true);
    };
  }, [measure, step.target]);

  useLayoutEffect(() => {
    if (cardRef.current) setCardH(cardRef.current.offsetHeight);
  }, [idx, error, rect]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !forced) onClose();
      if (e.key === "ArrowRight" && !last) setIdx((i) => i + 1);
      if (e.key === "ArrowLeft") setIdx((i) => Math.max(0, i - 1));
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [forced, last, onClose]);

  const finish = async () => {
    setSaving(true);
    setError(null);
    try {
      await onFinish();
    } catch (e) {
      setError(`Не удалось сохранить прохождение: ${e instanceof Error ? e.message : e}`);
    } finally {
      setSaving(false);
    }
  };

  return createPortal(
    <div className="fixed inset-0 z-[60]" data-feedback-ignore data-testid="onboarding-tour">
      {/* Затемнение с вырезом под элемент шага; клики под туром не проходят. */}
      {rect ? (
        <div
          aria-hidden
          className="absolute rounded-lg ring-2 ring-cyan-400 transition-all duration-200 pointer-events-none"
          style={{ ...rect, boxShadow: "0 0 0 9999px rgba(2, 6, 23, 0.62)", outline: "2px solid #22d3ee", outlineOffset: 0 }}
        />
      ) : (
        <div aria-hidden className="absolute inset-0" style={{ background: "rgba(2, 6, 23, 0.62)" }} />
      )}
      <div className="absolute inset-0" />

      <div
        ref={cardRef}
        role="dialog"
        aria-modal="true"
        aria-label={`${label}: ${step.title}`}
        className="absolute bg-panel border border-cyan-500/40 rounded-xl shadow-2xl p-5 flex flex-col gap-3"
        style={{ width: Math.min(CARD_W, window.innerWidth - 32), ...cardPosition(rect, cardH) }}
      >
        <div className="flex items-start gap-2">
          <GraduationCap className="w-5 h-5 text-cyan-400 shrink-0 mt-0.5" />
          <div className="flex-1 min-w-0">
            <div className="text-[11px] font-mono uppercase tracking-wider text-muted">
              {label}{steps.length > 1 && <> · шаг {idx + 1} из {steps.length}</>}
            </div>
            <h2 className="text-base font-semibold text-heading">{step.title}</h2>
          </div>
          {!forced && (
            <button type="button" onClick={onClose} aria-label="Закрыть обучение" className="p-1 rounded hover:bg-elevated cursor-pointer">
              <X className="w-4 h-4 text-secondary" />
            </button>
          )}
        </div>
        {step.body.map((p, i) => <p key={i} className="text-[13.5px] leading-relaxed text-secondary">{p}</p>)}

        {steps.length > 1 && <div className="flex items-center gap-1" aria-hidden>
          {steps.map((s, i) => (
            <span key={s.id} className={`h-1.5 rounded-full transition-all ${i === idx ? "w-5 bg-cyan-400" : i < idx ? "w-1.5 bg-cyan-700" : "w-1.5 bg-[var(--border-color)]"}`} />
          ))}
        </div>}

        {error && <p role="alert" className="text-xs text-red-400">{error}</p>}

        <div className="flex items-center gap-2">
          {forced && idx === 0 && <span className="text-[11.5px] text-muted">{label === "Обучение" ? "Обязательно при первом входе" : "Один раз при первом заходе"}</span>}
          <div className="ml-auto flex gap-2">
            {idx > 0 && (
              <button type="button" onClick={() => setIdx(idx - 1)} disabled={saving}
                className="h-8 px-3 text-xs rounded-lg border border-panel bg-elevated text-secondary cursor-pointer flex items-center gap-1 disabled:opacity-50">
                <ArrowLeft className="w-3.5 h-3.5" /> Назад
              </button>
            )}
            {last ? (
              <button type="button" onClick={finish} disabled={saving} autoFocus
                className="h-8 px-4 text-xs rounded-lg bg-cyan-600 hover:bg-cyan-500 text-white cursor-pointer flex items-center gap-1.5 disabled:opacity-60">
                {saving ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Check className="w-3.5 h-3.5" />}
                {error ? "Повторить" : label === "Обучение" ? "Завершить обучение" : "Понятно"}
              </button>
            ) : (
              <button type="button" onClick={() => setIdx(idx + 1)} autoFocus
                className="h-8 px-4 text-xs rounded-lg bg-cyan-600 hover:bg-cyan-500 text-white cursor-pointer flex items-center gap-1">
                Далее <ArrowRight className="w-3.5 h-3.5" />
              </button>
            )}
          </div>
        </div>
      </div>
    </div>,
    document.body,
  );
}
