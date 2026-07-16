import { Sparkles, X, ChevronLeft, ChevronRight } from "lucide-react";
import { Slide } from "../types";

interface PresentationModalProps {
  isSlidesOpen: boolean;
  slides: Slide[];
  currentSlideIdx: number;
  totalTraditional: number;
  totalVibecoding: number;
  savingsPercent: number;
  speedMultiplier: string;
  onClose: () => void;
  onPrevSlide: () => void;
  onNextSlide: () => void;
  onSelectSlide: (idx: number) => void;
}

export function PresentationModal({
  isSlidesOpen,
  slides,
  currentSlideIdx,
  totalTraditional,
  totalVibecoding,
  savingsPercent,
  speedMultiplier,
  onClose,
  onPrevSlide,
  onNextSlide,
  onSelectSlide,
}: PresentationModalProps) {
  const safeSlides = slides ?? [];
  if (!isSlidesOpen) return null;

  return (
    <div
      id="presentation_modal"
      className="fixed inset-0 bg-overlay backdrop-blur-md flex items-center justify-center px-4 py-8 z-55"
    >
      <div className="w-full max-w-4xl bg-page border border-panel rounded-2xl overflow-hidden flex flex-col shadow-2xl relative">
        <div className="h-14 bg-panel/85 border-b border-panel/80 px-6 flex items-center justify-between">
          <div className="flex items-center gap-3">
            <Sparkles className="w-5 h-5 text-cyan-400 animate-pulse" />
            <div>
              <h3 className="text-sm font-semibold text-heading">
                Презентация Архитектурного контура
              </h3>
              <p className="text-[10px] text-secondary font-mono tracking-tighter">
                Защита стратегии перед CEO / CPO
              </p>
            </div>
          </div>
          <button
            onClick={onClose}
            className="w-8 h-8 rounded-full hover:bg-elevated border border-transparent hover:border-panel flex items-center justify-center text-secondary hover:text-heading transition-all cursor-pointer"
          >
            <X className="w-4.5 h-4.5" />
          </button>
        </div>

        <div className="flex-1 grid grid-cols-1 md:grid-cols-4 min-h-[380px]">
          <div className="bg-card border-r border-panel p-4 flex flex-col gap-2">
            <span className="text-[9px] uppercase tracking-wider text-muted font-mono block mb-2 font-bold">
              СЛУЖЕБНЫЕ СЛАЙДЫ:
            </span>

            {safeSlides.map((slide, idx) => (
              <button
                key={idx}
                onClick={() => onSelectSlide(idx)}
                className={`w-full py-2.5 px-3 rounded-lg text-left text-xs transition-all flex items-center gap-2 font-mono group ${
                  idx === currentSlideIdx
                    ? "bg-cyan-950 border border-cyan-800/60 text-cyan-300"
                    : "bg-elevated/40 hover:bg-elevated border border-transparent text-muted hover:text-primary"
                }`}
              >
                <span
                  className={`w-4 h-4 rounded-full text-[9px] font-mono flex items-center justify-center ${
                    idx === currentSlideIdx
                      ? "bg-cyan-500/20 text-cyan-300"
                      : "bg-elevated text-muted"
                  }`}
                >
                  {idx + 1}
                </span>
                <span className="truncate">{slide.title}</span>
              </button>
            ))}
          </div>

          <div className="md:col-span-3 p-8 bg-page flex flex-col justify-between relative overflow-hidden">
            <div className="absolute right-0 top-0 w-64 h-64 bg-cyan-500/5 rounded-full blur-3xl pointer-events-none"></div>

            <div className="z-10 flex flex-col gap-6">
              <div className="flex items-center gap-2.5">
                <span className="text-[10px] font-mono uppercase bg-cyan-950 text-cyan-400 px-2 py-0.5 rounded border border-cyan-900/30">
                  СЛАЙД {currentSlideIdx + 1} ИЗ {safeSlides.length}
                </span>
                <div className="h-px bg-panel/80 flex-1"></div>
              </div>

              <h2 className="text-2xl md:text-3xl font-bold tracking-tight text-heading mb-2">
                {safeSlides[currentSlideIdx]?.title}
              </h2>

              <div className="space-y-4">
                {safeSlides[currentSlideIdx]?.points.map((pt, i) => (
                  <div
                    key={i}
                    className="flex items-start gap-3 text-primary text-sm leading-relaxed"
                  >
                    <Sparkles className="w-5 h-5 text-cyan-400 shrink-0 mt-0.5 animate-pulse" />
                    <span className="select-all">{pt}</span>
                  </div>
                ))}
              </div>
            </div>

            <div className="z-10 bg-panel/60 border border-panel/80 rounded-xl p-4.5 mt-8 flex flex-col sm:flex-row justify-between items-center gap-4">
              <div className="text-left font-sans">
                <h5 className="text-[10px] text-muted font-mono uppercase">
                  РЕЗЮМЕ ОПТИМИЗАЦИИ ДЛЯ СЛАЙДА:
                </h5>
                <p className="text-xs text-primary mt-1 max-w-md">
                  Замена традиционной разработки нормативов (
                  <span className="text-heading font-mono">{totalTraditional}ч</span>
                  ) на Vibe-конфигураторы (
                  <span className="text-cyan-400 font-bold font-mono">
                    {totalVibecoding}ч
                  </span>
                  ) снижает расходы проекта на{" "}
                  <span className="text-emerald-400 font-bold">
                    {savingsPercent}%
                  </span>
                  .
                </p>
              </div>
              <div className="px-4 py-2 bg-gradient-to-r from-emerald-500/10 to-teal-500/10 border border-emerald-500/30 rounded-lg text-center font-mono shrink-0">
                <div className="text-[9px] text-emerald-400 uppercase">
                  Сроки внедрения
                </div>
                <div className="text-sm font-black text-emerald-300 mt-0.5">
                  В {speedMultiplier}x Быстрее
                </div>
              </div>
            </div>
          </div>
        </div>

        <div className="h-14 bg-panel px-6 border-t border-panel/80 flex items-center justify-between">
          <span className="text-[10px] font-mono text-muted select-none">
            Используйте слайды для защиты перед инвесторами и менеджментом.
          </span>

          <div className="flex gap-2.5">
            <button
              onClick={onPrevSlide}
              disabled={currentSlideIdx === 0}
              className={`w-9 h-9 rounded-lg border flex items-center justify-center transition-all cursor-pointer ${
                currentSlideIdx === 0
                  ? "bg-elevated border-subtle text-muted cursor-not-allowed"
                  : "bg-elevated hover:bg-elevated border-panel text-primary hover:text-heading"
              }`}
            >
              <ChevronLeft className="w-5 h-5" />
            </button>

            <button
              onClick={onNextSlide}
              disabled={currentSlideIdx === safeSlides.length - 1}
              className={`w-9 h-9 rounded-lg border flex items-center justify-center transition-all cursor-pointer ${
                currentSlideIdx === slides.length - 1
                  ? "bg-elevated border-subtle text-muted cursor-not-allowed"
                  : "bg-elevated hover:bg-elevated border-panel text-primary hover:text-heading"
              }`}
            >
              <ChevronRight className="w-5 h-5" />
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
