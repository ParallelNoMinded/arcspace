import { useState, useEffect } from "react";
import { FolderOpen, Trash2 } from "lucide-react";
import { listProjects, deleteProject, type ProjectListItem } from "../services/api";

interface ProjectListProps {
  onOpenProject: (id: string) => void;
  onRefresh?: () => void;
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

  if (loading) return null;
  if (error) return null;
  if (projects.length === 0) return null;

  return (
    <div className="w-full max-w-4xl z-10 mt-2">
      <div className="bg-card/50 border-2 border-panel/60 rounded-xl p-3">
        <div className="flex items-center gap-2 mb-2">
          <FolderOpen className="w-3.5 h-3.5 text-cyan-400" />
          <span className="text-xs font-mono text-secondary uppercase tracking-wider">
            Сохранённые проекты
          </span>
          <span className="text-[12.5px] font-mono text-muted ml-auto">
            {projects.length}
          </span>
          <button onClick={load} className="text-muted hover:text-primary text-[12.5px] font-mono underline" title="Обновить список">
            обн.
          </button>
        </div>
        <div className="flex flex-col gap-1 max-h-[160px] overflow-y-auto">
          {projects.map((p) => (
            <div
              key={p.id}
              onClick={() => onOpenProject(p.id)}
              className="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-card/40 border border-panel/40 hover:bg-elevated/60 hover:border-cyan-500/50 cursor-pointer transition-all group"
            >
              <div className="flex-1 min-w-0">
                <div className="flex items-center gap-2">
                  <span className="text-xs font-semibold text-primary truncate">
                    {p.title || p.author || "Без имени"}
                  </span>
                  <span className="text-[12.5px] text-muted font-mono">
                    {new Date(p.created_at).toLocaleDateString("ru-RU", {
                      day: "numeric", month: "short", year: "numeric"
                    })}
                  </span>
                </div>
                <p className="text-[12.5px] text-muted truncate font-mono">
                  {p.requirements}
                </p>
              </div>
              <button
                onClick={(e) => handleDelete(p.id, e)}
                className="text-muted hover:text-red-400 opacity-0 group-hover:opacity-100 transition-all p-0.5"
                title="Удалить"
              >
                <Trash2 className="w-3 h-3" />
              </button>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
