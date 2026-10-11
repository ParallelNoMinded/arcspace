import { Check, RefreshCw, Square } from "lucide-react";
import { useParticleAnimation } from "../hooks/useParticleAnimation";

interface AnalyzerOverlayProps {
  thoughts: string[];
  activeThoughtIdx: number;
  thoughtProgress: number;
  loadingError: string | null;
  onStop?: () => void;
}

export function AnalyzerOverlay({
  thoughts,
  activeThoughtIdx,
  thoughtProgress,
  loadingError,
  onStop,
}: AnalyzerOverlayProps) {
  const p = useParticleAnimation(10, 8);
  const containerSpin = 72 / p.speedMultiplier;
  const containerReverse = 54 / p.speedMultiplier;

  return (
    <div className="flex-1 flex flex-col items-center justify-center px-4 relative overflow-hidden">
      {/* flash overlay */}
      {p.flashVisible && (
        <div className="fixed inset-0 z-50 pointer-events-none animate-flash bg-white" />
      )}

      <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[640px] h-[640px] animate-glow-ring rounded-full pointer-events-none">
        <div className="absolute inset-0 bg-gradient-radial from-cyan-700/15 via-cyan-900/5 to-transparent blur-[160px] rounded-full"></div>
      </div>

      {/* starry phase */}
      {p.phase === "starry" && (
        <div className="absolute inset-0 pointer-events-none">
          {p.stars.map((s) => (
            <div
              key={s.id}
              className="absolute rounded-full animate-twinkle animate-star-drift"
              style={{
                left: `${s.x}%`,
                top: `${s.y}%`,
                width: `${s.size}px`,
                height: `${s.size}px`,
                background: s.color,
                boxShadow: `0 0 ${s.size * 2}px ${s.color}, 0 0 ${s.size * 4}px ${s.color}`,
                "--twinkle-duration": `${s.twinkleDuration}s`,
                animationDelay: `${s.twinkleDelay}s`,
              } as React.CSSProperties}
            />
          ))}
        </div>
      )}

      {/* orbiting phase */}
      {p.phase !== "starry" && (
        <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[400px] h-[400px] pointer-events-none">
          <div
            className="absolute inset-0 animate-spin-forward"
            style={{ animationDuration: `${containerSpin}s` } as React.CSSProperties}
          >
            {Array.from({ length: p.forwardCount }).map((_, i) => {
              const dur = 72 * (1 + (i / p.forwardCount - 0.5) * 0.25) / p.speedMultiplier;
              return (
                <div
                  key={`fw-${i}`}
                  className="absolute top-1/2 left-1/2 w-[3.5px] h-[3.5px] -mt-[1.75px] -ml-[1.75px] animate-orbit-dot"
                  style={{
                    animationDelay: `${(i / p.forwardCount) * 12}s`,
                    animationDuration: `${dur}s`,
                    "--orbit-r": "200px",
                  } as React.CSSProperties}
                >
                  <div className="w-full h-full rounded-full" style={{ background: 'var(--dot-fw)' }}></div>
                </div>
              );
            })}
          </div>
          <div
            className="absolute inset-0 animate-reverse-spin"
            style={{ animationDuration: `${containerReverse}s` } as React.CSSProperties}
          >
            {Array.from({ length: p.reverseCount }).map((_, i) => {
              const dur = 60 * (1 + (i / p.reverseCount - 0.5) * 0.3) / p.speedMultiplier;
              return (
                <div
                  key={`rv-${i}`}
                  className="absolute top-1/2 left-1/2 w-[4.5px] h-[4.5px] -mt-[2.25px] -ml-[2.25px] animate-orbit-dot-reverse"
                  style={{
                    animationDelay: `${(i / p.reverseCount) * 10}s`,
                    animationDuration: `${dur}s`,
                    "--orbit-r": "130px",
                  } as React.CSSProperties}
                >
                  <div className="w-full h-full rounded-full" style={{ background: 'var(--dot-rv)' }}></div>
                </div>
              );
            })}
          </div>
          <svg className="absolute inset-7 w-[calc(100%-56px)] h-[calc(100%-56px)]" viewBox="0 0 100 100" fill="none">
            <circle
              cx="50" cy="50" r="46"
              stroke="url(#analyzerRingGrad)"
              strokeWidth="0.3"
              strokeDasharray="3 6"
              opacity="0.2"
              className="animate-reverse-spin"
              style={{ transformOrigin: "center", animationDuration: `${containerReverse}s` }}
            />
            <defs>
              <linearGradient id="analyzerRingGrad" x1="0" y1="0" x2="1" y2="1">
                <stop offset="0%" stopColor="#06b6d4" stopOpacity="0.5" />
                <stop offset="50%" stopColor="#06b6d4" stopOpacity="0.05" />
                <stop offset="100%" stopColor="#06b6d4" stopOpacity="0.5" />
              </linearGradient>
            </defs>
          </svg>
          <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-10 h-10 rounded-full" style={{ backgroundColor: 'var(--dot-center-bg)', boxShadow: '0 0 24px var(--dot-center-shadow)' }}></div>
        </div>
      )}

      <div className="w-full max-w-4xl text-center z-10 flex flex-col gap-6 px-4">
        <div className="bg-[var(--svg-global-bg)] border border-panel rounded-2xl p-6 text-left flex flex-col gap-4 shadow-2xl font-mono">
          <div className="flex items-center justify-between border-b border-panel/80 pb-3">
            <span className="text-[12.5px] text-muted uppercase tracking-widest">
              Журнал мыслей ИИ:
            </span>
            <span className="text-[12.5px] text-cyan-400 uppercase font-bold animate-pulse">
              Анализ выполняется
            </span>
          </div>

          <div className="flex flex-col gap-4 my-2 text-sm">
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
                      <div className="w-4 h-4 rounded-full border border-panel flex items-center justify-center text-[12.5px]"></div>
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
              {loadingError}
            </div>
          )}
        </div>

        {onStop && (
          <div className="z-10 flex justify-center">
            <button
              onClick={onStop}
              title="Остановить анализ: job отменяется на сервере, проект в базу не пишется"
              className="px-7 py-3 rounded-2xl border-2 border-white/70 bg-black/40 text-white text-sm font-bold tracking-wide hover:bg-black/60 transition-all flex items-center gap-2 cursor-pointer focus:outline-none focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/50"
            >
              <Square className="w-4 h-4 fill-current" />
              Остановить анализ
            </button>
          </div>
        )}
      </div>
    </div>
  );
}
