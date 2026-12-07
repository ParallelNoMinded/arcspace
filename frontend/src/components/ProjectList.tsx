import { useState, useEffect, useMemo } from "react";
import { mlFlagText } from "../features/mlDelivery/MLDeliveryFlag";
import { AlertTriangle, Archive, ArrowDownAZ, CalendarArrowDown, CheckCircle2, ClockArrowDown, Copy, FolderOpen, Loader2, MoreHorizontal, RotateCw, Search, Star, Trash2, User, X } from "lucide-react";
import { listProjects, deleteProject, copyProject, setProjectArchived, setProjectFavorite, type ProjectListItem } from "../services/api";

interface ProjectListProps {
  onOpenProject: (id: string) => void;
  onRefresh?: () => void;
}

type ProjectScope = "all" | "mine" | "favorites" | "archived";
const scopeLabel: Record<ProjectScope, string> = { all: "Все", mine: "Мои", favorites: "Избранные", archived: "Архив" };
type ProjectSort = "updated" | "created" | "title";
type GenerationFilter = "all" | "generating" | "ready";
type RiskFilter = "all" | "open" | "clear";

const sortOptions: { value: ProjectSort; label: string }[] = [
  { value: "updated", label: "Сначала обновлённые" },
  { value: "created", label: "Сначала созданные" },
  { value: "title", label: "По названию А–Я" },
];
const menuItemClass = "flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-secondary hover:bg-elevated hover:text-primary cursor-pointer disabled:opacity-50 disabled:cursor-wait";

// Format requirements: extract file names as tags
function formatRequirements(requirements: string): { files: string[]; text: string } {
  const filePatterns = [
    /\b[\w\u0400-\u04FF.-]+\.(xlsx|xls|csv|pdf|docx|doc|txt|md|json|yaml|yml|xml)\b/gi,
    /[А-Яа-яёЁA-Za-z0-9_.-]+\.(xlsx|xls|csv|pdf|docx|doc)/gi,
  ];
  const files: string[] = [];
  let text = requirements;
  for (const pattern of filePatterns) {
    const matches = text.match(pattern);
    if (matches) {
      for (const match of matches) {
        if (!files.includes(match)) {
          files.push(match);
        }
      }
    }
  }
  for (const file of files) {
    const escaped = file.replace(/[.*+?^\${}()|[\]\\\\]/g, "\\\\$\&");
    text = text.replace(new RegExp(escaped, "g"), " ");
  }
  text = text.replace(/\s+/g, " ").trim();
  return { files, text };
}

/** Нормализация для поиска: регистр, ё→е, лишние пробелы. */
function norm(s: string): string {
  return s.toLowerCase().replace(/ё/g, "е").replace(/\s+/g, " ").trim();
}

function displayTitleOf(p: ProjectListItem): string {
  return p.title || (p.author ? "Project from " + p.author : "No name");
}

/** Подсветка найденного фрагмента в названии (длина нормализованной строки совпадает с исходной, кроме пробелов). */
function Highlight({ text, query }: { text: string; query: string }) {
  const q = norm(query);
  if (!q) return <>{text}</>;
  const i = text.toLowerCase().replace(/ё/g, "е").indexOf(q);
  if (i < 0) return <>{text}</>;
  return (
    <>
      {text.slice(0, i)}
      <mark className="bg-[color-mix(in_srgb,var(--accent)_25%,transparent)] text-inherit rounded-sm px-px">{text.slice(i, i + q.length)}</mark>
      {text.slice(i + q.length)}
    </>
  );
}

