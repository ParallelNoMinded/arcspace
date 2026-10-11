import { ArrowRight, Sun, Moon } from "lucide-react";
import { DotSwarm } from "./DotSwarm";
import { useTheme } from "../context/ThemeContext";

interface SplashProps {
  onStart: () => void;
}

// Splash — первая страница: шар-рой на весь экран, логотип в нём,
// пульсирующее свечение по диаметру и кнопка «Поехали!» под окружностью.
// Вращения точек по орбитам нет — точки живут роем с отражением от границы.
export function Splash({ onStart }: SplashProps) {
  const { theme, toggleTheme } = useTheme();
  return (
    <div
      className="h-dvh flex flex-col relative overflow-hidden bg-page"
      style={{ backgroundColor: "var(--bg-page)" }}
    >
      <div className="absolute top-4 right-4 z-20">
        <button
          id="toggle_theme_btn"
          onClick={toggleTheme}
          className="w-9 h-9 flex items-center justify-center rounded-lg border transition-all cursor-pointer bg-elevated border-panel text-primary hover:bg-elevated/80"
          title={theme === "dark" ? "Светлая тема" : "Тёмная тема"}
        >
          {theme === "dark" ? <Sun className="w-4 h-4 text-amber-400" /> : <Moon className="w-4 h-4 text-accent" />}
        </button>
      </div>
      <div className="relative flex-1 min-h-0">
        {/* шар: вписан в зону без обрезки сверху/снизу */}
        <div className="absolute inset-0 flex items-center justify-center pointer-events-none">
          <div className="relative h-[min(96vmin,100%)] aspect-square max-w-full">
            <DotSwarm variant="swarm" className="absolute inset-0 w-full h-full" />
            {/* только мягкое свечение — жёстких колец нет */}
            <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[70%] h-[70%] rounded-full pointer-events-none animate-glow-ring" />
          </div>
        </div>

        {/* логотип в шаре */}
        <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 z-10 text-center flex flex-col items-center gap-4 animate-fade-in px-6">
        <div className="w-14 h-14 rounded-2xl bg-transparent border border-cyan-400/50 shadow-[0_0_20px_rgba(6,182,212,0.3)] flex items-center justify-center">
          <span className="text-transparent bg-clip-text bg-gradient-to-r from-cyan-400 to-blue-600 font-black text-2xl tracking-tighter">
            AS
          </span>
        </div>
        <h1 className="text-4xl md:text-5xl font-bold tracking-tight text-heading font-sans">
          ARC<span className="text-cyan-400">SPACE</span>
        </h1>
        <p className="text-secondary text-xs md:text-sm font-mono tracking-wide">
          ПРОСТРАНСТВО СИСТЕМНОГО АРХИТЕКТОРА
        </p>
          <div className="h-px w-24 bg-gradient-to-r from-transparent via-cyan-500/50 to-transparent"></div>
        </div>
      </div>

      <div className="relative z-10 pb-10 flex justify-center">
        <button
          id="splash_start_btn"
          onClick={onStart}
          className="px-7 py-3 rounded-2xl border border-accent/40 bg-accent dark:text-white text-heading text-sm font-semibold tracking-wide shadow-[0_0_30px_rgba(6,182,212,0.25)] hover:shadow-[0_0_40px_rgba(6,182,212,0.4)] hover:opacity-80 transition-all flex items-center gap-2 group cursor-pointer"
        >
          СТАРТ
          <ArrowRight className="w-5 h-5 transition-transform group-hover:translate-x-1" />
        </button>
      </div>
    </div>
  );
}