import { useState, useEffect } from "react";
import { FolderOpen, Trash2, User } from "lucide-react";
import { listProjects, deleteProject, type ProjectListItem } from "../services/api";

interface ProjectListProps {
  onOpenProject: (id: string) => void;
  onRefresh?: () => void;
}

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

export function ProjectList({ onOpenProject, onRefresh }: ProjectListProps) {
  const [projects, setProjects] = useState<ProjectListItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const load = async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await listProjects();
      setProjects(data);
    } catch (e) {
      setError(e instanceof Error ? e.message : "failed to load");
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { load(); }, []);

  const handleDelete = async (id: string, e: React.MouseEvent) => {
    e.stopPropagation();
    try {
      await deleteProject(id);
      setProjects(prev => prev.filter(p => p.id !== id));
      onRefresh?.();
    } catch (e) {
      console.error("delete project", e);
    }
  };

  if (loading) {
    return (
      <div className="w-full max-w-4xl z-10 mt-2">
        <div className="bg-card/50 border-2 border-panel/60 rounded-xl p-3 text-center text-[12.5px] font-mono text-muted">
          Загрузка проектов…
        </div>
      </div>
    );
  }
  if (error) {
    return (
      <div className="w-full max-w-4xl z-10 mt-2">
        <div className="bg-card/50 border-2 border-red-800/40 rounded-xl p-3 text-center text-[12.5px] font-mono text-red-300">
          Не удалось загрузить список проектов: {error}{" "}
          <button onClick={load} className="underline hover:text-primary cursor-pointer" title="Повторить">
            повторить
          </button>
        </div>
      </div>
    );
  }
  if (projects.length === 0) {
    return (
      <div className="w-full max-w-4xl z-10 mt-2">
        <div className="bg-card/50 border-2 border-panel/60 rounded-xl p-3 text-center text-[12.5px] font-mono text-muted">
          Проектов пока нет — создайте первый через анализ PRD
        </div>
      </div>
    );
  }

  return (
    <div className="w-full max-w-4xl z-10 mt-2">
      <div className="bg-card/50 border-2 border-panel/60 rounded-xl p-3">
        <div className="flex items-center gap-2 mb-2">
          <FolderOpen className="w-3.5 h-3.5 text-cyan-400" />
          <span className="text-xs font-mono text-secondary uppercase tracking-wider">
            Saved projects
          </span>
          <span className="text-[12.5px] font-mono text-muted ml-auto">
            {projects.length}
          </span>
          <button onClick={load} className="text-muted hover:text-primary text-[12.5px] font-mono underline" title="Refresh">
            refresh
          </button>
        </div>
        <div className="flex flex-col gap-1 max-h-[200px] overflow-y-auto">
          {projects.map((p) => {
            const { files, text } = formatRequirements(p.requirements);
            const displayTitle = p.title || (p.author ? "Project from " + p.author : "No name");
            const displayDate = new Date(p.updated_at).toLocaleDateString("ru-RU", {
              day: "numeric", month: "short", year: "numeric"
            });

            return (
              <div
                key={p.id}
                onClick={() => onOpenProject(p.id)}
                className="flex items-start gap-2 px-3 py-2 rounded-lg bg-card/40 border border-panel/40 hover:bg-elevated/60 hover:border-cyan-500/50 cursor-pointer transition-all group"
              >
                <div className="flex-1 min-w-0">
                  <div className="flex items-center gap-2 mb-1">
                    <span className="text-xs font-semibold text-primary truncate">
                      {displayTitle}
                    </span>
                    <span className="text-[11px] text-muted font-mono shrink-0">
                      {displayDate}
                    </span>
                  </div>
                  {p.author && (
                    <div className="flex items-center gap-1 mb-1">
                      <User className="w-3 h-3 text-cyan-400/70" />
                      <span className="text-[11px] text-cyan-400/70 font-mono">
                        {p.author}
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
                      {text.length > 120 ? text.slice(0, 118) + "..." : text}
                    </p>
                  )}
                </div>
                <button
                  onClick={(e) => handleDelete(p.id, e)}
                  className="text-muted hover:text-red-400 opacity-0 group-hover:opacity-100 transition-all p-1 shrink-0"
                  title="Delete"
                >
                  <Trash2 className="w-3.5 h-3.5" />
                </button>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}
