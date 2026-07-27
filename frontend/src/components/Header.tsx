import { Sparkles, Cpu, AlertCircle, Layers, TestTube, Bot, Sun, Moon, FileText } from "lucide-react";
import { NormItem, SectionTab } from "../types";
import { useTheme } from "../context/ThemeContext";

interface HeaderProps {
  recognizedNorms: NormItem[];
  isProductView: boolean;
  activeSection: SectionTab;
  onOpenSlides: () => void;
  onGoToLanding: () => void;
  onSetActiveSection: (tab: SectionTab) => void;
  aiStatus?: {
    hasWorkingProvider: boolean;
    activeProvider?: string;
    loading: boolean;
  };
}

export function Header({
  recognizedNorms,
  activeSection,
  onOpenSlides,
  onGoToLanding,
  onSetActiveSection,
  aiStatus,
}: HeaderProps) {
  const { theme, toggleTheme } = useTheme();
  return (
    <header className="h-14 border-b border-panel bg-panel/60 backdrop-blur-md sticky top-0 flex items-center justify-between px-6 z-20">
      <div className="flex items-center gap-4">
        <div
          onClick={onGoToLanding}
          className="w-8 h-8 rounded-lg bg-gradient-to-br from-cyan-400 via-blue-600 to-indigo-800 p-[1px] flex items-center justify-center cursor-pointer hover:scale-105 transition-all"
        >
          <div className="w-full h-full bg-page rounded-lg flex items-center justify-center">
            <span className="text-accent font-bold text-xs tracking-tighter">
              AS
            </span>
          </div>
        </div>
        <div>
          <h1 className="text-sm font-semibold tracking-wider text-heading">
            ARC<span className="text-accent">SPACE</span>
          </h1>
          <p className="text-[9px] text-muted font-mono tracking-tighter uppercase sm:block hidden">
            Пространство Архитектора
          </p>
        </div>

        {/* Top navigation */}
        <div className="ml-6 flex items-center gap-1">
          <button
            onClick={() => onSetActiveSection("architecture")}
              className={`px-4 py-2 text-xs font-mono rounded flex items-center gap-1.5 transition-colors ${
               activeSection === "architecture"
                 ? "accent-bg text-accent border border-accent/30"
                 : "text-secondary hover:text-primary border border-transparent"
             }`}
           >
             <Layers className="w-3.5 h-3.5" />
             Архитектура
           </button>
           <button
             onClick={() => onSetActiveSection("agents")}
             className={`px-4 py-2 text-xs font-mono rounded flex items-center gap-1.5 transition-colors ${
               activeSection === "agents"
                 ? "bg-purple-950/30 text-purple-300 border border-purple-800/30"
                 : "text-secondary hover:text-primary border border-transparent"
             }`}
           >
             <Bot className="w-3.5 h-3.5" />
             Агенты
           </button>
           <button
             onClick={() => onSetActiveSection("tests")}
             className={`px-4 py-2 text-xs font-mono rounded flex items-center gap-1.5 transition-colors ${
               activeSection === "tests"
                 ? "bg-emerald-950/30 text-emerald-300 border border-emerald-800/30"
                 : "text-secondary hover:text-primary border border-transparent"
             }`}
           >
      <TestTube className="w-3.5 h-3.5" />
            Тесты
          </button>
          <button
            onClick={() => onSetActiveSection("norms")}
            className={`px-4 py-2 text-xs font-mono rounded flex items-center gap-1.5 transition-colors ${
              activeSection === "norms"
                ? "bg-amber-950/30 text-amber-300 border border-amber-800/30"
                : "text-secondary hover:text-primary border border-transparent"
            }`}
          >
            <FileText className="w-3.5 h-3.5" />
            Нормативы
          </button>
        </div>
      </div>

        <div className="hidden lg:flex items-center gap-8 text-[11px] font-mono">
        <div className="flex items-center gap-2">
          <span className="text-muted">Оценка контура:</span>
          <span className="text-primary font-semibold">
            {recognizedNorms.length} нормативов
          </span>
        </div>
        {aiStatus && (
          <div className="flex items-center gap-2 px-2 py-1 rounded border transition-colors"
            style={{
              backgroundColor: aiStatus.hasWorkingProvider ? "rgba(34, 197, 94, 0.1)" : "rgba(239, 68, 68, 0.1)",
              borderColor: aiStatus.hasWorkingProvider ? "rgba(34, 197, 94, 0.3)" : "rgba(239, 68, 68, 0.3)",
              color: aiStatus.hasWorkingProvider ? "#22c55e" : "#ef4444"
            }}>
            {aiStatus.loading ? (
              <>
                <div className="w-3 h-3 border-2 border-cyan-400 border-t-transparent rounded-full animate-spin"></div>
                <span>Проверка ИИ...</span>
              </>
            ) : aiStatus.hasWorkingProvider ? (
              <>
                <Cpu className="w-3 h-3" />
                <span>{aiStatus.activeProvider?.toUpperCase()}</span>
              </>
            ) : (
              <>
                <AlertCircle className="w-3 h-3" />
                <span>ИИ Оффлайн (Фолбэк)</span>
              </>
            )}
          </div>
        )}
      </div>

      <div className="flex items-center gap-2.5">
        <button
          id="toggle_theme_btn"
          onClick={toggleTheme}
          className="px-4 py-2 text-sm rounded-lg border font-medium flex items-center gap-2 transition-all cursor-pointer bg-elevated border-panel text-primary hover:bg-elevated/80"
          title={theme === "dark" ? "Светлая тема" : "Тёмная тема"}
        >
          {theme === "dark" ? <Sun className="w-3.5 h-3.5 text-amber-400" /> : <Moon className="w-3.5 h-3.5 text-accent" />}
          {theme === "dark" ? "Светлая" : "Тёмная"}
        </button>

        <button
          id="open_presentation_btn"
          onClick={onOpenSlides}
          className="px-5 py-2 text-sm bg-accent dark:text-white text-heading font-medium rounded-lg shadow-lg hover:opacity-80 transition-all border border-accent/30 cursor-pointer flex items-center gap-1"
        >
          <Sparkles className="w-3.5 h-3.5" />
          <span>Защита (Слайды)</span>
        </button>
      </div>
    </header>
  );
}
