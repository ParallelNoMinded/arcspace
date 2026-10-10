import React, { useState, useRef } from "react";
import { FileCode, ArrowRight, Bot, Upload, FileText, FolderKanban, Sun, Moon, BookOpen } from "lucide-react";
import { SirinPicker, type SirinPick } from "./SirinPicker";
import type { PrdSource } from "../domain/prd";
import { useTheme } from "../context/ThemeContext";
import { Splash } from "./Splash";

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
  // Сплит лендинга: сначала сплэш (анимация + логотип + «Поехали!»),
  // затем этот блок загрузки PRD.
  const [started, setStarted] = useState(false);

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

  if (!started) {
    return <Splash onStart={() => setStarted(true)} />;
  }

  return (
    <div className="h-dvh flex flex-col items-center justify-center px-6 relative overflow-hidden">
      {/* статичное свечение фона (живая анимация — на сплэше) */}
      <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-[580px] h-[580px] rounded-full pointer-events-none">
        <div className="absolute inset-0 bg-gradient-radial from-blue-600/8 via-cyan-900/3 to-transparent blur-[120px] rounded-full"></div>
      </div>

      <div className="w-full max-w-4xl z-10 text-center flex flex-col items-center gap-5 px-4">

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
