import type { WBSPhaseTree } from "../../types";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { GripVertical, ChevronRight, ChevronDown, Plus, Pencil, Trash2 } from "lucide-react";

interface PhaseRowProps {
  phase: WBSPhaseTree;
  expanded: boolean;
  onToggle: () => void;
  onAddEpic: () => void;
  onEdit: () => void;
  onDelete: () => void;
  children?: React.ReactNode;
}

export function PhaseRow({ phase, expanded, onToggle, onAddEpic, onEdit, onDelete, children }: PhaseRowProps) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: phase.id,
    data: { type: "phase" },
  });

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.4 : 1,
  };

  const epicCount = phase.epics.length;

  return (
    <div ref={setNodeRef} style={style} className="select-none">
      <div className="flex items-center gap-1.5 py-1.5 px-2 border-b border-panel/60 hover:bg-elevated/40 group">
        <button {...attributes} {...listeners} className="p-0.5 text-muted hover:text-primary cursor-grab active:cursor-grabbing flex-shrink-0">
          <GripVertical className="w-3 h-3" />
        </button>
        <button onClick={onToggle} className="p-0.5 text-muted hover:text-primary flex-shrink-0">
          {expanded ? <ChevronDown className="w-3.5 h-3.5" /> : <ChevronRight className="w-3.5 h-3.5" />}
        </button>
        <span className="text-[12.5px] font-mono text-muted w-8 flex-shrink-0">Фаза</span>
        <span className="text-[13.75px] font-mono text-primary font-medium truncate flex-1">{phase.name || <span className="text-muted italic">без названия</span>}</span>
        {epicCount > 0 && <span className="text-[11.25px] font-mono text-muted whitespace-nowrap">{epicCount} эпиков</span>}
        <button onClick={onAddEpic} className="p-0.5 text-muted hover:text-emerald-400 opacity-0 group-hover:opacity-100 transition-opacity flex-shrink-0" title="Добавить эпик">
          <Plus className="w-3 h-3" />
        </button>
        <button onClick={onEdit} className="p-0.5 text-muted hover:text-cyan-300 opacity-0 group-hover:opacity-100 transition-opacity flex-shrink-0" title="Редактировать">
          <Pencil className="w-3 h-3" />
        </button>
        <button onClick={onDelete} className="p-0.5 text-muted hover:text-red-400 opacity-0 group-hover:opacity-100 transition-opacity flex-shrink-0" title="Удалить">
          <Trash2 className="w-3 h-3" />
        </button>
      </div>
      {expanded && children}
    </div>
  );
}
