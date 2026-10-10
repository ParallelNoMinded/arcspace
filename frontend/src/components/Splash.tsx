import { ArrowRight } from "lucide-react";
import { DotSwarm } from "./DotSwarm";

interface SplashProps {
  onStart: () => void;
}

// Splash — первая страница: шар-рой на весь экран, логотип в нём,
// пульсирующее свечение по диаметру и кнопка «Поехали!» под окружностью.
// Вращения точек по орбитам нет — точки живут роем с отражением от границы.
export function Splash({ onStart }: SplashProps) {
  return (
    <div
      className="h-dvh flex flex-col relative overflow-hidden bg-page"
      style={{ backgroundColor: "var(--bg-page)" }}
    >
      <div className="relative flex-1 min-h-0">
        {/* шар на весь экран */}
        <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[min(82vmin,100%)] h-[min(82vmin,100%)]">
          <DotSwarm variant="swarm" className="absolute inset-0 w-full h-full" />
          {/* пульсирующее свечение по диаметру шара */}
          <div className="absolute top-1/2 left-1/2 w-full h-full rounded-full border border-cyan-400/30 animate-sphere-pulse pointer-events-none" />
          <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[70%] h-[70%] rounded-full pointer-events-none animate-glow-ring" />
        </div>

        {/* логотип в шаре */}
        <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 z-10 text-center flex flex-col items-center gap-4 animate-fade-in px-6">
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
        </div>
      </div>

      <div className="relative z-10 pb-10 flex justify-center">
        <button
          id="splash_start_btn"
          onClick={onStart}
          className="px-10 py-4 rounded-2xl border border-cyan-400/40 bg-cyan-950/30 text-white text-base font-semibold tracking-wide shadow-[0_0_30px_rgba(6,182,212,0.25)] hover:shadow-[0_0_40px_rgba(6,182,212,0.4)] hover:border-cyan-400/70 hover:bg-cyan-950/50 transition-all flex items-center gap-2 group cursor-pointer"
        >
          Поехали!
          <ArrowRight className="w-5 h-5 transition-transform group-hover:translate-x-1" />
        </button>
      </div>
    </div>
  );
}
