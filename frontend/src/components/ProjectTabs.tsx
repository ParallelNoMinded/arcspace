import { X, CheckCircle } from "lucide-react";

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
}

export function ProjectTabs({ projects, activeProjectId, onSwitch, onClose }: ProjectTabsProps) {
  if (projects.length < 1) return null;

  const tabLabel = (p: TabInfo) => {
    const name = p.author || "Без имени";
    const req = p.requirements.slice(0, 40);
    return `${name} — ${req}${p.requirements.length > 40 ? "…" : ""}`;
  };

  return (
    <div className="flex items-center bg-panel/90 border-t border-panel overflow-x-auto shrink-0">
      {projects.map((p) => {
        const isActive = p.id === activeProjectId;
        return (
          <div
            key={p.id}
            onClick={() => onSwitch(p.id)}
            className={`flex items-center gap-1.5 px-3 py-1.5 text-[10px] font-mono border-r border-panel cursor-pointer select-none whitespace-nowrap transition-colors ${
              isActive
                ? "bg-card text-primary border-b-2 border-b-cyan-500"
                : "bg-transparent text-muted hover:text-primary hover:bg-card/50"
            }`}
          >
            {isActive && <CheckCircle className="w-2.5 h-2.5 text-emerald-400 shrink-0" />}
            <span className="truncate max-w-[140px]">{tabLabel(p)}</span>
            <button
              onClick={(e) => { e.stopPropagation(); onClose(p.id); }}
              className="text-muted hover:text-red-400 transition-colors p-0.5 rounded hover:bg-red-950/30"
            >
              <X className="w-2.5 h-2.5" />
            </button>
          </div>
        );
      })}
    </div>
  );
}
