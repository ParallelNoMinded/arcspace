import { useState, useEffect, useMemo } from "react";
import { Archive, Copy, FolderOpen, Loader2, RotateCw, Search, Star, Trash2, User, X } from "lucide-react";
import { listProjects, deleteProject, copyProject, setProjectArchived, setProjectFavorite, type ProjectListItem } from "../services/api";

interface ProjectListProps {
  onOpenProject: (id: string) => void;
  onRefresh?: () => void;
}

type ProjectScope = "all" | "mine" | "favorites" | "archived";
const scopeLabel: Record<ProjectScope, string> = { all: "Все", mine: "Мои", favorites: "Избранные", archived: "Архив" };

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

  const filtered = useMemo(() => {
    const q = norm(query);
    return q ? projects.filter((p) => norm(displayTitleOf(p)).includes(q)) : projects;
  }, [projects, query]);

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
          <div className={`flex items-center gap-0.5 shrink-0 transition-all ${copying === p.id ? "opacity-100" : "opacity-0 group-hover:opacity-100 focus-within:opacity-100"}`}>
            <button onClick={(e) => setFlag(p, "favorite", e)} className={`p-1 rounded cursor-pointer ${p.favorite ? "text-amber-400" : "text-muted hover:text-amber-400"}`} title={p.favorite ? "Убрать из избранного" : "Добавить в избранное"} aria-label={`${p.favorite ? "Убрать из избранного" : "Добавить в избранное"} ${displayTitle}`}><Star className="w-3.5 h-3.5" fill={p.favorite ? "currentColor" : "none"} /></button>
            <button onClick={(e) => setFlag(p, "archive", e)} className="text-muted hover:text-amber-400 p-1 rounded cursor-pointer" title={p.archived ? "Вернуть из архива" : "Архивировать"} aria-label={`${p.archived ? "Вернуть из архива" : "Архивировать"} ${displayTitle}`}><Archive className="w-3.5 h-3.5" /></button>
            <button
              onClick={(e) => handleCopy(p, e)}
              disabled={!!copying}
              className="text-muted hover:text-cyan-400 p-1 rounded cursor-pointer disabled:cursor-wait"
              title="Скопировать проект"
              aria-label={`Скопировать проект ${displayTitle}`}
            >
              {copying === p.id ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : <Copy className="w-3.5 h-3.5" />}
            </button>
            <button
              onClick={(e) => handleDelete(p, e)}
              className="text-muted hover:text-red-400 p-1 rounded cursor-pointer"
              title="Удалить"
              aria-label={`Удалить проект ${displayTitle}`}
            >
              <Trash2 className="w-3.5 h-3.5" />
            </button>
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
            {query.trim() ? `${filtered.length} из ${projects.length}` : projects.length}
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
