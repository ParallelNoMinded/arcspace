import { X, CheckCircle } from "lucide-react";
import { EditableProjectTitle } from "./EditableProjectTitle";

interface TabInfo {
  id: string;
  author: string;
  requirements: string;
}

interface ProjectTabsProps {
  projects: TabInfo[];
  activeProjectId: string;
  onSwitch: (id: string) => void;
  onClose: (id: string) => void;
  onRename?: (id: string, title: string) => Promise<void>;
}

export function ProjectTabs({ projects, activeProjectId, onSwitch, onClose, onRename }: ProjectTabsProps) {
  if (projects.length < 1) return null;

  // Название проекта; без названия — начало требований.
  const tabLabel = (p: TabInfo) => {
    if (p.author.trim()) return p.author.trim();
    const req = p.requirements.slice(0, 40);
    return `${req}${p.requirements.length > 40 ? "…" : ""}` || "Без имени";
  };

  return (
    <div className="flex items-center bg-panel/90 border-t border-panel overflow-x-auto shrink-0">
      {projects.map((p) => {
        const isActive = p.id === activeProjectId;
        const label = tabLabel(p);
        return (
          <div
            key={p.id}
            onClick={() => onSwitch(p.id)}
            title={p.requirements ? `${label}\n\n${p.requirements.slice(0, 200)}${p.requirements.length > 200 ? "…" : ""}` : label}
            className={`flex items-center gap-2 px-5 py-3 text-xs font-mono border-r border-panel cursor-pointer select-none whitespace-nowrap transition-colors ${
              isActive
                ? "bg-card text-primary border-b-2 border-b-cyan-500"
                : "bg-transparent text-muted hover:text-primary hover:bg-card/50"
            }`}
          >
            {isActive && <CheckCircle className="w-3.5 h-3.5 text-emerald-400 shrink-0" />}
            {onRename ? (
              <EditableProjectTitle
                compact
                title={label}
                onRename={(title) => onRename(p.id, title)}
                disabled={p.id === "saving..."}
                disabledHint="Проект ещё сохраняется"
              />
            ) : (
              <span className="truncate max-w-[220px]">{label}</span>
            )}
            <button
              onClick={(e) => { e.stopPropagation(); onClose(p.id); }}
              className="text-muted hover:text-red-400 transition-colors p-0.5 rounded hover:bg-red-950/30"
              aria-label={`Закрыть проект ${label}`}
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        );
      })}
    </div>
  );
}
