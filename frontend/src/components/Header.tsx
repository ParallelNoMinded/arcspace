import { useEffect, useState } from "react";
import { AccountModal } from "./AccountModal";
import { Sun, Moon, User, Share2, Check } from "lucide-react";
import { useTheme } from "../context/ThemeContext";
import { useAuth } from "../hooks/useAuth";
import { FeedbackButton } from "./FeedbackHost";
import { GuideButton } from "../features/guide/GuideButton";

interface HeaderProps {
  onGoToLanding: () => void;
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
  onGoToLanding,
  projectId,
}: HeaderProps) {
  const { theme, toggleTheme } = useTheme();
  const { auth } = useAuth();
  const [shared, setShared] = useState(false);
  // Личный кабинет: клик по email или событие openAccount() (например, с кнопки Hermes).
  const [accountOpen, setAccountOpen] = useState(false);
  useEffect(() => {
    const open = () => setAccountOpen(true);
    window.addEventListener("arcspace:open-account", open);
    return () => window.removeEventListener("arcspace:open-account", open);
  }, []);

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

      <div className="flex items-center gap-2.5">
        {auth && (
          <button
            type="button"
            onClick={() => setAccountOpen(true)}
            className="hidden md:flex items-center gap-1.5 h-8 px-2.5 rounded-lg border border-panel bg-elevated hover:border-cyan-500/60 cursor-pointer"
            title={`${auth.email} — личный кабинет`}
            aria-label="Личный кабинет"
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
          </button>
        )}
        {accountOpen && <AccountModal email={auth?.email} onClose={() => setAccountOpen(false)} />}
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

        <FeedbackButton />
        <GuideButton />

        <button
          id="toggle_theme_btn"
          onClick={toggleTheme}
          className="w-8 h-8 flex-shrink-0 flex items-center justify-center rounded-lg border transition-all cursor-pointer bg-elevated border-panel text-primary hover:bg-elevated/80"
          title={theme === "dark" ? "Светлая тема" : "Тёмная тема"}
        >
          {theme === "dark" ? <Sun className="w-4 h-4 text-amber-400" /> : <Moon className="w-4 h-4 text-accent" />}
        </button>
      </div>
    </header>
  );
}
