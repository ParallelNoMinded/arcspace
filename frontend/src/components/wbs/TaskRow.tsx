import type { WBSTask } from "../../types";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { GripVertical, Pencil, Trash2, Clock, Coins } from "lucide-react";
import { calculateTaskCost } from "../../domain/calculations";
import { ROLE_MAP } from "../../domain/roles";

interface TaskRowProps {
  task: WBSTask;
  onEdit: () => void;
  onDelete: () => void;
}

export function TaskRow({ task, onEdit, onDelete }: TaskRowProps) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: task.id,
    data: { type: "task", storyId: task.storyId },
  });

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.4 : 1,
  };

  const role = task.roleName ? ROLE_MAP.get(task.roleName) : undefined;
  const roleLabel = role?.labelRu ?? task.roleName ?? "";
  const cost = calculateTaskCost(task);

  return (
    <div ref={setNodeRef} style={style} className="select-none">
      <div className="flex items-center gap-1.5 py-1 pl-16 pr-2 border-b border-panel/20 hover:bg-elevated/20 group">
        <button {...attributes} {...listeners} className="p-0.5 text-muted hover:text-primary cursor-grab active:cursor-grabbing flex-shrink-0">
          <GripVertical className="w-2.5 h-2.5" />
        </button>
        <span className="text-[12.5px] font-mono text-muted w-14 flex-shrink-0">Задача</span>
        <span className="text-[12.5px] font-mono text-secondary truncate flex-1">{task.name || <span className="text-muted italic">без названия</span>}</span>
        {roleLabel ? (
          <span className="text-[11.25px] font-mono px-1.5 rounded bg-blue-900/30 text-blue-400 flex-shrink-0">{roleLabel}</span>
        ) : (
          <span className="text-[11.25px] font-mono px-1.5 rounded bg-elevated border border-subtle text-muted flex-shrink-0 italic">без роли</span>
        )}
        {task.normId && (
          <span className="text-[11.25px] font-mono px-1.5 rounded bg-amber-900/40 text-amber-400 flex-shrink-0" title={task.normTitle ? `Норматив: ${task.normTitle}` : "Взято из норматива"}>
            NORM {task.normId}
          </span>
        )}
        <span className="text-[11.25px] font-mono text-muted flex items-center gap-0.5 flex-shrink-0" title={`${task.estimatedHours ?? 0} ч`}>
          <Clock className="w-2.5 h-2.5" />
          {task.estimatedHours ?? 0}
        </span>
        <span className="text-[11.25px] font-mono text-emerald-400 flex items-center gap-0.5 flex-shrink-0" title={`${cost.toLocaleString("ru-RU")} ₽`}>
          <Coins className="w-2.5 h-2.5" />
          {cost.toLocaleString("ru-RU")}
        </span>
        <button onClick={onEdit} className="p-0.5 text-muted hover:text-cyan-300 opacity-0 group-hover:opacity-100 transition-opacity flex-shrink-0" title="Редактировать">
          <Pencil className="w-3 h-3" />
        </button>
        <button onClick={onDelete} className="p-0.5 text-muted hover:text-red-400 opacity-0 group-hover:opacity-100 transition-opacity flex-shrink-0" title="Удалить">
          <Trash2 className="w-3 h-3" />
        </button>
      </div>
    </div>
  );
}
