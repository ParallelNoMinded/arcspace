import type { WBSStoryTree } from "../../types";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { GripVertical, ChevronRight, ChevronDown, Plus, Pencil, Trash2 } from "lucide-react";

interface StoryRowProps {
  story: WBSStoryTree;
  expanded: boolean;
  onToggle: () => void;
  onAddTask: () => void;
  onEdit: () => void;
  onDelete: () => void;
  children?: React.ReactNode;
}

export function StoryRow({ story, expanded, onToggle, onAddTask, onEdit, onDelete, children }: StoryRowProps) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: story.id,
    data: { type: "story", epicId: story.epicId },
  });

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.4 : 1,
  };

  const taskCount = story.tasks.length;

  return (
    <div ref={setNodeRef} style={style} className="select-none">
      <div className="flex items-center gap-1.5 py-1.5 pl-11 pr-2 border-b border-panel/30 hover:bg-elevated/20 group">
        <button {...attributes} {...listeners} className="p-0.5 text-muted hover:text-primary cursor-grab active:cursor-grabbing flex-shrink-0">
          <GripVertical className="w-3 h-3" />
        </button>
        <button onClick={onToggle} className="p-0.5 text-muted hover:text-primary flex-shrink-0">
          {expanded ? <ChevronDown className="w-2.5 h-2.5" /> : <ChevronRight className="w-2.5 h-2.5" />}
        </button>
        <span className="text-[11.25px] font-mono text-muted w-14 flex-shrink-0">История</span>
        <span className="text-[12.5px] font-mono text-primary truncate flex-1">{story.name || <span className="text-muted italic">без названия</span>}</span>
        {story.complexityLabel && (
          <span className="text-[11.25px] font-mono px-1 rounded bg-amber-900/30 text-amber-400 flex-shrink-0">{story.complexityLabel}</span>
        )}
        {taskCount > 0 && <span className="text-[11.25px] font-mono text-muted whitespace-nowrap">{taskCount} задач</span>}
        <button onClick={onAddTask} className="p-0.5 text-muted hover:text-emerald-400 opacity-0 group-hover:opacity-100 transition-opacity flex-shrink-0" title="Добавить задачу">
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
