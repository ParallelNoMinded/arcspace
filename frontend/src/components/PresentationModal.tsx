import { useEffect, useState } from "react";
import { Sparkles, X, ChevronLeft, ChevronRight, FileDown, Loader2, Boxes } from "lucide-react";
import { Slide } from "../types";
import { sanitizeSvg } from "../utils/sanitize";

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
  ensureSvg: (diagramId: string) => void;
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
  ensureSvg,
}: PresentationModalProps) {
  const safeSlides = slides ?? [];
  const current = safeSlides[currentSlideIdx];
  const [exporting, setExporting] = useState<"pptx" | "pdf" | null>(null);
  const [exportMsg, setExportMsg] = useState("");

  useEffect(() => {
    if (!isSlidesOpen) return;
    const slide = safeSlides[currentSlideIdx];
    if (slide?.diagramId && !slide.svg && !slide.svgError) {
      ensureSvg(slide.diagramId);
    }
  }, [isSlidesOpen, currentSlideIdx, safeSlides, ensureSvg]);

  const handleExport = async (kind: "pptx" | "pdf") => {
    if (exporting) return;
    setExporting(kind);
    setExportMsg("Готовим слайды…");
    try {
      const { exportSlidesPptx, exportSlidesPdf } = await import("../services/slideExport");
      if (kind === "pptx") await exportSlidesPptx(safeSlides, setExportMsg);
      else await exportSlidesPdf(safeSlides, setExportMsg);
    } catch (err) {
      console.error(`[PresentationModal] export ${kind} failed`, err);
    } finally {
      setExporting(null);
      setExportMsg("");
    }
  };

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
              <p className="text-[12.5px] text-secondary font-mono tracking-tighter">
                Защита стратегии перед CEO / CPO
              </p>
            </div>
          </div>
          <div className="flex items-center gap-2.5">
            <button
              onClick={() => handleExport("pptx")}
              disabled={!!exporting}
              title="Скачать презентацию PPTX"
              className={`h-8 px-3 rounded-lg border text-[12.5px] font-mono font-bold flex items-center gap-1.5 transition-all cursor-pointer ${
                exporting
                  ? "bg-elevated border-subtle text-muted cursor-not-allowed"
                  : "bg-gradient-to-r from-emerald-500/10 to-teal-500/10 border-emerald-500/30 text-emerald-400 hover:text-emerald-300 hover:border-emerald-500/50"
              }`}
            >
              {exporting === "pptx" ? (
                <Loader2 className="w-3 h-3 animate-spin" />
              ) : (
                <FileDown className="w-3 h-3" />
              )}
              PPTX
            </button>
            <button
              onClick={() => handleExport("pdf")}
              disabled={!!exporting}
              title="Скачать презентацию PDF"
              className={`h-8 px-3 rounded-lg border text-[12.5px] font-mono font-bold flex items-center gap-1.5 transition-all cursor-pointer ${
                exporting
                  ? "bg-elevated border-subtle text-muted cursor-not-allowed"
                  : "bg-gradient-to-r from-cyan-500/10 to-blue-500/10 border-cyan-500/30 text-cyan-400 hover:text-cyan-300 hover:border-cyan-500/50"
              }`}
            >
              {exporting === "pdf" ? (
                <Loader2 className="w-3 h-3 animate-spin" />
              ) : (
                <FileDown className="w-3 h-3" />
              )}
              PDF
            </button>
            <button
              onClick={onClose}
              className="w-8 h-8 rounded-full hover:bg-elevated border border-transparent hover:border-panel flex items-center justify-center text-secondary hover:text-heading transition-all cursor-pointer"
            >
              <X className="w-4.5 h-4.5" />
            </button>
          </div>
        </div>

        <div className="flex-1 grid grid-cols-1 md:grid-cols-4 min-h-[380px]">
          <div className="bg-card border-r border-panel p-4 flex flex-col gap-2">
            <span className="text-[11.25px] uppercase tracking-wider text-muted font-mono block mb-2 font-bold">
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
                {slide.diagramId ? (
                  <Boxes
                    className={`w-4 h-4 shrink-0 ${
                      idx === currentSlideIdx ? "text-cyan-400" : "text-secondary group-hover:text-primary"
                    }`}
                  />
                ) : (
                  <span
                    className={`w-4 h-4 rounded-full text-[11.25px] font-mono flex items-center justify-center shrink-0 ${
                      idx === currentSlideIdx
                        ? "bg-cyan-500/20 text-cyan-300"
                        : "bg-elevated text-muted"
                    }`}
                  >
                    {idx + 1}
                  </span>
                )}
                <span className="truncate flex-1 text-left">{slide.title}</span>
                {slide.diagramId && (
                  <span
                    className={`shrink-0 text-[12.5px] font-bold px-1 py-0.5 rounded border font-mono ${
                      idx === currentSlideIdx
                        ? "bg-cyan-500/20 border-cyan-800/60 text-cyan-300"
                        : "bg-elevated border-panel text-muted"
                    }`}
                  >
                    C4
                  </span>
                )}
              </button>
            ))}
          </div>

          <div className="md:col-span-3 p-8 bg-page flex flex-col justify-between relative overflow-hidden">
            <div className="absolute right-0 top-0 w-64 h-64 bg-cyan-500/5 rounded-full blur-3xl pointer-events-none"></div>

            {current?.svg ? (
              <div className="z-10 flex-1 min-h-0 flex flex-col gap-4">
                <div className="flex items-center gap-2.5">
                  <span className="text-[12.5px] font-mono uppercase bg-cyan-950 text-cyan-400 px-2 py-0.5 rounded border border-cyan-900/30">
                    СЛАЙД {currentSlideIdx + 1} ИЗ {safeSlides.length}
                  </span>
                  <span className="text-[12.5px] font-mono uppercase bg-emerald-950 text-emerald-400 px-2 py-0.5 rounded border border-emerald-900/30">
                    СХЕМА
                  </span>
                  <div className="h-px bg-panel/80 flex-1"></div>
                </div>
                <h2 className="text-xl md:text-2xl font-bold tracking-tight text-heading">
                  {current.title}
                </h2>
                <div
                  className="flex-1 min-h-[260px] bg-white rounded-xl border border-panel overflow-auto p-3 flex items-center justify-center"
                  dangerouslySetInnerHTML={{ __html: sanitizeSvg(current.svg) }}
                />
              </div>
            ) : current?.diagramId ? (
              <div className="z-10 flex-1 flex flex-col items-center justify-center gap-4 min-h-[300px]">
                <div className="flex items-center gap-2.5 self-start">
                  <span className="text-[12.5px] font-mono uppercase bg-cyan-950 text-cyan-400 px-2 py-0.5 rounded border border-cyan-900/30">
                    СЛАЙД {currentSlideIdx + 1} ИЗ {safeSlides.length}
                  </span>
                  <div className="h-px bg-panel/80 flex-1"></div>
                </div>
                <Loader2 className="w-7 h-7 text-cyan-400 animate-spin" />
                <p className="text-xs text-secondary font-mono">
                  {current?.svgError ? "Не удалось отрендерить схему" : "Рендеринг схемы…"}
                </p>
              </div>
            ) : (
              <>
                <div className="z-10 flex flex-col gap-6">
                  <div className="flex items-center gap-2.5">
                    <span className="text-[12.5px] font-mono uppercase bg-cyan-950 text-cyan-400 px-2 py-0.5 rounded border border-cyan-900/30">
                      СЛАЙД {currentSlideIdx + 1} ИЗ {safeSlides.length}
                    </span>
                    <div className="h-px bg-panel/80 flex-1"></div>
                  </div>

                  <h2 className="text-2xl md:text-3xl font-bold tracking-tight text-heading mb-2">
                    {current?.title}
                  </h2>

                  <div className="space-y-4">
                    {current?.points.map((pt, i) => (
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
                    <h5 className="text-[12.5px] text-muted font-mono uppercase">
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
                    <div className="text-[11.25px] text-emerald-400 uppercase">
                      Сроки внедрения
                    </div>
                    <div className="text-sm font-black text-emerald-300 mt-0.5">
                      В {speedMultiplier}x Быстрее
                    </div>
                  </div>
                </div>
              </>
            )}
          </div>
        </div>

        <div className="h-14 bg-panel px-6 border-t border-panel/80 flex items-center justify-between">
          <div className="flex items-center gap-3">
            <span className="text-[12.5px] font-mono text-muted select-none hidden sm:block">
              Используйте слайды для защиты перед инвесторами и менеджментом.
            </span>

            <div className="flex items-center gap-2">
              <button
                onClick={() => handleExport("pptx")}
                disabled={!!exporting}
                className={`h-9 px-3 rounded-lg border text-[13.75px] font-mono font-bold flex items-center gap-1.5 transition-all cursor-pointer ${
                  exporting
                    ? "bg-elevated border-subtle text-muted cursor-not-allowed"
                    : "bg-gradient-to-r from-emerald-500/10 to-teal-500/10 border-emerald-500/30 text-emerald-400 hover:text-emerald-300 hover:border-emerald-500/50"
                }`}
              >
                {exporting === "pptx" ? (
                  <Loader2 className="w-3.5 h-3.5 animate-spin" />
                ) : (
                  <FileDown className="w-3.5 h-3.5" />
                )}
                PPTX
              </button>
              <button
                onClick={() => handleExport("pdf")}
                disabled={!!exporting}
                className={`h-9 px-3 rounded-lg border text-[13.75px] font-mono font-bold flex items-center gap-1.5 transition-all cursor-pointer ${
                  exporting
                    ? "bg-elevated border-subtle text-muted cursor-not-allowed"
                    : "bg-gradient-to-r from-cyan-500/10 to-blue-500/10 border-cyan-500/30 text-cyan-400 hover:text-cyan-300 hover:border-cyan-500/50"
                }`}
              >
                {exporting === "pdf" ? (
                  <Loader2 className="w-3.5 h-3.5 animate-spin" />
                ) : (
                  <FileDown className="w-3.5 h-3.5" />
                )}
                PDF
              </button>
              {exporting && (
                <span className="text-[12.5px] font-mono text-muted max-w-[140px] truncate">
                  {exportMsg}
                </span>
              )}
            </div>
          </div>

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
                currentSlideIdx === safeSlides.length - 1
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