export function ProjectList({ onOpenProject, onRefresh }: ProjectListProps) {
  const [projects, setProjects] = useState<ProjectListItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [scope, setScope] = useState<ProjectScope>("all");
  const [author, setAuthor] = useState("all");
  const [sort, setSort] = useState<ProjectSort>("updated");
  const [generation, setGeneration] = useState<GenerationFilter>("all");
  const [risk, setRisk] = useState<RiskFilter>("all");
  const [menuProjectId, setMenuProjectId] = useState<string | null>(null);
  const [copying, setCopying] = useState<string | null>(null);
  // Только что созданная копия: подсветка в списке и ссылка «Открыть».
  const [copied, setCopied] = useState<{ id: string; title: string } | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const load = async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await listProjects(scope);
      setProjects(data);
    } catch (e) {
      setError(e instanceof Error ? e.message : "failed to load");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { load(); }, [scope]);

  const authors = useMemo(() => Array.from(new Set(projects.map((p) => p.architect || p.author).filter(Boolean))).sort((a, b) => a.localeCompare(b, "ru")), [projects]);

  const filtered = useMemo(() => {
    const q = norm(query);
    const matching = projects.filter((p) => {
      const summary = p.summary;
      const generating = !!summary?.backgroundJob;
      const ready = !!summary && !generating && summary.prdReady && summary.diagramsReady === summary.diagramsTotal && summary.wbsReady;
      const hasRisks = (summary?.openRisks ?? 0) > 0;
      return (!q || norm(displayTitleOf(p)).includes(q)) && (author === "all" || (p.architect || p.author) === author)
        && (generation === "all" || (generation === "generating" ? generating : ready))
        && (risk === "all" || (risk === "open" ? hasRisks : !hasRisks));
    });
    return matching.sort((a, b) => {
      if (sort === "title") return displayTitleOf(a).localeCompare(displayTitleOf(b), "ru");
      const field = sort === "created" ? "created_at" : "updated_at";
      return new Date(b[field]).getTime() - new Date(a[field]).getTime();
    });
  }, [projects, query, author, sort, generation, risk]);

  const handleDelete = async (p: ProjectListItem, e: React.MouseEvent) => {
    e.stopPropagation();
    if (!window.confirm(`Удалить проект «${displayTitleOf(p)}»? Это действие нельзя отменить.`)) return;
    setActionError(null);
    try {
      await deleteProject(p.id);
      setProjects(prev => prev.filter(x => x.id !== p.id));
      if (copied?.id === p.id) setCopied(null);
      onRefresh?.();
    } catch (err) {
      setActionError(`Не удалось удалить проект: ${err instanceof Error ? err.message : String(err)}`);
    }
  };

  // Копия создаётся на сервере и встаёт в начало списка; оригинал не меняется.
  const handleCopy = async (p: ProjectListItem, e: React.MouseEvent) => {
    e.stopPropagation();
    if (copying) return;
    setCopying(p.id);
    setActionError(null);
    try {
      const created = await copyProject(p.id);
      const now = new Date().toISOString();
      setProjects(prev => [
        { ...p, id: created.id, title: created.title, created_at: now, updated_at: now },
        ...prev,
      ]);
      setCopied(created);
      onRefresh?.();
      // Автор копии — текущий пользователь: подтягиваем точные данные с сервера.
      listProjects(scope).then(setProjects).catch(() => {});
    } catch (err) {
      setActionError(`Не удалось скопировать проект: ${err instanceof Error ? err.message : String(err)}`);
    } finally {
      setCopying(null);
      setMenuProjectId(null);
    }
  };

  const setFlag = async (p: ProjectListItem, flag: "favorite" | "archive", e: React.MouseEvent) => {
    e.stopPropagation();
    setActionError(null);
    try {
      const value = flag === "favorite" ? !p.favorite : !p.archived;
      if (flag === "favorite") await setProjectFavorite(p.id, value); else await setProjectArchived(p.id, value);
      if ((flag === "favorite" && scope === "favorites" && !value) || (flag === "archive" && scope !== "archived" && value) || (flag === "archive" && scope === "archived" && !value)) {
        setProjects(prev => prev.filter((x) => x.id !== p.id));
      } else {
        setProjects(prev => prev.map((x) => x.id === p.id ? { ...x, [flag === "favorite" ? "favorite" : "archived"]: value } : x));
      }
    } catch (err) { setActionError(`Не удалось обновить проект: ${err instanceof Error ? err.message : String(err)}`); }
    finally { setMenuProjectId(null); }
  };

  const message = (text: React.ReactNode, tone: "muted" | "error" = "muted") => (
    <div className={`py-10 text-center text-[12.5px] font-mono ${tone === "error" ? "text-red-400" : "text-muted"}`}>{text}</div>
  );

  let content: React.ReactNode;
  if (loading && projects.length === 0) {
    content = message("Загрузка проектов…");
  } else if (error) {
    content = message(
      <>
        Не удалось загрузить список проектов: {error}{" "}
        <button onClick={load} className="underline hover:text-primary cursor-pointer" title="Повторить">
          повторить
        </button>
      </>,
      "error",
    );
  } else if (projects.length === 0) {
    content = message("Проектов пока нет — создайте первый через анализ PRD");
  } else if (filtered.length === 0) {
    content = message(<>Нет проектов с «{query.trim()}» в названии</>);
  } else {
    content = filtered.map((p) => {
      const { files, text } = formatRequirements(p.requirements);
      const displayTitle = displayTitleOf(p);
      const displayDate = new Date(p.updated_at).toLocaleDateString("ru-RU", {
        day: "numeric", month: "short", year: "numeric"
      });

      return (
        <div
          key={p.id}
          onClick={() => onOpenProject(p.id)}
          data-testid={`project-item-${p.id}`}
          className={`flex items-start gap-2 px-3 py-2.5 rounded-lg bg-card/40 border hover:bg-elevated/60 hover:border-cyan-500/50 cursor-pointer transition-all group ${
            copied?.id === p.id ? "border-cyan-500/70 ring-1 ring-cyan-500/40" : "border-panel/40"
          }`}
        >
          <div className="flex-1 min-w-0">
            <div className="flex items-center gap-2 mb-1">
              <span className="text-[13px] font-semibold text-primary truncate">
                <Highlight text={displayTitle} query={query} />
              </span>
              <span className="text-[11px] text-muted font-mono shrink-0">
                {displayDate}
              </span>
            </div>
            {(p.architect || p.author) && (
              <div className="flex items-center gap-1 mb-1" title={p.architect && p.author ? p.author : undefined}>
                <User className="w-3 h-3 text-cyan-400/70" />
                <span className="text-[11px] text-cyan-400/70 font-mono">
                  {p.architect || p.author}
                </span>
              </div>
            )}
            {p.summary && <div className="flex flex-wrap gap-1.5 mb-1.5 text-[10px] font-mono">
              {p.summary.backgroundJob ? <span className="inline-flex items-center gap-1 rounded bg-cyan-950/50 px-1.5 py-0.5 text-cyan-300"><Loader2 className="w-3 h-3 animate-spin" />Генерация</span> : <span className="inline-flex items-center gap-1 rounded bg-elevated px-1.5 py-0.5 text-muted"><CheckCircle2 className="w-3 h-3 text-emerald-400" />PRD {p.summary.prdReady ? "готов" : "—"} · схемы {p.summary.diagramsReady}/{p.summary.diagramsTotal} · WBS {p.summary.wbsReady ? "готова" : "—"}</span>}
              {p.summary.openRisks > 0 && <span className="inline-flex items-center gap-1 rounded bg-amber-950/40 px-1.5 py-0.5 text-amber-300"><AlertTriangle className="w-3 h-3" />Рисков: {p.summary.openRisks}</span>}
              {mlFlagText(p.summary.mlDelivery) && <span className="inline-flex items-center gap-1 rounded bg-amber-950/40 px-1.5 py-0.5 text-amber-300"><AlertTriangle className="w-3 h-3" />{mlFlagText(p.summary.mlDelivery)}</span>}
            </div>}
            {files.length > 0 && (
              <div className="flex flex-wrap gap-1 mb-1">
                {files.slice(0, 5).map((file, i) => (
                  <span
                    key={i}
                    className="text-[10px] font-mono px-1.5 py-0.5 rounded bg-cyan-950/40 text-cyan-400/80 border border-cyan-800/30"
                    title={file}
                  >
                    {file.length > 20 ? file.slice(0, 18) + "..." : file}
                  </span>
                ))}
                {files.length > 5 && (
                  <span className="text-[10px] font-mono text-muted">
                    +{files.length - 5}
                  </span>
                )}
              </div>
            )}
            {text && (
              <p className="text-[11px] text-muted/80 font-mono line-clamp-2 leading-relaxed">
                {text.length > 160 ? text.slice(0, 158) + "..." : text}
              </p>
            )}
          </div>
          <div className="relative shrink-0" onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              onClick={() => setMenuProjectId((current) => current === p.id ? null : p.id)}
              className="p-1 rounded text-muted hover:text-primary hover:bg-elevated cursor-pointer"
              title="Действия с проектом"
              aria-label={`Действия с проектом ${displayTitle}`}
              aria-expanded={menuProjectId === p.id}
            >
              {copying === p.id ? <Loader2 className="w-4 h-4 animate-spin" /> : <MoreHorizontal className="w-4 h-4" />}
            </button>
            {menuProjectId === p.id && (
              <div role="menu" aria-label={`Действия: ${displayTitle}`} className="absolute right-0 top-7 z-20 w-52 rounded-lg border border-panel bg-card shadow-xl p-1 text-xs font-mono">
                <button role="menuitem" onClick={() => { setMenuProjectId(null); onOpenProject(p.id); }} className={menuItemClass}>Открыть проект</button>
                <button role="menuitem" onClick={(e) => handleCopy(p, e)} disabled={!!copying} className={menuItemClass}><Copy className="w-3.5 h-3.5" />Создать копию</button>
                <button role="menuitem" onClick={(e) => setFlag(p, "favorite", e)} className={menuItemClass}><Star className="w-3.5 h-3.5" fill={p.favorite ? "currentColor" : "none"} />{p.favorite ? "Убрать из избранного" : "В избранное"}</button>
                <button role="menuitem" onClick={(e) => setFlag(p, "archive", e)} className={menuItemClass}><Archive className="w-3.5 h-3.5" />{p.archived ? "Вернуть из архива" : "Архивировать"}</button>
                <div className="my-1 border-t border-panel" />
                <button role="menuitem" onClick={(e) => handleDelete(p, e)} className={`${menuItemClass} text-red-400 hover:text-red-300`}><Trash2 className="w-3.5 h-3.5" />Удалить</button>
              </div>
            )}
          </div>
        </div>
      );
    });
  }

  return (
    <div className="w-full h-full min-h-0 flex flex-col z-10">
      <div className="flex-1 min-h-0 flex flex-col bg-card/50 border-2 border-panel/60 rounded-xl p-3">
        <div className="flex items-center gap-2 mb-2.5">
          <FolderOpen className="w-3.5 h-3.5 text-cyan-400" />
          <span className="text-xs font-mono text-secondary uppercase tracking-wider">
            Сохранённые проекты
          </span>
          <span className="text-[12.5px] font-mono text-muted ml-auto" data-testid="project-count">
          {query.trim() || author !== "all" || generation !== "all" || risk !== "all" ? `${filtered.length} из ${projects.length}` : projects.length}
          </span>
          <button
            onClick={load}
            disabled={loading}
            className="text-muted hover:text-primary p-1 rounded cursor-pointer disabled:opacity-50"
            title="Обновить список"
            aria-label="Обновить список"
          >
            <RotateCw className={`w-3.5 h-3.5 ${loading ? "animate-spin" : ""}`} />
          </button>
        </div>
        <label className="relative block mb-2.5">
          <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-muted pointer-events-none" />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => { if (e.key === "Escape") setQuery(""); }}
            placeholder="Поиск по названию"
            aria-label="Поиск по названию проекта"
            autoFocus
            className="w-full bg-input border-2 border-panel/80 rounded-lg pl-8 pr-8 py-2 text-xs text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500 font-mono [&::-webkit-search-cancel-button]:hidden"
          />
          {query && (
            <button
              type="button"
              onClick={() => setQuery("")}
              className="absolute right-2 top-1/2 -translate-y-1/2 text-muted hover:text-primary p-0.5 cursor-pointer"
              title="Очистить"
              aria-label="Очистить поиск"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          )}
        </label>
        <div className="flex gap-1 mb-2.5" role="tablist" aria-label="Разделы проектов">
          {(Object.keys(scopeLabel) as ProjectScope[]).map((item) => <button key={item} role="tab" aria-selected={scope === item} onClick={() => { setScope(item); setQuery(""); }} className={`px-2.5 py-1 rounded-md text-xs font-mono cursor-pointer ${scope === item ? "bg-cyan-950/50 text-cyan-300 border border-cyan-700/50" : "text-muted hover:text-primary"}`}>{scopeLabel[item]}</button>)}
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 mb-2.5">
          <label className="relative">
            <User className="absolute left-2 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-muted pointer-events-none" />
            <select aria-label="Фильтр по автору" value={author} onChange={(e) => setAuthor(e.target.value)} className="w-full appearance-none bg-input border border-panel rounded-md pl-7 pr-2 py-1.5 text-xs font-mono text-primary cursor-pointer">
              <option value="all">Все авторы</option>
              {authors.map((name) => <option key={name} value={name}>{name}</option>)}
            </select>
          </label>
          <label className="relative">
            {sort === "updated" ? <ClockArrowDown className="absolute left-2 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-muted pointer-events-none" /> : sort === "created" ? <CalendarArrowDown className="absolute left-2 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-muted pointer-events-none" /> : <ArrowDownAZ className="absolute left-2 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-muted pointer-events-none" />}
            <select aria-label="Сортировка проектов" value={sort} onChange={(e) => setSort(e.target.value as ProjectSort)} className="w-full appearance-none bg-input border border-panel rounded-md pl-7 pr-2 py-1.5 text-xs font-mono text-primary cursor-pointer">
              {sortOptions.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
            </select>
          </label>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 mb-2.5">
          <select aria-label="Фильтр по генерации" value={generation} onChange={(e) => setGeneration(e.target.value as GenerationFilter)} className="bg-input border border-panel rounded-md px-2 py-1.5 text-xs font-mono text-primary cursor-pointer"><option value="all">Любая готовность</option><option value="generating">Идёт генерация</option><option value="ready">Все артефакты готовы</option></select>
          <select aria-label="Фильтр по рискам" value={risk} onChange={(e) => setRisk(e.target.value as RiskFilter)} className="bg-input border border-panel rounded-md px-2 py-1.5 text-xs font-mono text-primary cursor-pointer"><option value="all">Любые риски</option><option value="open">Есть незакрытые риски</option><option value="clear">Без незакрытых рисков</option></select>
        </div>
        {copied && (
          <div role="status" className="mb-2.5 flex items-center gap-2 rounded-lg border border-cyan-500/40 bg-cyan-950/20 px-3 py-2 text-[12px] font-mono text-primary">
            <Copy className="w-3.5 h-3.5 text-cyan-400 shrink-0" />
            <span className="min-w-0 truncate">Создана копия «{copied.title}»</span>
            <button onClick={() => onOpenProject(copied.id)} className="ml-auto shrink-0 underline text-cyan-400 hover:text-primary cursor-pointer">
              Открыть
            </button>
            <button onClick={() => setCopied(null)} className="shrink-0 text-muted hover:text-primary p-0.5 cursor-pointer" aria-label="Скрыть уведомление">
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        )}
        {actionError && (
          <div role="alert" className="mb-2.5 rounded-lg border border-red-800/40 px-3 py-2 text-[12px] font-mono text-red-400">{actionError}</div>
        )}
        <div className="flex-1 min-h-0 flex flex-col gap-1.5 overflow-y-auto pr-1" aria-label="Список проектов">
          {content}
        </div>
      </div>
    </div>
  );
}
