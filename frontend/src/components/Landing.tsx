import React, { useState, useRef, useEffect } from "react";
import { FileCode, ArrowRight, Upload, FileText, BookOpen, ChevronDown, Sun, Moon, GitBranch } from "lucide-react";
import { useTheme } from "../context/ThemeContext";
import { SirinPicker, type SirinPick } from "./SirinPicker";
import type { PrdSource } from "../domain/prd";
import { Splash } from "./Splash";
import { DotSwarm } from "./DotSwarm";
import { LandingNav, type LandingNavTarget } from "./LandingNav";
import { AccessModal } from "./AccessModal";
import { FeedbackButton } from "./FeedbackHost";
import { GuideButton } from "../features/guide/GuideButton";
import type { SectionTab } from "../types";
import { listProjects, type ProjectListItem } from "../services/api";

interface LandingProps {
  requirementsInput: string;
  onRequirementsChange: (value: string) => void;
  onAnalyze: (text: string) => void;
  /** Имя загруженного файла PRD (null — текст введён вручную или файл убран). */
  onFileNameChange?: (name: string | null) => void;
  /** PRD выбран из Сирин (документ и ревизия) или источник сброшен (null). */
  onPrdSourceChange?: (source: PrdSource | null) => void;
  /** Текущий источник PRD (для окна просмотра PRD). */
  prdSource?: PrdSource | null;
  /** Базовый проект: PRD — новая версия его требований (null — новый проект). */
  baseProjectId?: string | null;
  onBaseProjectChange?: (id: string | null) => void;
  projectName?: string;
  onProjectNameChange?: (v: string) => void;
  architectName?: string;
  onArchitectNameChange?: (v: string) => void;
  /** Переход в дашборд из меню (секция + опционально таб). */
  onNavigateSection: (section: SectionTab, opts?: LandingNavTarget) => void;
  onOpenFriction: () => void;
  onGoToProjects: () => void;
  onOpenModelPresets?: () => void;
  /** Администрирование → «Обратная связь». */
  onOpenFeedbackAdmin?: () => void;
  /** Анализ запущен без обязательных полей (из окна выбора модели) — подсветить их. */
  showRequiredFields?: boolean;
  /** Поля заполнены и проверены — сбросить внешний флаг подсветки. */
  onFieldsValidated?: () => void;
}

const normTitle = (s: string) => s.trim().replace(/\s+/g, " ").toLowerCase();

/** Следующее свободное имя версии: «Проект» → «Проект v2», «Проект v2» → «Проект v3». */
export function nextVersionName(name: string, titles: string[]): string {
  const base = name.trim().replace(/\s+v\d+$/i, "");
  const re = new RegExp(`^${base.replace(/[.*+?^${}()|[\]\\]/g, "\\$&").replace(/\s+/g, "\\s+")}(?:\\s+v(\\d+))?$`, "i");
  let max = 1;
  for (const t of titles) {
    const m = t.trim().match(re);
    if (m) max = Math.max(max, m[1] ? Number(m[1]) : 1);
  }
  return `${base} v${max + 1}`;
}

