import React, { useState, useRef } from "react";
import { FileCode, ArrowRight, Bot, Upload, FileText, FolderKanban, Sun, Moon, BookOpen } from "lucide-react";
import { SirinPicker, type SirinPick } from "./SirinPicker";
import type { PrdSource } from "../domain/prd";
import { useParticleAnimation } from "../hooks/useParticleAnimation";
import { useTheme } from "../context/ThemeContext";

interface LandingProps {
  requirementsInput: string;
  onRequirementsChange: (value: string) => void;
  onAnalyze: (text: string) => void;
  /** Имя загруженного файла PRD (null — текст введён вручную или файл убран). */
  onFileNameChange?: (name: string | null) => void;
  /** PRD выбран из Сирин (документ и ревизия) или источник сброшен (null). */
  onPrdSourceChange?: (source: PrdSource | null) => void;
  onOpenAgent: () => void;
  projectName?: string;
  onProjectNameChange?: (v: string) => void;
  onOpenProjects?: () => void;
  architectName?: string;
  onArchitectNameChange?: (v: string) => void;
}

export function Landing({
  requirementsInput,
  onRequirementsChange,
  onAnalyze,
  onFileNameChange,
  onPrdSourceChange,
  onOpenAgent,
  projectName = "",
  onProjectNameChange,
  onOpenProjects,
  architectName = "",
  onArchitectNameChange,
}: LandingProps) {
  const [dragActive, setDragActive] = useState(false);
  const [fileName, setFileName] = useState<string | null>(null);
  const [sirinOpen, setSirinOpen] = useState(false);
  const MAX_REQ_LENGTH = 100000;
  const isOverLimit = requirementsInput.length > MAX_REQ_LENGTH;
  const fileInputRef = useRef<HTMLInputElement>(null);
  const { theme, toggleTheme } = useTheme();
  const p = useParticleAnimation(8, 6);

  const readFile = (file: File) => {
    setFileName(file.name);
    onFileNameChange?.(file.name);
    onPrdSourceChange?.(null);
    const reader = new FileReader();
    reader.onload = (event) => {
      const text = event.target?.result as string;
      onRequirementsChange(text);
    };
    reader.readAsText(file);
  };

  // PRD из Сирин: текст в поле, источник с ревизией — в анализ, название проекта — если пусто.
  const pickSirin = (p: SirinPick) => {
    setFileName(`Сирин: ${p.source.title ?? p.projectTitle}${p.source.revision ? ` · ревизия ${p.source.revision}` : ""}`);
    onFileNameChange?.(null);
    onPrdSourceChange?.(p.source);
    onRequirementsChange(p.text);
    if (!projectName.trim() && p.projectTitle) onProjectNameChange?.(p.projectTitle);
  };

  const handleDrag = (e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    if (e.type === "dragenter" || e.type === "dragover") {
      setDragActive(true);
    } else if (e.type === "dragleave") {
      setDragActive(false);
    }
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setDragActive(false);
    if (e.dataTransfer.files && e.dataTransfer.files[0]) {
      readFile(e.dataTransfer.files[0]);
    }
  };

  const handleFileSelect = (e: React.ChangeEvent<HTMLInputElement>) => {
    if (e.target.files && e.target.files[0]) {
      readFile(e.target.files[0]);
    }
  };

  const handleAnalyze = () => {
    if (isOverLimit) return;
    onAnalyze(requirementsInput);
  };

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

      <div className="w-full max-w-4xl z-10 text-center flex flex-col items-center gap-5 px-4">
        <div className="flex flex-col items-center gap-2 animate-fade-in">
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

        <div
          id="requirements_dropzone"
          className={`w-full bg-card/80 border-2 rounded-xl p-6 transition-all duration-300 ${
            dragActive
              ? "border-cyan-400 bg-cyan-950/20 shadow-[0_0_30px_rgba(6,182,212,0.15)] scale-[1.01]"
              : "border-panel hover:border-cyan-500/60 hover:shadow-[0_0_20px_rgba(6,182,212,0.1)]"
          }`}
          onDragEnter={handleDrag}
          onDragOver={handleDrag}
          onDragLeave={handleDrag}
          onDrop={handleDrop}
        >
          <div className="flex flex-col gap-4">
            <div className="flex items-center justify-between text-left">
              <div className="flex items-center gap-2">
                <FileCode className="text-cyan-400 w-5 h-5 animate-pulse" />
                <h3 className="text-heading text-base font-semibold">
                  Загрузите PRD
                </h3>
              </div>
              <div className="flex items-center gap-2">
                <button
                  onClick={onOpenAgent}
                  className="hidden sm:flex items-center gap-1.5 px-3 py-2 bg-elevated border-2 border-panel rounded text-xs text-primary font-mono hover:bg-elevated/80 hover:border-accent transition-colors cursor-pointer"
                >
                  <Bot className="w-4 h-4" /> AI Agent
                </button>
                <button
                  onClick={onOpenProjects}
                  className="hidden sm:flex items-center gap-1.5 px-3 py-2 bg-elevated border-2 border-panel rounded text-xs text-primary font-mono hover:bg-elevated/80 hover:border-accent transition-colors cursor-pointer"
                >
                  <FolderKanban className="w-4 h-4" /> Сохранённые проекты
                </button>
                <button
                  onClick={toggleTheme}
                  className="px-3 py-2 bg-elevated border-2 border-panel rounded text-xs text-primary font-mono hover:bg-elevated/80 hover:border-accent transition-colors cursor-pointer flex items-center gap-1.5"
                >
                  {theme === "dark" ? <Sun className="w-4 h-4 text-amber-400" /> : <Moon className="w-4 h-4 text-accent" />}
                </button>
              </div>
            </div>

            <SirinPicker open={sirinOpen} onClose={() => setSirinOpen(false)} onPick={pickSirin} />

            <input
              ref={fileInputRef}
              type="file"
              accept=".md,.txt,.mdoc"
              onChange={handleFileSelect}
              className="hidden"
            />

            {fileName ? (
              <div className="flex items-center gap-2 px-3 py-2 bg-cyan-950/20 border border-cyan-800/30 rounded-lg">
                <FileText className="w-4 h-4 text-cyan-400" />
                <span className="text-xs font-mono text-cyan-300 flex-1 truncate">{fileName}</span>
                <button onClick={() => { setFileName(null); onFileNameChange?.(null); onPrdSourceChange?.(null); onRequirementsChange(""); }} className="text-[12.5px] text-muted hover:text-primary font-mono" aria-label="Убрать PRD">×</button>
              </div>
            ) : (
              <div className="flex items-center gap-2">
                <button onClick={() => fileInputRef.current?.click()} className="px-3 py-2 text-[12.5px] font-mono rounded-lg bg-elevated border-2 border-panel hover:border-cyan-500/60 text-primary hover:text-primary transition-colors flex items-center gap-1.5 cursor-pointer">
                  <Upload className="w-3.5 h-3.5" /> Выбрать .md файл
                </button>
                <button onClick={() => setSirinOpen(true)} className="px-3 py-2 text-[12.5px] font-mono rounded-lg bg-elevated border-2 border-panel hover:border-cyan-500/60 text-primary hover:text-primary transition-colors flex items-center gap-1.5 cursor-pointer" title="Выбрать PRD из Сирин (SalesWiki)">
                  <BookOpen className="w-3.5 h-3.5" /> Из Сирин
                </button>
                <span className="text-[12.5px] font-mono text-primary">или вставьте текст ниже</span>
              </div>
            )}

            <textarea
              id="requirements_textarea"
              value={requirementsInput}
              onChange={(e) => onRequirementsChange(e.target.value)}
              placeholder={fileName ? "PRD загружен, можно отредактировать..." : "Вставьте PRD (markdown) или опишите требования... Например: '# Presale: CRM для риелторов'"}
              className={`w-full h-28 bg-input border-2 rounded-xl p-3 text-sm text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500 focus:ring-1 focus:ring-cyan-500/20 resize-none transition-all font-mono ${
                isOverLimit ? "border-red-500" : "border-panel/80"
              }`}
            />

            <div className="flex items-center justify-between gap-2">
              <span className={`text-[12.5px] font-mono ${isOverLimit ? "text-red-400" : "text-muted"}`}>
                {requirementsInput.length.toLocaleString()} / {MAX_REQ_LENGTH.toLocaleString()} симв.
                {isOverLimit && " — превышение лимита"}
              </span>
            </div>

            <div className="flex items-center gap-3">
              {onProjectNameChange && (
                <input
                  type="text"
                  value={projectName}
                  onChange={(e) => onProjectNameChange(e.target.value)}
                  placeholder="Название проекта"
                  maxLength={60}
                  className="w-44 bg-input border-2 border-panel/80 rounded-lg px-3 py-2.5 text-xs text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500 font-mono"
                  title="Название проекта для сохранения"
                />
              )}
              {onArchitectNameChange && (
                <input
                  type="text"
                  value={architectName}
                  onChange={(e) => onArchitectNameChange(e.target.value)}
                  placeholder="Имя архитектора"
                  maxLength={60}
                  className="w-44 bg-input border-2 border-panel/80 rounded-lg px-3 py-2.5 text-xs text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500 font-mono"
                  title="Имя архитектора"
                />
              )}
              <button
                id="submit_requirements_btn"
                onClick={handleAnalyze}
                disabled={isOverLimit}
                className={`ml-auto px-5 py-2.5 rounded-lg text-xs font-bold tracking-wider uppercase shadow-lg transition-all flex items-center justify-center gap-1.5 group border whitespace-nowrap ${
                  isOverLimit
                    ? "bg-red-900/30 text-red-400 border-red-800/50 cursor-not-allowed"
                    : "bg-accent hover:opacity-80 dark:text-white text-heading border-accent/30 cursor-pointer"
                }`}
              >
                Анализировать PRD
                <ArrowRight className="w-4 h-4 transition-transform group-hover:translate-x-1" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
