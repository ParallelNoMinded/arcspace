import type { CSSProperties } from "react";
import { useParticleAnimation } from "../hooks/useParticleAnimation";

// Фон окон выбора модели: пульсирующий шар, орбиты точек и волны.
// Только декор — pointer-events: none, контент лежит поверх (z-10).
export function OrbitBackdrop() {
  const p = useParticleAnimation(6, 4, 6);
  const containerSpin = 72 / p.speedMultiplier;
  const containerReverse = 54 / p.speedMultiplier;
  return (
    <>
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
      <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[580px] h-[580px] animate-glow-ring rounded-full pointer-events-none">
        <div className="absolute inset-0 bg-gradient-radial from-blue-600/8 via-cyan-900/3 to-transparent blur-[120px] rounded-full"></div>
      </div>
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
              } as CSSProperties}
            />
          ))}
        </div>
      )}
      {p.phase !== "starry" && (
        <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[520px] h-[520px] pointer-events-none">
          <div className="absolute inset-0 animate-spin-forward" style={{ animationDuration: `${containerSpin}s` } as CSSProperties}>
            {Array.from({ length: p.forwardCount }).map((_, i) => {
              const dur = 72 * (1 + (i / p.forwardCount - 0.5) * 0.25) / p.speedMultiplier;
              return (
                <div key={`fw-${i}`} className="absolute top-1/2 left-1/2 w-[3px] h-[3px] -mt-[1.5px] -ml-[1.5px] animate-orbit-dot"
                  style={{ animationDelay: `${(i / p.forwardCount) * 12}s`, animationDuration: `${dur}s`, "--orbit-r": "260px" } as CSSProperties}>
                  <div className="w-full h-full rounded-full" style={{ background: 'var(--dot-fw)' }}></div>
                </div>
              );
            })}
          </div>
          <div className="absolute inset-0 animate-reverse-spin" style={{ animationDuration: `${containerReverse}s` } as CSSProperties}>
            {Array.from({ length: p.reverseCount }).map((_, i) => {
              const dur = 60 * (1 + (i / p.reverseCount - 0.5) * 0.3) / p.speedMultiplier;
              return (
                <div key={`rv-${i}`} className="absolute top-1/2 left-1/2 w-[4px] h-[4px] -mt-[2px] -ml-[2px] animate-orbit-dot-reverse"
                  style={{ animationDelay: `${(i / p.reverseCount) * 10}s`, animationDuration: `${dur}s`, "--orbit-r": "170px" } as CSSProperties}>
                  <div className="w-full h-full rounded-full" style={{ background: 'var(--dot-rv)' }}></div>
                </div>
              );
            })}
          </div>
          <div className="absolute inset-0 animate-spin-forward" style={{ animationDuration: `${containerReverse * 0.55}s` } as CSSProperties}>
            {Array.from({ length: p.innerCount }).map((_, i) => {
              const dur = 35 * (1 + (i / p.innerCount - 0.5) * 0.2) / p.speedMultiplier;
              return (
                <div key={`in-${i}`} className="absolute top-1/2 left-1/2 w-[2px] h-[2px] -mt-[1px] -ml-[1px] animate-orbit-dot"
                  style={{ animationDelay: `${(i / p.innerCount) * 7}s`, animationDuration: `${dur}s`, "--orbit-r": "90px" } as CSSProperties}>
                  <div className="w-full h-full rounded-full" style={{ background: 'var(--dot-in)' }}></div>
                </div>
              );
            })}
          </div>
          <svg className="absolute inset-8 w-[calc(100%-64px)] h-[calc(100%-64px)]" viewBox="0 0 100 100" fill="none">
            <circle cx="50" cy="50" r="46" stroke="url(#ringGrad2)" strokeWidth="0.4" strokeDasharray="8 8" opacity="0.25"
              className="animate-reverse-spin" style={{ transformOrigin: "center", animationDuration: `${containerReverse}s` }} />
            <circle cx="50" cy="50" r="46" stroke="url(#ringGrad2)" strokeWidth="0.15" opacity="0.12" />
            <defs>
              <linearGradient id="ringGrad2" x1="0" y1="0" x2="1" y2="1">
                <stop offset="0%" stopColor="#06b6d4" stopOpacity="0.6" />
                <stop offset="50%" stopColor="#06b6d4" stopOpacity="0.1" />
                <stop offset="100%" stopColor="#06b6d4" stopOpacity="0.6" />
              </linearGradient>
            </defs>
          </svg>
        </div>
      )}
    </>
  );
}
