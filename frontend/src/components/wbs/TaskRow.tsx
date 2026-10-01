import { useState } from "react";
import { Pencil, Trash2, Copy, ArrowRight, GripVertical } from "lucide-react";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { Button } from "./ui/button";
import { formatCurrency, calculateTaskCost } from "@/domain/wbs/calculations";
import { TaskDialog } from "./TaskDialog";
import type { WBSTask } from "@/domain/wbs/types";
import { wbsFetch } from "./wbs-api";

interface TaskRowProps {
  task: WBSTask;
  taskIndex: number;
  storyIndex: number;
  epicIndex: number;
  phaseIndex: number;
  currency: string;
  onRefresh: () => void;
  canViewFinancials: boolean;
}

const impactChipClass: Record<string, string> = {
  critical: "bg-red-50 text-red-600",
  high:     "bg-orange-50 text-orange-600",
  medium:   "bg-yellow-50 text-yellow-700",
  low:      "bg-blue-50 text-blue-600",
};

export function TaskRow({ task, taskIndex, storyIndex, epicIndex, phaseIndex, currency, onRefresh, canViewFinancials }: TaskRowProps) {
  const [editDialogOpen, setEditDialogOpen] = useState(false);
  const cost = calculateTaskCost(task as Parameters<typeof calculateTaskCost>[0]);
  const risks = task.risks ?? [];

  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: `task-${task.id}`,
  });

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.4 : 1,
  };

  const handleDelete = async () => {
    if (!confirm(`Удалить задачу "${task.name}"?`)) return;
    await wbsFetch(`/api/tasks/${task.id}`, { method: "DELETE" });
    onRefresh();
  };

  const handleClone = async () => {
    await wbsFetch(`/api/tasks/${task.id}/clone`, { method: "POST" });
    onRefresh();
  };

  return (
    <div
      ref={setNodeRef}
      style={style}
      className="flex items-center gap-2 px-4 py-1.5 bg-gray-50 hover:bg-gray-100 transition-colors border-t border-gray-200 border-l-2 border-l-gray-300 group"
    >
      <button
        className="text-gray-200 hover:text-gray-400 cursor-grab active:cursor-grabbing touch-none"
        {...attributes}
        {...listeners}
        title="Перетащить"
      >
        <GripVertical className="h-3.5 w-3.5" />
      </button>

      <div className="w-16 shrink-0" /> {/* extra indent vs story */}

      <span className="text-xs font-mono text-gray-200 w-12 shrink-0">
        {phaseIndex + 1}.{epicIndex + 1}.{storyIndex + 1}.{taskIndex + 1}
      </span>

      <div className="flex-1 min-w-0">
        <div className="flex items-center gap-1.5 flex-wrap">
          <span className="text-sm text-gray-500 truncate">{task.name}</span>
          {task.predecessor && (
            <span className="text-xs text-gray-400 flex items-center gap-0.5 shrink-0">
              <ArrowRight className="h-3 w-3" />
              {task.predecessor.name}
            </span>
          )}
          {risks.map((r) => (
            <span
              key={r.id}
              className={`text-xs px-1.5 py-0.5 rounded-full shrink-0 ${impactChipClass[r.impact] ?? "bg-gray-100 text-gray-500"}`}
              title={r.description ?? r.title}
            >
              {r.title}
            </span>
          ))}
        </div>
      </div>

      <div className="flex items-center gap-4 text-xs shrink-0">
        <span className="text-gray-500 bg-gray-100 px-1.5 py-0.5 rounded">{task.role.labelRu ?? task.role.name}</span>
        <span className="text-gray-500 w-12 text-right">{task.estimatedHours}ч</span>
        {canViewFinancials && (
          <span className="text-gray-400 w-20 text-right">{cost.rate.toLocaleString("ru-RU")} ₽/ч</span>
        )}
        {cost.riskMultiplier > 1 && (
          <span className="px-1.5 py-0.5 rounded text-xs font-mono text-orange-600 bg-orange-50">
            ×{cost.riskMultiplier.toFixed(2)}
          </span>
        )}
        {canViewFinancials ? (
          <span className="font-medium text-gray-700 w-20 text-right">
            {formatCurrency(cost.adjustedCost, currency)}
          </span>
        ) : (
          <span className="text-gray-400 w-20 text-right">
            ~{Math.round(task.estimatedHours * cost.riskMultiplier)}ч
          </span>
        )}
      </div>

      <div className="flex items-center gap-1 ml-1 opacity-0 group-hover:opacity-100 transition-opacity">
        <Button size="icon" variant="ghost" className="h-6 w-6" onClick={() => setEditDialogOpen(true)} title="Редактировать">
          <Pencil className="h-3 w-3" />
        </Button>
        <Button size="icon" variant="ghost" className="h-6 w-6" onClick={handleClone} title="Клонировать задачу">
          <Copy className="h-3 w-3" />
        </Button>
        <Button size="icon" variant="ghost" className="h-6 w-6 hover:text-red-500" onClick={handleDelete} title="Удалить задачу">
          <Trash2 className="h-3 w-3" />
        </Button>
      </div>

      <TaskDialog
        open={editDialogOpen}
        onClose={() => setEditDialogOpen(false)}
        storyId={task.storyId}
        task={task}
        onSaved={onRefresh}
        nextOrderIndex={task.orderIndex}
      />
    </div>
  );
}
