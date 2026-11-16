import { SelectBox } from "./selection";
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
import { useEstimateMode } from "./estimate-mode";
import { useWBSReadOnly } from "./readonly";
import { estimateEpic, formatHours } from "@/domain/wbs/estimate";

interface EpicRowProps {
  epic: WBSEpic;
  epicIndex: number;
  phaseIndex: number;
  currency: string;
  onRefresh: () => void;
  canViewFinancials: boolean;
}

export function EpicRow({ epic, epicIndex, phaseIndex, currency, onRefresh, canViewFinancials }: EpicRowProps) {
  const readOnly = useWBSReadOnly();
  const [expanded, setExpanded] = useState(true);
  const [storyDialogOpen, setStoryDialogOpen] = useState(false);
  const [editDialogOpen, setEditDialogOpen] = useState(false);
  const [copyDialogOpen, setCopyDialogOpen] = useState(false);

  // Итоги — по выбранной оценке, без задач, ждущих решения по риску (ADR-027).
  const estimateMode = useEstimateMode();
  const totals = calculateEpicTotals(estimateEpic(epic, estimateMode) as Parameters<typeof calculateEpicTotals>[0]);
  const stories = [...(epic.stories ?? [])].sort((a, b) => a.orderIndex - b.orderIndex);

  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    disabled: readOnly,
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
    <div ref={setNodeRef} style={style} className="border-t border-subtle">
      {/* Epic row */}
      <div className="group flex items-center gap-2 pl-2 pr-3 py-2 bg-[color-mix(in_srgb,var(--text-primary)_3%,var(--bg-panel))] hover:bg-[color-mix(in_srgb,var(--text-primary)_6%,var(--bg-panel))] transition-colors">
        {!readOnly && (
          <button
            className="text-[var(--text-muted)] opacity-40 hover:opacity-100 cursor-grab active:cursor-grabbing touch-none"
            {...attributes}
            {...listeners}
            title="Перетащить"
          >
            <GripVertical className="h-3.5 w-3.5" />
          </button>
        )}

        <SelectBox kind="epic" id={epic.id} name={epic.name} />
        <div className="w-3 shrink-0" />
        <button onClick={() => setExpanded(!expanded)} className="text-[var(--text-muted)] hover:text-[var(--text-primary)] cursor-pointer">
          {expanded ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
        </button>

        <span className="text-[11.25px] font-mono text-muted w-10 shrink-0">
          {phaseIndex + 1}.{epicIndex + 1}
        </span>

        <button onClick={() => setExpanded(!expanded)} className="flex-1 min-w-0 text-left text-[13.75px] font-medium text-primary flex items-center gap-2 cursor-pointer">
          <span className="truncate">{epic.name}</span>
          <RiskMultiplierBadge risks={epic.risks ?? []} />
        </button>

        <div className="flex items-center gap-5 font-mono text-[12px] shrink-0">
          <span className="text-secondary w-16 text-right">{formatHours(totals.totalHours)}ч</span>
          {canViewFinancials && <span className="font-semibold text-primary w-28 text-right">{formatCurrency(totals.totalCost, currency)}</span>}
        </div>

        <div className="flex items-center gap-0.5 ml-2 shrink-0 w-[150px] justify-end opacity-60 group-hover:opacity-100 transition-opacity">
{!readOnly && (<>
          <Button size="icon" variant="ghost" className="h-6 w-6" onClick={() => setStoryDialogOpen(true)} title="Добавить историю">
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
          <Button size="icon" variant="ghost" className="h-6 w-6 hover:text-[var(--danger)] hover:bg-[var(--danger-bg)]" onClick={handleDelete} title="Удалить эпик">
            <Trash2 className="h-3 w-3" />
          </Button>
        </>)}
</div>
      </div>

      {/* Stories */}
      {expanded && (
        <div ref={setStoryDropRef} className={isStoryDropOver ? "ring-2 ring-[color:var(--accent)] ring-inset" : ""}>
          {stories.length === 0 ? (
            <div className="pl-24 pr-4 py-2 text-[12px] font-mono text-muted border-t border-subtle">
              Нет историй.{" "}
              <button onClick={() => setStoryDialogOpen(true)} className="text-[var(--accent)] hover:underline cursor-pointer">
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
