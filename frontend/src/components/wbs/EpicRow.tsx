import { useState } from "react";
import { ChevronDown, ChevronRight, Plus, Pencil, Trash2, Copy, GripVertical, ArrowRightFromLine } from "lucide-react";
import { useSortable } from "@dnd-kit/sortable";
import { useDroppable } from "@dnd-kit/core";
import { CSS } from "@dnd-kit/utilities";
import { SortableContext, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { Button } from "./ui/button";
import { formatCurrency, calculateEpicTotals } from "@/domain/wbs/calculations";
import { StoryRow } from "./StoryRow";
import { StoryDialog } from "./StoryDialog";
import { EpicDialog } from "./EpicDialog";
import { RiskMultiplierBadge } from "./RiskMultiplierBadge";
import { CopyToProjectDialog } from "./CopyToProjectDialog";
import type { WBSEpic } from "@/domain/wbs/types";
import { wbsFetch } from "./wbs-api";

interface EpicRowProps {
  epic: WBSEpic;
  epicIndex: number;
  phaseIndex: number;
  currency: string;
  onRefresh: () => void;
  canViewFinancials: boolean;
}

export function EpicRow({ epic, epicIndex, phaseIndex, currency, onRefresh, canViewFinancials }: EpicRowProps) {
  const [expanded, setExpanded] = useState(true);
  const [storyDialogOpen, setStoryDialogOpen] = useState(false);
  const [editDialogOpen, setEditDialogOpen] = useState(false);
  const [copyDialogOpen, setCopyDialogOpen] = useState(false);

  const totals = calculateEpicTotals(epic as Parameters<typeof calculateEpicTotals>[0]);
  const stories = [...(epic.stories ?? [])].sort((a, b) => a.orderIndex - b.orderIndex);

  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: `epic-${epic.id}`,
  });

  const { setNodeRef: setStoryDropRef, isOver: isStoryDropOver } = useDroppable({
    id: `epicdrop-${epic.id}`,
  });

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.4 : 1,
  };

  const handleDelete = async () => {
    if (!confirm(`Удалить эпик "${epic.name}" и всё его содержимое?`)) return;
    await wbsFetch(`/api/epics/${epic.id}`, { method: "DELETE" });
    onRefresh();
  };

  const handleClone = async () => {
    await wbsFetch(`/api/epics/${epic.id}/clone`, { method: "POST" });
    onRefresh();
  };

  return (
    <div ref={setNodeRef} style={style}>
      {/* Epic row */}
      <div className="flex items-center gap-2 px-4 py-2.5 bg-gray-50 hover:bg-gray-100 transition-colors">
        <button
          className="text-gray-300 hover:text-gray-500 cursor-grab active:cursor-grabbing touch-none"
          {...attributes}
          {...listeners}
          title="Перетащить"
        >
          <GripVertical className="h-3.5 w-3.5" />
        </button>

        <div className="w-1 shrink-0" />
        <button onClick={() => setExpanded(!expanded)} className="text-gray-400 hover:text-gray-600">
          {expanded ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
        </button>

        <span className="text-xs font-mono text-gray-400 w-8 shrink-0">
          {phaseIndex + 1}.{epicIndex + 1}
        </span>

        <button onClick={() => setExpanded(!expanded)} className="flex-1 text-left text-sm font-medium text-gray-800 flex items-center gap-1.5">
          {epic.name}
          <RiskMultiplierBadge risks={epic.risks ?? []} />
        </button>

        <div className="flex items-center gap-5 text-xs text-gray-500">
          <span>{totals.totalHours}h</span>
          {canViewFinancials && <span className="font-medium text-gray-700">{formatCurrency(totals.totalCost, currency)}</span>}
        </div>

        <Button size="icon" variant="ghost" className="h-6 w-6 ml-1" onClick={() => setStoryDialogOpen(true)} title="Добавить историю">
          <Plus className="h-3 w-3" />
        </Button>
        <Button size="icon" variant="ghost" className="h-6 w-6" onClick={() => setEditDialogOpen(true)} title="Редактировать">
          <Pencil className="h-3 w-3" />
        </Button>
        <Button size="icon" variant="ghost" className="h-6 w-6" onClick={handleClone} title="Клонировать эпик">
          <Copy className="h-3 w-3" />
        </Button>
        <Button size="icon" variant="ghost" className="h-6 w-6" onClick={() => setCopyDialogOpen(true)} title="Скопировать в другой проект">
          <ArrowRightFromLine className="h-3 w-3" />
        </Button>
        <Button size="icon" variant="ghost" className="h-6 w-6 hover:text-red-500" onClick={handleDelete} title="Удалить эпик">
          <Trash2 className="h-3 w-3" />
        </Button>
      </div>

      {/* Stories */}
      {expanded && (
        <div ref={setStoryDropRef} className={isStoryDropOver ? "ring-2 ring-blue-300 ring-inset rounded-b" : ""}>
          {stories.length === 0 ? (
            <div className="pl-20 pr-4 py-2 text-xs text-gray-400">
              Нет историй.{" "}
              <button onClick={() => setStoryDialogOpen(true)} className="text-blue-500 hover:underline">
                Добавить историю
              </button>
            </div>
          ) : (
            <SortableContext
              items={stories.map((s) => `story-${s.id}`)}
              strategy={verticalListSortingStrategy}
            >
              {stories.map((story, storyIdx) => (
                <StoryRow
                  key={story.id}
                  story={story as any}
                  storyIndex={storyIdx}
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

      <StoryDialog
        open={storyDialogOpen}
        onClose={() => setStoryDialogOpen(false)}
        epicId={epic.id}
        onSaved={onRefresh}
        nextOrderIndex={stories.length}
      />

      <EpicDialog
        open={editDialogOpen}
        onClose={() => setEditDialogOpen(false)}
        phaseId={epic.phaseId}
        epic={epic}
        onSaved={onRefresh}
        nextOrderIndex={epic.orderIndex}
      />

      <CopyToProjectDialog
        open={copyDialogOpen}
        onClose={() => setCopyDialogOpen(false)}
        sourceId={epic.id}
        sourceType="epic"
        sourceName={epic.name}
      />
    </div>
  );
}