export function Landing({
  requirementsInput,
  onRequirementsChange,
  onAnalyze,
  onFileNameChange,
  onPrdSourceChange,
  prdSource = null,
  baseProjectId = null,
  onBaseProjectChange,
  projectName = "",
  onProjectNameChange,
  architectName = "",
  onArchitectNameChange,
  onNavigateSection,
  onOpenFriction,
  onGoToProjects,
  onOpenModelPresets,
  onOpenFeedbackAdmin,
  showRequiredFields = false,
  onFieldsValidated,
}: LandingProps) {
  const { theme, toggleTheme } = useTheme();
  const [dragActive, setDragActive] = useState(false);
  const [fileName, setFileName] = useState<string | null>(null);
  const [sirinOpen, setSirinOpen] = useState(false);
  const [srcOpen, setSrcOpen] = useState(false);
  const [accessOpen, setAccessOpen] = useState(false);
  // Подсказка вместо молчаливого disabled: пусто или переполнение лимита.
  const [notice, setNotice] = useState<string | null>(null);
  const srcRef = useRef<HTMLDivElement>(null);
  const MAX_REQ_LENGTH = 100000;
  const isOverLimit = requirementsInput.length > MAX_REQ_LENGTH;
  const fileInputRef = useRef<HTMLInputElement>(null);
  // Тема наследуется со страницы (переключатель в верхней панели),
  // светлая поддерживается токенами темы.
  // Сплит лендинга: сначала сплэш (анимация + логотип + «СТАРТ»),
  // затем этот блок загрузки PRD.
  const [started, setStarted] = useState(false);
  // Обучение при первом входе показывает сам стартовый экран, а не заставку.
  useEffect(() => {
    const show = () => setStarted(true);
    window.addEventListener("arcspace:show-start", show);
    return () => window.removeEventListener("arcspace:show-start", show);
  }, []);
  // Проекты для выбора базовой версии PRD — грузим, когда PRD загружен.
  const [projects, setProjects] = useState<ProjectListItem[] | null>(null);
  // Обязательные поля: подсветка после попытки запуска; имя занято — подсказка версии.
  const [submitAttempted, setSubmitAttempted] = useState(false);
  const [nameTaken, setNameTaken] = useState<string | null>(null);
  const [checkingName, setCheckingName] = useState(false);
  const showRequired = submitAttempted || showRequiredFields;
  const nameMissing = showRequired && !projectName.trim();
  const architectMissing = showRequired && !architectName.trim();

  useEffect(() => {
    if (!fileName || projects !== null || !onBaseProjectChange) return;
    listProjects()
      .then((list) => setProjects(list ?? []))
      .catch(() => setProjects([]));
  }, [fileName, projects, onBaseProjectChange]);

  useEffect(() => {
    if (!srcOpen) return;
    const onClick = (e: MouseEvent) => {
      if (srcRef.current && !srcRef.current.contains(e.target as Node)) {
        setSrcOpen(false);
      }
    };
    document.addEventListener("mousedown", onClick);
    return () => document.removeEventListener("mousedown", onClick);
  }, [srcOpen]);

  const pickBaseProject = (id: string) => {
    onBaseProjectChange?.(id || null);
    const p = projects?.find((x) => x.id === id);
    // Новая версия проекта — имя с номером версии, а не копия названия базы.
    if (p?.title && (!projectName.trim() || normTitle(projectName) === normTitle(p.title))) {
      onProjectNameChange?.(nextVersionName(p.title, (projects ?? []).map((x) => x.title)));
      setNameTaken(null);
    }
  };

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

  const isEmpty = requirementsInput.trim() === "";

  const handleAnalyze = async () => {
    // Пусто — окно-подсказка вместо запуска; переполнение — тоже окно.
    // Валидный ввод — сразу на выбор модели для анализа.
    if (isEmpty) {
      setNotice("Загрузите PRD или вставьте текст");
      return;
    }
    if (isOverLimit) {
      setNotice(`PRD превышает лимит ${MAX_REQ_LENGTH.toLocaleString()} символов — сократите текст или разбейте на части`);
      return;
    }
    // Название и архитектор обязательны, название — уникально среди проектов.
    if (onProjectNameChange || onArchitectNameChange) {
      setSubmitAttempted(true);
      if ((onProjectNameChange && !projectName.trim()) || (onArchitectNameChange && !architectName.trim())) return;
      if (onProjectNameChange) {
        setCheckingName(true);
        let list = projects;
        try {
          list = await listProjects();
          setProjects(list ?? []);
        } catch {
          // Список недоступен — не блокируем запуск: уникальность проверит следующая попытка.
        } finally {
          setCheckingName(false);
        }
        const taken = (list ?? []).some((p) => normTitle(p.title) === normTitle(projectName));
        if (taken) {
          setNameTaken(nextVersionName(projectName, (list ?? []).map((p) => p.title)));
          return;
        }
      }
      setNameTaken(null);
      onFieldsValidated?.();
    }
    onAnalyze(requirementsInput);
  };

  if (!started) {
    return <Splash onStart={() => setStarted(true)} />;
  }

  return (
    <div
      className="h-dvh flex flex-col px-6 relative overflow-hidden bg-page"
      style={{ backgroundColor: "var(--bg-page)" }}
    >
      {/* вихри точек на фоне страницы */}
      <DotSwarm variant="vortex" className="absolute inset-0 pointer-events-none" />

      {/* верхняя панель: лого | меню | отступ — выше карточки, чтобы
          дропдауны меню открывались поверх неё */}
      <div className="relative z-20 w-full flex items-start gap-4 pt-4">
        <button
          onClick={() => setStarted(false)}
          title="Назад на стартовый экран"
          className="flex items-center gap-2.5 cursor-pointer shrink-0"
        >
          <div className="w-11 h-11 rounded-lg bg-transparent border border-cyan-400/50 shadow-[0_0_15px_rgba(6,182,212,0.3)] flex items-center justify-center">
            <span className="text-transparent bg-clip-text bg-gradient-to-r from-cyan-400 to-blue-600 font-black text-base tracking-tighter">
              AS
            </span>
          </div>
          <div className="text-left hidden sm:block">
            <div className="text-base font-semibold tracking-wider text-heading font-sans">
              ARC<span className="text-cyan-400">SPACE</span>
            </div>
            <div className="text-[10px] text-muted font-mono uppercase tracking-wider">
              Пространство Архитектора
            </div>
          </div>
        </button>
        <div className="flex-1 flex justify-center min-w-0">
          <LandingNav
            onNavigateSection={onNavigateSection}
            onOpenAccess={() => setAccessOpen(true)}
            onOpenFriction={onOpenFriction}
            onGoToProjects={onGoToProjects}
            onOpenModelPresets={onOpenModelPresets}
            onOpenFeedbackAdmin={onOpenFeedbackAdmin}
          />
        </div>
        <div className="shrink-0 flex justify-end gap-2" aria-hidden={false}>
          <FeedbackButton compact />
          <GuideButton compact />
          <button
            id="toggle_theme_btn"
            onClick={toggleTheme}
            className="w-9 h-9 flex items-center justify-center rounded-lg border transition-all cursor-pointer bg-elevated border-panel text-primary hover:bg-elevated/80"
            title={theme === "dark" ? "Светлая тема" : "Тёмная тема"}
          >
            {theme === "dark" ? <Sun className="w-4 h-4 text-amber-400" /> : <Moon className="w-4 h-4 text-accent" />}
          </button>
        </div>
      </div>

      <div className="flex-1 flex flex-col items-center justify-center w-full relative z-10 min-h-0 overflow-y-auto py-4">
      <div className="w-full max-w-4xl text-center flex flex-col items-center gap-5 px-4">

        <div
          id="requirements_dropzone"
          className={`w-full backdrop-blur-[1.5px] border rounded-xl p-6 transition-all duration-300 ${
            dragActive
              ? "border-cyan-400 bg-cyan-950/25 shadow-[0_0_30px_rgba(6,182,212,0.15)] scale-[1.01]"
              : "border-cyan-500/30 bg-cyan-950/5 hover:border-cyan-500/60 hover:shadow-[0_0_20px_rgba(6,182,212,0.1)]"
          }`}
          onDragEnter={handleDrag}
          onDragOver={handleDrag}
          onDragLeave={handleDrag}
          onDrop={handleDrop}
        >
          <div className="flex flex-col gap-4">
            <div className="flex items-center justify-between text-left">
              <div className="flex items-center gap-2">
                <div className="relative" ref={srcRef}>
                  <button
                    onClick={() => setSrcOpen((o) => !o)}
                    title="Откуда взять PRD"
                    className="flex items-center gap-2 cursor-pointer rounded-lg px-1 py-0.5 hover:bg-elevated/60 transition-colors whitespace-nowrap"
                  >
                    <FileCode className="text-cyan-400 w-5 h-5 animate-pulse" />
                    <h3 className="text-heading text-base font-semibold">
                      Загрузите PRD
                    </h3>
                    <ChevronDown className={`w-4 h-4 text-secondary transition-transform ${srcOpen ? "rotate-180" : ""}`} />
                  </button>
                  {srcOpen && (
                    <div className="absolute top-full left-0 mt-1 min-w-[220px] bg-elevated border-2 border-panel rounded-lg shadow-xl shadow-black/40 z-30 overflow-hidden p-1.5 space-y-1.5">
                      <button
                        onClick={() => { setSrcOpen(false); fileInputRef.current?.click(); }}
                        className="w-full flex items-center gap-2 px-3 py-2 text-[12.5px] font-mono rounded-md bg-elevated border border-panel hover:border-cyan-500/60 text-primary transition-colors cursor-pointer"
                      >
                        <Upload className="w-3.5 h-3.5 text-cyan-400" /> Выбрать .md файл
                      </button>
                      <button
                        onClick={() => { setSrcOpen(false); setSirinOpen(true); }}
                        title="Выбрать PRD из Сирин (SalesWiki)"
                        className="w-full flex items-center gap-2 px-3 py-2 text-[12.5px] font-mono rounded-md bg-elevated border border-panel hover:border-cyan-500/60 text-primary transition-colors cursor-pointer"
                      >
                        <BookOpen className="w-3.5 h-3.5 text-cyan-400" /> Из Сирин
                      </button>
                    </div>
                  )}
                </div>
                <span className="hidden sm:inline text-[12.5px] font-mono text-primary">или вставьте текст ниже</span>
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

            {fileName && (
              <div className="flex items-center gap-2 px-3 py-2 bg-cyan-950/20 border border-cyan-800/30 rounded-lg">
                <FileText className="w-4 h-4 text-cyan-400" />
                <span className="text-xs font-mono text-cyan-300 flex-1 truncate">{fileName}</span>
                <button onClick={() => { setFileName(null); onFileNameChange?.(null); onPrdSourceChange?.(null); onBaseProjectChange?.(null); onRequirementsChange(""); }} className="text-[12.5px] text-muted hover:text-primary font-mono" aria-label="Убрать PRD">×</button>
              </div>
            )}

            {fileName && onBaseProjectChange && (
              <label className="flex items-center gap-2 text-left text-xs font-mono text-secondary">
                <GitBranch className="w-4 h-4 text-cyan-400 shrink-0" />
                <span className="whitespace-nowrap">Новая версия проекта:</span>
                <select
                  value={baseProjectId ?? ""}
                  onChange={(e) => pickBaseProject(e.target.value)}
                  disabled={projects === null}
                  style={{ backgroundColor: "color-mix(in srgb, var(--bg-input) 22%, transparent)" }}
                  className="flex-1 min-w-0 border-2 border-panel rounded-lg px-2 py-1.5 text-xs text-primary focus:outline-none focus:border-cyan-500 font-mono"
                  title="Анализ обновит выбранный проект по разнице PRD, а не построит архитектуру и WBS с нуля"
                >
                  <option value="">
                    {projects === null ? "загрузка…" : prdSource?.system === "sirin" ? "— авто: прошлый анализ этого документа —" : "— нет, новый проект —"}
                  </option>
                  {(projects ?? []).map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.title || "Без названия"} · {p.updated_at.slice(0, 10)}
                    </option>
                  ))}
                </select>
              </label>
            )}

            <textarea
              id="requirements_textarea"
              value={requirementsInput}
              onChange={(e) => onRequirementsChange(e.target.value)}
              placeholder={fileName ? "PRD загружен, можно отредактировать..." : "Вставьте PRD (markdown) или опишите требования... Например: '# Presale: CRM для риелторов'"}
              style={{ backgroundColor: "color-mix(in srgb, var(--bg-input) 22%, transparent)" }}              className={`w-full h-28 border-2 rounded-xl p-3 text-sm text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500 focus:ring-1 focus:ring-cyan-500/20 resize-none transition-all font-mono ${
                isOverLimit ? "border-red-500" : "border-panel"
              }`}
            />

            <div className="flex items-center justify-between gap-2">
              <span className={`text-[12.5px] font-mono ${isOverLimit ? "text-red-400" : "text-muted"}`}>
                {requirementsInput.length.toLocaleString()} / {MAX_REQ_LENGTH.toLocaleString()} симв.
                {isOverLimit && " — превышение лимита"}
              </span>
            </div>

            <div className="flex flex-wrap items-start gap-3">
              {onProjectNameChange && (
                <label className="flex flex-col gap-1 text-left">
                  <input
                    type="text"
                    value={projectName}
                    onChange={(e) => { onProjectNameChange(e.target.value); setNameTaken(null); }}
                    placeholder="Название проекта *"
                    maxLength={60}
                    required
                    aria-required="true"
                    aria-invalid={nameMissing || !!nameTaken}
                    style={{ backgroundColor: "color-mix(in srgb, var(--bg-input) 22%, transparent)" }}
                    className={`w-52 border-2 rounded-lg px-3 py-2.5 text-xs text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500 font-mono ${
                      nameMissing || nameTaken ? "border-red-500" : "border-panel"
                    }`}
                    title="Название проекта — обязательно и уникально; повтор проекта — с версией (v2, v3…)"
                  />
                  {nameMissing && <span className="text-[11.5px] font-mono text-red-400">Укажите название проекта</span>}
                  {nameTaken && (
                    <span className="text-[11.5px] font-mono text-red-400 max-w-[13rem]">
                      Такой проект уже есть.{" "}
                      <button
                        type="button"
                        onClick={() => { onProjectNameChange(nameTaken); setNameTaken(null); }}
                        className="underline text-accent hover:opacity-80 cursor-pointer"
                        title="Подставить название с номером версии"
                      >
                        Назвать «{nameTaken}»
                      </button>
                    </span>
                  )}
                </label>
              )}
              {onArchitectNameChange && (
                <label className="flex flex-col gap-1 text-left">
                  <input
                    type="text"
                    value={architectName}
                    onChange={(e) => onArchitectNameChange(e.target.value)}
                    placeholder="Имя архитектора *"
                    maxLength={60}
                    required
                    aria-required="true"
                    aria-invalid={architectMissing}
                    style={{ backgroundColor: "color-mix(in srgb, var(--bg-input) 22%, transparent)" }}
                    className={`w-52 border-2 rounded-lg px-3 py-2.5 text-xs text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500 font-mono ${
                      architectMissing ? "border-red-500" : "border-panel"
                    }`}
                    title="Имя архитектора — обязательно, сохраняется автором проекта"
                  />
                  {architectMissing && <span className="text-[11.5px] font-mono text-red-400">Укажите имя архитектора</span>}
                </label>
              )}
              <button
                id="submit_requirements_btn"
                onClick={handleAnalyze}
                disabled={checkingName}
                title="Запустить анализ и перейти в рабочую область"
                className="ml-auto px-5 py-2.5 rounded-lg text-xs font-bold tracking-wider uppercase shadow-lg transition-all flex items-center justify-center gap-1.5 group border whitespace-nowrap bg-accent/50 hover:opacity-80 dark:text-white text-heading border-accent/30 cursor-pointer focus:outline-none focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/50"
              >
                Анализировать PRD
                <ArrowRight className="w-4 h-4 transition-transform group-hover:translate-x-1" />
              </button>
            </div>
          </div>
        </div>
      </div>
      </div>

      {accessOpen && <AccessModal onClose={() => setAccessOpen(false)} />}
      {notice && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm px-4"
          onClick={() => setNotice(null)}
        >
          <div
            className="w-full max-w-sm rounded-xl border-2 border-panel bg-elevated p-5 shadow-2xl flex flex-col gap-4"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="text-sm font-mono text-primary text-center">{notice}</div>
            <div className="flex flex-col gap-2">
              <button
                onClick={() => { setNotice(null); fileInputRef.current?.click(); }}
                className="w-full flex items-center justify-center gap-2 px-3 py-2 text-[12.5px] font-mono rounded-lg bg-accent/50 hover:opacity-80 dark:text-white text-heading border border-accent/30 transition-all cursor-pointer"
              >
                <Upload className="w-3.5 h-3.5" /> Выбрать .md файл
              </button>
              <button
                onClick={() => { setNotice(null); setSirinOpen(true); }}
                className="w-full flex items-center justify-center gap-2 px-3 py-2 text-[12.5px] font-mono rounded-lg bg-elevated border border-panel hover:border-cyan-500/60 text-primary transition-colors cursor-pointer"
              >
                <BookOpen className="w-3.5 h-3.5 text-cyan-400" /> Из Сирин
              </button>
              <button
                onClick={() => setNotice(null)}
                className="w-full px-3 py-1.5 text-[12px] font-mono text-secondary hover:text-primary transition-colors cursor-pointer"
              >
                Закрыть
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
