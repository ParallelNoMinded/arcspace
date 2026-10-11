import { useState, useEffect } from "react";
import { ChevronDown, ChevronRight, Plus, Pencil, Trash2, Copy, GripVertical, ArrowRightFromLine } from "lucide-react";
import { useSortable } from "@dnd-kit/sortable";
import { useDroppable } from "@dnd-kit/core";
import { CSS } from "@dnd-kit/utilities";
import { SortableContext, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { Button } from "./ui/button";
import { formatCurrency } from "@/domain/wbs/calculations";
import { calculatePhaseTotals } from "@/domain/wbs/calculations";
import { EpicRow } from "./EpicRow";
import { EpicDialog } from "./EpicDialog";
import { PhaseDialog } from "./PhaseDialog";
import { RiskMultiplierBadge } from "./RiskMultiplierBadge";
import { CopyToProjectDialog } from "./CopyToProjectDialog";
import type { WBSPhase } from "@/domain/wbs/types";
import { wbsFetch } from "./wbs-api";
import { useEstimateMode } from "./estimate-mode";
import { useWBSReadOnly } from "./readonly";
import { estimatePhase, formatHours } from "@/domain/wbs/estimate";

interface PhaseRowProps {
  phase: WBSPhase;
  phaseIndex: number;
  currency: string;
  projectId: string;
  onRefresh: () => void;
  canViewFinancials: boolean;
}

export function PhaseRow({ phase, phaseIndex, currency, projectId, onRefresh, canViewFinancials }: PhaseRowProps) {
  const readOnly = useWBSReadOnly();
  const [expanded, setExpanded] = useState(true);
  const [epicDialogOpen, setEpicDialogOpen] = useState(false);
  const [editDialogOpen, setEditDialogOpen] = useState(false);
  const [copyDialogOpen, setCopyDialogOpen] = useState(false);

  // Итоги — по выбранной оценке, без задач, ждущих решения по риску (ADR-027).
  const estimateMode = useEstimateMode();
  const totals = calculatePhaseTotals(estimatePhase(phase, estimateMode) as Parameters<typeof calculatePhaseTotals>[0]);
  const epics = [...(phase.epics ?? [])].sort((a, b) => a.orderIndex - b.orderIndex);

  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    disabled: readOnly,
    id: `phase-${phase.id}`,
  });

  const { setNodeRef: setEpicDropRef, isOver: isEpicDropOver } = useDroppable({
    id: `phasedrop-${phase.id}`,
  });

  const { setNodeRef: setHeaderDropRef, isOver: isHeaderOver } = useDroppable({
    id: `phaseheader-${phase.id}`,
  });

  useEffect(() => {
    if (isHeaderOver) setExpanded(true);
  }, [isHeaderOver]);

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
    opacity: isDragging ? 0.5 : 1,
  };

  const handleDelete = async () => {
    if (!confirm(`Удалить фазу "${phase.name}" и всё её содержимое?`)) return;
    await wbsFetch(`/api/phases/${phase.id}`, { method: "DELETE" });
    onRefresh();
  };

  const handleClone = async () => {
    await wbsFetch(`/api/phases/${phase.id}/clone`, { method: "POST" });
    onRefresh();
  };

  return (
    <div ref={setNodeRef} style={style} className="rounded-lg border border-panel bg-panel overflow-hidden">
      {/* Phase header */}
      <div
        ref={setHeaderDropRef}
        className={`group flex items-center gap-2 pl-2 pr-3 py-2.5 bg-[color-mix(in_srgb,var(--accent)_9%,var(--bg-panel))] border-l-2 border-l-[color:var(--accent)] ${isHeaderOver ? "ring-2 ring-[color:var(--accent)] ring-inset" : ""}`}
      >
        {!readOnly && (
          <button
            className="text-[var(--text-muted)] opacity-50 hover:opacity-100 cursor-grab active:cursor-grabbing touch-none"
            {...attributes}
            {...listeners}
            title="Перетащить"
          >
            <GripVertical className="h-4 w-4" />
          </button>
        )}

        <button onClick={() => setExpanded(!expanded)} className="flex items-center text-[var(--text-muted)] hover:text-[var(--text-primary)] cursor-pointer">
          {expanded ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
        </button>

        <span className="text-[12.5px] font-mono font-bold text-[var(--accent)] w-6 shrink-0">{phaseIndex + 1}</span>

        <button onClick={() => setExpanded(!expanded)} className="flex-1 min-w-0 text-left text-[14px] font-semibold text-heading truncate cursor-pointer">
          {phase.name}
        </button>

        <div className="flex items-center gap-5 font-mono text-[12.5px] shrink-0">
          <RiskMultiplierBadge risks={(phase as WBSPhase).risks ?? []} />
          <span className="text-secondary w-16 text-right">{formatHours(totals.totalHours)}ч</span>
          {canViewFinancials && <span className="font-semibold text-heading w-28 text-right">{formatCurrency(totals.totalCost, currency)}</span>}
        </div>

        <div className="flex items-center justify-end gap-0.5 ml-2 shrink-0 w-[150px]">
{!readOnly && (<>
          <Button size="icon" variant="ghost" onClick={() => setEpicDialogOpen(true)} title="Добавить эпик">
            <Plus className="h-3.5 w-3.5" />
          </Button>
          <Button size="icon" variant="ghost" onClick={() => setEditDialogOpen(true)} title="Редактировать">
            <Pencil className="h-3.5 w-3.5" />
          </Button>
          <Button size="icon" variant="ghost" onClick={handleClone} title="Клонировать фазу">
            <Copy className="h-3.5 w-3.5" />
          </Button>
          <Button size="icon" variant="ghost" onClick={() => setCopyDialogOpen(true)} title="Скопировать в другой проект">
            <ArrowRightFromLine className="h-3.5 w-3.5" />
          </Button>
          <Button size="icon" variant="ghost" className="hover:text-[var(--danger)] hover:bg-[var(--danger-bg)]"
            onClick={handleDelete} title="Удалить фазу">
            <Trash2 className="h-3.5 w-3.5" />
          </Button>
        </>)}
</div>
      </div>

      {/* Epics */}
      {expanded && (
        <div ref={setEpicDropRef} className={isEpicDropOver ? "ring-2 ring-[color:var(--accent)] ring-inset rounded-b-lg" : ""}>
          {epics.length === 0 ? (
            <div className="px-12 py-3 text-[12.5px] font-mono text-muted border-t border-subtle">
              Нет эпиков.{" "}
              <button onClick={() => setEpicDialogOpen(true)} className="text-[var(--accent)] hover:underline cursor-pointer">
                Добавить первый эпик
              </button>
            </div>
          ) : (
            <SortableContext
              items={epics.map((e) => `epic-${e.id}`)}
              strategy={verticalListSortingStrategy}
            >
              {epics.map((epic, epicIdx) => (
                <EpicRow
                  key={epic.id}
                  epic={epic as any}
                  epicIndex={epicIdx}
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

      <EpicDialog
        open={epicDialogOpen}
        onClose={() => setEpicDialogOpen(false)}
        phaseId={phase.id}
        onSaved={onRefresh}
        nextOrderIndex={epics.length}
      />

      <PhaseDialog
        open={editDialogOpen}
        onClose={() => setEditDialogOpen(false)}
        projectId={projectId}
        phase={phase}
        onSaved={onRefresh}
        nextOrderIndex={phase.orderIndex}
      />

      <CopyToProjectDialog
        open={copyDialogOpen}
        onClose={() => setCopyDialogOpen(false)}
        sourceId={phase.id}
        sourceType="phase"
        sourceName={phase.name}
      />
    </div>
  );
}
