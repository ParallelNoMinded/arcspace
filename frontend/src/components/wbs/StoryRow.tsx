import { useState } from "react";
import { ChevronDown, ChevronRight, Plus, Pencil, Trash2, Copy, GripVertical } from "lucide-react";
import { useSortable } from "@dnd-kit/sortable";
import { useDroppable } from "@dnd-kit/core";
import { CSS } from "@dnd-kit/utilities";
import { SortableContext, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { Button } from "./ui/button";
import { formatCurrency, calculateStoryTotals } from "@/domain/wbs/calculations";
import { TaskRow } from "./TaskRow";
import { TaskDialog } from "./TaskDialog";
import { StoryDialog } from "./StoryDialog";
import { RiskMultiplierBadge } from "./RiskMultiplierBadge";
import type { WBSStory } from "@/domain/wbs/types";
import { wbsFetch } from "./wbs-api";

interface StoryRowProps {
  story: WBSStory;
  storyIndex: number;
  epicIndex: number;
  phaseIndex: number;
  currency: string;
  onRefresh: () => void;
  canViewFinancials: boolean;
}

const complexityColors: Record<string, string> = {
  XS: "bg-green-50 text-green-700 border-green-200",
  S: "bg-blue-50 text-blue-700 border-blue-200",
  M: "bg-yellow-50 text-yellow-700 border-yellow-200",
  L: "bg-orange-50 text-orange-700 border-orange-200",
  XL: "bg-red-50 text-red-700 border-red-200",
};

export function StoryRow({ story, storyIndex, epicIndex, phaseIndex, currency, onRefresh, canViewFinancials }: StoryRowProps) {
  const [expanded, setExpanded] = useState(true);
  const [taskDialogOpen, setTaskDialogOpen] = useState(false);
  const [editDialogOpen, setEditDialogOpen] = useState(false);

  const totals = calculateStoryTotals(story as Parameters<typeof calculateStoryTotals>[0]);
  const tasks = [...(story.tasks ?? [])].sort((a, b) => a.orderIndex - b.orderIndex);

  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: `story-${story.id}`,
  });

  const { setNodeRef: setTaskDropRef, isOver: isTaskDropOver } = useDroppable({
    id: `storydrop-${story.id}`,
  });

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.4 : 1,
  };

  const handleDelete = async () => {
    if (!confirm(`Удалить историю "${story.name}" и все её задачи?`)) return;
    await wbsFetch(`/api/stories/${story.id}`, { method: "DELETE" });
    onRefresh();
  };

  const handleClone = async () => {
    await wbsFetch(`/api/stories/${story.id}/clone`, { method: "POST" });
    onRefresh();
  };

  return (
    <div ref={setNodeRef} style={style} className="border-t border-gray-100">
      {/* Story row */}
      <div className="flex items-center gap-2 px-4 py-2 hover:bg-blue-50/30 transition-colors">
        <button
          className="text-gray-200 hover:text-gray-400 cursor-grab active:cursor-grabbing touch-none"
          {...attributes}
          {...listeners}
          title="Перетащить"
        >
          <GripVertical className="h-3.5 w-3.5" />
        </button>

        <div className="w-6 shrink-0" />
        <button onClick={() => setExpanded(!expanded)} className="text-gray-300 hover:text-gray-500">
          {expanded ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
        </button>

        <span className="text-xs font-mono text-gray-300 w-10 shrink-0">
          {phaseIndex + 1}.{epicIndex + 1}.{storyIndex + 1}
        </span>

        <button onClick={() => setExpanded(!expanded)} className="flex-1 text-left min-w-0">
          <div className="flex items-center gap-1.5 text-sm text-gray-700">
            {story.name}
            <RiskMultiplierBadge risks={story.risks ?? []} />
            {story.complexityLabel && (
              <span className={`text-xs px-1.5 py-0 rounded border ${complexityColors[story.complexityLabel]}`}>
                {story.complexityLabel}
              </span>
            )}
          </div>
          {story.acceptanceCriteria && (
            <p className="text-xs text-gray-400 truncate mt-0.5">
              Критерии: {story.acceptanceCriteria}
            </p>
          )}
        </button>

        <div className="flex items-center gap-5 text-xs text-gray-400">
          <span>{totals.totalHours}ч</span>
          {canViewFinancials && <span className="font-medium text-gray-600">{formatCurrency(totals.totalCost, currency)}</span>}
        </div>

        <Button size="icon" variant="ghost" className="h-6 w-6 ml-1" onClick={() => setTaskDialogOpen(true)} title="Добавить задачу">
          <Plus className="h-3 w-3" />
        </Button>
        <Button size="icon" variant="ghost" className="h-6 w-6" onClick={() => setEditDialogOpen(true)} title="Редактировать">
          <Pencil className="h-3 w-3" />
        </Button>
        <Button size="icon" variant="ghost" className="h-6 w-6" onClick={handleClone} title="Клонировать историю">
          <Copy className="h-3 w-3" />
        </Button>
        <Button size="icon" variant="ghost" className="h-6 w-6 hover:text-red-500" onClick={handleDelete} title="Удалить историю">
          <Trash2 className="h-3 w-3" />
        </Button>
      </div>

      {/* Tasks */}
      {expanded && (
        <div ref={setTaskDropRef} className={isTaskDropOver ? "ring-2 ring-blue-300 ring-inset rounded-b" : ""}>
          {tasks.length === 0 ? (
            <div className="pl-28 pr-4 py-1.5 text-xs text-gray-300">
              Нет задач.{" "}
              <button onClick={() => setTaskDialogOpen(true)} className="text-blue-400 hover:underline">
                Добавить задачу
              </button>
            </div>
          ) : (
            <SortableContext
              items={tasks.map((t) => `task-${t.id}`)}
              strategy={verticalListSortingStrategy}
            >
              {tasks.map((task, taskIdx) => (
                <TaskRow
                  key={task.id}
                  task={task as any}
                  taskIndex={taskIdx}
                  storyIndex={storyIndex}
                  epicIndex={epicIndex}
                  phaseIndex={phaseIndex}
                  currency={currency}
                  onRefresh={onRefresh}
                  canViewFinancials={canViewFinancials}
                />
              ))}
            </SortableContext>
          )}
        </div>
      )}

      <TaskDialog
        open={taskDialogOpen}
        onClose={() => setTaskDialogOpen(false)}
        storyId={story.id}
        onSaved={onRefresh}
        nextOrderIndex={tasks.length}
      />

      <StoryDialog
        open={editDialogOpen}
        onClose={() => setEditDialogOpen(false)}
        epicId={story.epicId}
        story={story}
        onSaved={onRefresh}
        nextOrderIndex={story.orderIndex}
      />
    </div>
  );
}
