import type { WBSEpicTree } from "../../types";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { GripVertical, ChevronRight, ChevronDown, Plus, Pencil, Trash2 } from "lucide-react";

interface EpicRowProps {
  epic: WBSEpicTree;
  expanded: boolean;
  onToggle: () => void;
  onAddStory: () => void;
  onEdit: () => void;
  onDelete: () => void;
  children?: React.ReactNode;
}

export function EpicRow({ epic, expanded, onToggle, onAddStory, onEdit, onDelete, children }: EpicRowProps) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: epic.id,
    data: { type: "epic", phaseId: epic.phaseId },
  });

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.4 : 1,
  };

  const storyCount = epic.stories.length;

  return (
    <div ref={setNodeRef} style={style} className="select-none">
      <div className="flex items-center gap-1.5 py-1.5 pl-6 pr-2 border-b border-panel/40 hover:bg-elevated/30 group">
        <button {...attributes} {...listeners} className="p-0.5 text-muted hover:text-primary cursor-grab active:cursor-grabbing flex-shrink-0">
          <GripVertical className="w-3 h-3" />
        </button>
        <button onClick={onToggle} className="p-0.5 text-muted hover:text-primary flex-shrink-0">
          {expanded ? <ChevronDown className="w-3 h-3" /> : <ChevronRight className="w-3 h-3" />}
        </button>
        <span className="text-[12.5px] font-mono text-secondary w-8 flex-shrink-0">Эпик</span>
        <span className="text-[13.75px] font-mono text-primary truncate flex-1">{epic.name || <span className="text-muted italic">без названия</span>}</span>
        {storyCount > 0 && <span className="text-[11.25px] font-mono text-muted whitespace-nowrap">{storyCount} историй</span>}
        <button onClick={onAddStory} className="p-0.5 text-muted hover:text-emerald-400 opacity-0 group-hover:opacity-100 transition-opacity flex-shrink-0" title="Добавить историю">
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
