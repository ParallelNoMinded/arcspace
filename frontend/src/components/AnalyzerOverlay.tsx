import { Check, RefreshCw } from "lucide-react";

interface AnalyzerOverlayProps {
  thoughts: string[];
  activeThoughtIdx: number;
  thoughtProgress: number;
  loadingError: string | null;
}

export function AnalyzerOverlay({
  thoughts,
  activeThoughtIdx,
  thoughtProgress,
  loadingError,
}: AnalyzerOverlayProps) {
  return (
    <div className="flex-1 flex flex-col items-center justify-center px-4 relative">
      <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-80 h-80 bg-cyan-700/10 blur-[80px] rounded-full pointer-events-none"></div>

      <div className="w-full max-w-full text-center z-10 flex flex-col gap-8 px-8">
        <div className="relative flex items-center justify-center h-24">
          <div className="absolute w-16 h-16 border-2 border-cyan-800 border-t-cyan-400 rounded-full animate-spin"></div>
          <div className="absolute w-12 h-12 border border-blue-900 border-b-blue-500 rounded-full animate-reverse-spin"></div>
          <div className="absolute w-4 h-4 rounded-full bg-cyan-400 shadow-[0_0_12px_rgba(6,182,212,0.8)]"></div>
        </div>

        <div className="bg-[var(--svg-global-bg)] border border-panel rounded-2xl p-6 text-left flex flex-col gap-4 shadow-2xl font-mono">
          <div className="flex items-center justify-between border-b border-panel/80 pb-3">
            <span className="text-[10px] text-muted uppercase tracking-widest">
              Core AI Thoughts Logger:
            </span>
            <span className="text-[10px] text-cyan-400 uppercase font-bold animate-pulse">
              Running analysis
            </span>
          </div>

          <div className="flex flex-col gap-4 my-2 text-xs">
            {thoughts.map((thought, idx) => {
              const isPast = idx < activeThoughtIdx;
              const isCurrent = idx === activeThoughtIdx;
              const isFuture = idx > activeThoughtIdx;

              return (
                <div
                  key={idx}
                  className={`flex items-start gap-3 transition-opacity duration-350 ${
                    isPast
                      ? "text-secondary"
                      : isCurrent
                        ? "text-cyan-300 font-bold"
                        : "text-muted"
                  }`}
                >
                  <div className="mt-1">
                    {isPast && <Check className="w-4 h-4 text-green-500" />}
                    {isCurrent && (
                      <RefreshCw className="w-4 h-4 text-cyan-400 animate-spin" />
                    )}
                    {isFuture && (
                      <div className="w-4 h-4 rounded-full border border-panel flex items-center justify-center text-[8px]"></div>
                    )}
                  </div>
                  <div className="flex-1">
                    <span>{thought}</span>
                    {isCurrent && (
                      <div className="w-full bg-elevated h-1 rounded-full overflow-hidden mt-2 border border-panel">
                        <div
                          className="bg-gradient-to-r from-cyan-500 to-blue-500 h-full transition-all duration-300"
                          style={{ width: `${thoughtProgress}%` }}
                        ></div>
                      </div>
                    )}
                  </div>
                </div>
              );
            })}
          </div>

          {loadingError && (
            <div className="mt-2 text-xs text-red-400 bg-red-950/20 border border-red-900/50 p-2 rounded-lg">
              {loadingError} (Используем локальный рендер-компилятор...)
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
