import React from "react";
import { ArrowRight } from "lucide-react";
import { useParticleAnimation } from "../hooks/useParticleAnimation";

interface SplashProps {
  onStart: () => void;
}

// Splash — первая страница: вся анимация, логотип и кнопка «Поехали!».
// Анимация (кольца, звёзды, орбиты) перенесена из Landing 1-в-1.
export function Splash({ onStart }: SplashProps) {
  const p = useParticleAnimation(8, 6);
  const containerSpin = 72 / p.speedMultiplier;
  const containerReverse = 54 / p.speedMultiplier;

  return (
    <div className="h-dvh flex flex-col items-center justify-center px-6 relative overflow-hidden">
      {/* pulse rings — волнообразная пульсация */}
      {p.rings.map((ring) => (
        <div
          key={ring.id}
          className="fixed top-1/2 left-1/2 w-[260px] h-[260px] rounded-full border-[2px] pointer-events-none z-50"
          style={{
            animation: `ring-wave ${ring.duration}ms ease-out forwards`,
            animationDelay: `${ring.delay}ms`,
            opacity: 0,
            borderColor: 'rgba(6, 182, 212, 0.6)',
            boxShadow: '0 0 20px rgba(6, 182, 212, 0.3), 0 0 40px rgba(59, 130, 246, 0.15), inset 0 0 20px rgba(6, 182, 212, 0.1)',
          }}
        />
      ))}

      {/* glow background */}
      <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[580px] h-[580px] animate-glow-ring rounded-full pointer-events-none">
        <div className="absolute inset-0 bg-gradient-radial from-blue-600/8 via-cyan-900/3 to-transparent blur-[120px] rounded-full"></div>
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
        <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[520px] h-[520px] pointer-events-none">
          <div
            className="absolute inset-0 animate-spin-forward"
            style={{ animationDuration: `${containerSpin}s` } as React.CSSProperties}
          >
            {Array.from({ length: p.forwardCount }).map((_, i) => {
              const dur = 72 * (1 + (i / p.forwardCount - 0.5) * 0.25) / p.speedMultiplier;
              return (
                <div
                  key={`fw-${i}`}
                  className="absolute top-1/2 left-1/2 w-[3px] h-[3px] -mt-[1.5px] -ml-[1.5px] animate-orbit-dot"
                  style={{
                    animationDelay: `${(i / p.forwardCount) * 12}s`,
                    animationDuration: `${dur}s`,
                    "--orbit-r": "260px",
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
                  className="absolute top-1/2 left-1/2 w-[4px] h-[4px] -mt-[2px] -ml-[2px] animate-orbit-dot-reverse"
                  style={{
                    animationDelay: `${(i / p.reverseCount) * 10}s`,
                    animationDuration: `${dur}s`,
                    "--orbit-r": "170px",
                  } as React.CSSProperties}
                >
                  <div className="w-full h-full rounded-full" style={{ background: 'var(--dot-rv)' }}></div>
                </div>
              );
            })}
          </div>
          {/* third inner circle — clockwise (противоход к reverse) */}
          <div
            className="absolute inset-0 animate-spin-forward"
            style={{ animationDuration: `${containerReverse * 0.55}s` } as React.CSSProperties}
          >
            {Array.from({ length: p.innerCount }).map((_, i) => {
              const dur = 35 * (1 + (i / p.innerCount - 0.5) * 0.2) / p.speedMultiplier;
              return (
                <div
                  key={`in-${i}`}
                  className="absolute top-1/2 left-1/2 w-[2px] h-[2px] -mt-[1px] -ml-[1px] animate-orbit-dot"
                  style={{
                    animationDelay: `${(i / p.innerCount) * 7}s`,
                    animationDuration: `${dur}s`,
                    "--orbit-r": "90px",
                  } as React.CSSProperties}
                >
                  <div className="w-full h-full rounded-full" style={{ background: 'var(--dot-in)' }}></div>
                </div>
              );
            })}
          </div>
          <svg className="absolute inset-8 w-[calc(100%-64px)] h-[calc(100%-64px)]" viewBox="0 0 100 100" fill="none">
            <circle
              cx="50" cy="50" r="46"
              stroke="url(#ringGrad)"
              strokeWidth="0.4"
              strokeDasharray="8 8"
              opacity="0.25"
              className="animate-reverse-spin"
              style={{ transformOrigin: "center", animationDuration: `${containerReverse}s` }}
            />
            <circle
              cx="50" cy="50" r="46"
              stroke="url(#ringGrad)"
              strokeWidth="0.15"
              opacity="0.12"
            />
            <defs>
              <linearGradient id="ringGrad" x1="0" y1="0" x2="1" y2="1">
                <stop offset="0%" stopColor="#06b6d4" stopOpacity="0.6" />
                <stop offset="50%" stopColor="#06b6d4" stopOpacity="0.1" />
                <stop offset="100%" stopColor="#06b6d4" stopOpacity="0.6" />
              </linearGradient>
            </defs>
          </svg>
        </div>
      )}

      <div className="z-10 text-center flex flex-col items-center gap-5 animate-fade-in">
        <div className="w-16 h-16 rounded-2xl bg-gradient-to-br from-cyan-400 via-blue-600 to-indigo-800 p-[1px] shadow-[0_0_20px_rgba(6,182,212,0.3)]">
          <div className="w-full h-full bg-page rounded-2xl flex items-center justify-center">
            <span className="text-transparent bg-clip-text bg-gradient-to-r from-cyan-400 to-blue-600 font-black text-3xl tracking-tighter">
              AS
            </span>
          </div>
        </div>
        <h1 className="text-5xl md:text-6xl font-bold tracking-tight text-heading font-sans">
          ARC<span className="text-cyan-400">SPACE</span>
        </h1>
        <p className="text-secondary text-sm md:text-base font-mono tracking-wide">
          ПРОСТРАНСТВО СИСТЕМНОГО АРХИТЕКТОРА
        </p>
        <div className="h-px w-24 bg-gradient-to-r from-transparent via-cyan-500/50 to-transparent"></div>

        <button
          id="splash_start_btn"
          onClick={onStart}
          className="mt-8 px-10 py-4 rounded-2xl border border-cyan-400/40 bg-cyan-950/30 text-white text-base font-semibold tracking-wide shadow-[0_0_30px_rgba(6,182,212,0.25)] hover:shadow-[0_0_40px_rgba(6,182,212,0.4)] hover:border-cyan-400/70 hover:bg-cyan-950/50 transition-all flex items-center gap-2 group cursor-pointer"
        >
          Поехали!
          <ArrowRight className="w-5 h-5 transition-transform group-hover:translate-x-1" />
        </button>
      </div>
    </div>
  );
}
