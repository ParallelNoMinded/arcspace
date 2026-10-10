import { useState } from "react";
import { Sparkles, Sun, Moon, User, Users, KeyRound, Share2, Check } from "lucide-react";
import { NormItem } from "../types";
import { useTheme } from "../context/ThemeContext";
import { useAuth } from "../hooks/useAuth";
import { AccessModal } from "./AccessModal";

interface HeaderProps {
  recognizedNorms: NormItem[];
  onOpenSlides: () => void;
  onGoToLanding: () => void;
  onOpenKeys: () => void;
  projectId?: string;
}

async function copyText(text: string) {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    document.execCommand("copy");
    document.body.removeChild(ta);
  }
}

export function Header({
  recognizedNorms,
  onOpenSlides,
  onGoToLanding,
  onOpenKeys,
  projectId,
}: HeaderProps) {
  const { theme, toggleTheme } = useTheme();
  const { auth, isAdmin } = useAuth();
  const [shared, setShared] = useState(false);
  const [accessOpen, setAccessOpen] = useState(false);

  const shareProject = async () => {
    if (!projectId) return;
    await copyText(`${window.location.origin}/p/${projectId}`);
    setShared(true);
    setTimeout(() => setShared(false), 2000);
  };
  return (
    <header className="h-14 border-b border-panel bg-panel/60 backdrop-blur-md sticky top-0 flex items-center justify-between px-6 z-20">
      <div className="flex items-center gap-4">
        <div
          onClick={onGoToLanding}
          className="w-10 h-10 rounded-lg bg-gradient-to-br from-cyan-400 via-blue-600 to-indigo-800 p-[1px] flex items-center justify-center cursor-pointer hover:scale-105 transition-all"
        >
          <div className="w-full h-full bg-page rounded-lg flex items-center justify-center">
            <span className="text-accent font-bold text-sm tracking-tighter">
              AS
            </span>
          </div>
        </div>
        <div>
          <h1 className="text-sm font-semibold tracking-wider text-heading">
            ARC<span className="text-accent">SPACE</span>
          </h1>
          <p className="text-[11.25px] text-muted font-mono tracking-tighter uppercase sm:block hidden">
            Пространство Архитектора
          </p>
        </div>
      </div>

        <div className="hidden lg:flex items-center gap-8 text-[13.75px] font-mono">
        <div className="flex items-center gap-2">
          <span className="text-muted">Оценка контура:</span>
          <span className="text-primary font-semibold">
            {recognizedNorms.length} нормативов
          </span>
        </div>
      </div>

      <div className="flex items-center gap-2.5">
        {auth && (
          <div
            className="hidden md:flex items-center gap-1.5 h-8 px-2.5 rounded-lg border border-panel bg-elevated"
            title={auth.email}
          >
            <User className="w-3 h-3 text-cyan-400" />
            <span className="text-[11.25px] font-mono text-secondary max-w-[160px] truncate">{auth.email}</span>
            <span className={`text-[10px] font-mono uppercase tracking-wider px-1.5 py-0.5 rounded ${
              auth.role === "admin"
                ? "bg-red-950/50 text-red-400"
                : "bg-cyan-950/50 text-cyan-400"
            }`}>
              {auth.role}
            </span>
          </div>
        )}
        {isAdmin && (
          <button
            id="open_access_btn"
            onClick={() => setAccessOpen(true)}
            title="Управление доступами"
            className="hidden md:flex h-8 px-2.5 items-center gap-1.5 rounded-lg border border-panel bg-elevated text-secondary hover:text-primary hover:border-cyan-500/60 transition-all cursor-pointer"
          >
            <Users className="w-3.5 h-3.5 text-cyan-400" />
            <span className="text-[11.25px] font-mono">Доступы</span>
          </button>
        )}
        {isAdmin && (
          <button
            id="open_keys_btn"
            onClick={onOpenKeys}
            title="Ключи пользователей"
            className="hidden md:flex h-8 px-2.5 items-center gap-1.5 rounded-lg border border-panel bg-elevated text-secondary hover:text-primary hover:border-cyan-500/60 transition-all cursor-pointer"
          >
            <KeyRound className="w-3.5 h-3.5 text-amber-400" />
            <span className="text-[11.25px] font-mono">Ключи</span>
          </button>
        )}

        {projectId && (
          <button
            id="share_project_btn"
            onClick={shareProject}
            title="Скопировать ссылку на проект"
            className="h-8 px-3 text-xs bg-elevated border border-panel text-primary font-medium rounded-lg hover:border-cyan-500/60 transition-all cursor-pointer flex items-center gap-1"
          >
            {shared ? <Check className="w-3.5 h-3.5 text-emerald-400" /> : <Share2 className="w-3.5 h-3.5" />}
            <span>{shared ? "Скопировано" : "Поделиться"}</span>
          </button>
        )}

        <button
          id="open_presentation_btn"
          onClick={onOpenSlides}
          className="h-8 px-3 text-xs bg-accent dark:text-white text-heading font-medium rounded-lg shadow-lg hover:opacity-80 transition-all border border-accent/30 cursor-pointer flex items-center gap-1"
        >
          <Sparkles className="w-3.5 h-3.5" />
          <span>Защита (Слайды)</span>
        </button>

        <button
          id="toggle_theme_btn"
          onClick={toggleTheme}
          className="w-8 h-8 flex-shrink-0 flex items-center justify-center rounded-lg border transition-all cursor-pointer bg-elevated border-panel text-primary hover:bg-elevated/80"
          title={theme === "dark" ? "Светлая тема" : "Тёмная тема"}
        >
          {theme === "dark" ? <Sun className="w-4 h-4 text-amber-400" /> : <Moon className="w-4 h-4 text-accent" />}
        </button>
      </div>
      {accessOpen && <AccessModal onClose={() => setAccessOpen(false)} />}
    </header>
  );
}
