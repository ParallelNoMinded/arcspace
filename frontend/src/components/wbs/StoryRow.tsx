import { SelectBox } from "./selection";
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
import { useEstimateMode } from "./estimate-mode";
import { useWBSReadOnly } from "./readonly";
import { estimateStory, formatHours } from "@/domain/wbs/estimate";

interface StoryRowProps {
  story: WBSStory;
  storyIndex: number;
  epicIndex: number;
  phaseIndex: number;
  currency: string;
  onRefresh: () => void;
  canViewFinancials: boolean;
}

// Сложность истории — бейджи ArcSpace (.badge-*): от зелёного XS до красного XL.
const complexityColors: Record<string, string> = {
  XS: "badge-success",
  S: "badge-info",
  M: "badge-neutral",
  L: "badge-warning",
  XL: "badge-danger",
};

export function StoryRow({ story, storyIndex, epicIndex, phaseIndex, currency, onRefresh, canViewFinancials }: StoryRowProps) {
  const readOnly = useWBSReadOnly();
  const [expanded, setExpanded] = useState(true);
  const [taskDialogOpen, setTaskDialogOpen] = useState(false);
  const [editDialogOpen, setEditDialogOpen] = useState(false);

  // Итоги — по выбранной оценке, без задач, ждущих решения по риску (ADR-027).
  const estimateMode = useEstimateMode();
  const totals = calculateStoryTotals(estimateStory(story, estimateMode) as Parameters<typeof calculateStoryTotals>[0]);
  const tasks = [...(story.tasks ?? [])].sort((a, b) => a.orderIndex - b.orderIndex);

  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    disabled: readOnly,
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
    <div ref={setNodeRef} style={style} className="border-t border-subtle">
      {/* Story row */}
      <div className="group flex items-center gap-2 pl-2 pr-3 py-1.5 hover:bg-[var(--hover-row)] transition-colors">
        {!readOnly && (
          <button
            className="text-[var(--text-muted)] opacity-30 hover:opacity-100 cursor-grab active:cursor-grabbing touch-none"
            {...attributes}
            {...listeners}
            title="Перетащить"
          >
            <GripVertical className="h-3.5 w-3.5" />
          </button>
        )}

        <SelectBox kind="story" id={story.id} name={story.name} />
        <div className="w-7 shrink-0" />
        <button onClick={() => setExpanded(!expanded)} className="text-[var(--text-muted)] hover:text-[var(--text-primary)] cursor-pointer">
          {expanded ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />}
        </button>

        <span className="text-[11.25px] font-mono text-muted w-12 shrink-0">
          {phaseIndex + 1}.{epicIndex + 1}.{storyIndex + 1}
        </span>

        <button onClick={() => setExpanded(!expanded)} className="flex-1 text-left min-w-0 cursor-pointer">
          <div className="flex items-center gap-2 text-[13.75px] text-primary">
            <span className="truncate">{story.name}</span>
            <RiskMultiplierBadge risks={story.risks ?? []} />
            {story.complexityLabel && (
              <span className={`badge font-mono leading-none ${complexityColors[story.complexityLabel] ?? "badge-neutral"}`}>
                {story.complexityLabel}
              </span>
            )}
          </div>
          {story.acceptanceCriteria && (
            <p className="text-[12px] text-muted truncate mt-0.5">
              <span className="font-mono uppercase tracking-wider text-[10.5px]">Критерии:</span> {story.acceptanceCriteria}
            </p>
          )}
        </button>

        <div className="flex items-center gap-5 font-mono text-[12px] shrink-0">
          <span className="text-muted w-16 text-right">{formatHours(totals.totalHours)}ч</span>
          {canViewFinancials && <span className="text-secondary w-28 text-right">{formatCurrency(totals.totalCost, currency)}</span>}
        </div>

        <div className="flex items-center gap-0.5 ml-2 shrink-0 w-[150px] justify-end opacity-0 group-hover:opacity-100 focus-within:opacity-100 transition-opacity">
{!readOnly && (<>
          <Button size="icon" variant="ghost" className="h-6 w-6" onClick={() => setTaskDialogOpen(true)} title="Добавить задачу">
            <Plus className="h-3 w-3" />
          </Button>
          <Button size="icon" variant="ghost" className="h-6 w-6" onClick={() => setEditDialogOpen(true)} title="Редактировать">
            <Pencil className="h-3 w-3" />
          </Button>
          <Button size="icon" variant="ghost" className="h-6 w-6" onClick={handleClone} title="Клонировать историю">
            <Copy className="h-3 w-3" />
          </Button>
          <Button size="icon" variant="ghost" className="h-6 w-6 hover:text-[var(--danger)] hover:bg-[var(--danger-bg)]" onClick={handleDelete} title="Удалить историю">
            <Trash2 className="h-3 w-3" />
          </Button>
        </>)}
</div>
      </div>

      {/* Tasks */}
      {expanded && (
        <div ref={setTaskDropRef} className={isTaskDropOver ? "ring-2 ring-[color:var(--accent)] ring-inset" : ""}>
          {tasks.length === 0 ? (
            <div className="pl-32 pr-4 py-1.5 text-[12px] font-mono text-muted border-t border-subtle">
              Нет задач.{" "}
              <button onClick={() => setTaskDialogOpen(true)} className="text-[var(--accent)] hover:underline cursor-pointer">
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
