import { ArrowRight } from "lucide-react";
import { DotSwarm } from "./DotSwarm";

interface SplashProps {
  onStart: () => void;
}

// Splash — первая страница: логотип, рой точек в окружности и кнопка
// «Поехали!» под ней. Вращения по орбитам больше нет — точки живут роем
// с отражением от границы круга.
export function Splash({ onStart }: SplashProps) {
  return (
    <div className="h-dvh flex flex-col items-center justify-center gap-8 px-6 py-10 relative overflow-hidden">
      {/* glow background */}
      <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[580px] h-[580px] rounded-full pointer-events-none">
        <div className="absolute inset-0 bg-gradient-radial from-blue-600/8 via-cyan-900/3 to-transparent blur-[120px] rounded-full"></div>
      </div>

      <div className="z-10 text-center flex flex-col items-center gap-4 animate-fade-in">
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

      <DotSwarm
        variant="swarm"
        className="z-10 w-[min(460px,80vw)] h-[min(460px,80vw)] max-h-[42dvh]"
      />

      <button
        id="splash_start_btn"
        onClick={onStart}
        className="z-10 px-10 py-4 rounded-2xl border border-cyan-400/40 bg-cyan-950/30 text-white text-base font-semibold tracking-wide shadow-[0_0_30px_rgba(6,182,212,0.25)] hover:shadow-[0_0_40px_rgba(6,182,212,0.4)] hover:border-cyan-400/70 hover:bg-cyan-950/50 transition-all flex items-center gap-2 group cursor-pointer"
      >
        Поехали!
        <ArrowRight className="w-5 h-5 transition-transform group-hover:translate-x-1" />
      </button>
    </div>
  );
}
