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

interface PhaseRowProps {
  phase: WBSPhase;
  phaseIndex: number;
  currency: string;
  projectId: string;
  onRefresh: () => void;
  canViewFinancials: boolean;
}

export function PhaseRow({ phase, phaseIndex, currency, projectId, onRefresh, canViewFinancials }: PhaseRowProps) {
  const [expanded, setExpanded] = useState(true);
  const [epicDialogOpen, setEpicDialogOpen] = useState(false);
  const [editDialogOpen, setEditDialogOpen] = useState(false);
  const [copyDialogOpen, setCopyDialogOpen] = useState(false);

  const totals = calculatePhaseTotals(phase as Parameters<typeof calculatePhaseTotals>[0]);
  const epics = [...(phase.epics ?? [])].sort((a, b) => a.orderIndex - b.orderIndex);

  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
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
    <div ref={setNodeRef} style={style} className="border rounded-lg bg-white overflow-hidden">
      {/* Phase header */}
      <div ref={setHeaderDropRef} className={`flex items-center gap-2 px-4 py-3 bg-gray-900 text-white${isHeaderOver ? " ring-2 ring-blue-400 ring-inset" : ""}`}>
        <button
          className="text-gray-500 hover:text-gray-300 cursor-grab active:cursor-grabbing touch-none"
          {...attributes}
          {...listeners}
          title="Перетащить"
        >
          <GripVertical className="h-4 w-4" />
        </button>

        <button onClick={() => setExpanded(!expanded)} className="flex items-center gap-1 text-gray-300 hover:text-white">
          {expanded ? <ChevronDown className="h-4 w-4" /> : <ChevronRight className="h-4 w-4" />}
        </button>

        <span className="text-xs font-mono text-gray-400 w-6 shrink-0">{phaseIndex + 1}</span>

        <button onClick={() => setExpanded(!expanded)} className="flex-1 text-left font-medium flex items-center gap-2">
          {phase.name}
        </button>

        <div className="flex items-center gap-5 text-sm">
          <RiskMultiplierBadge risks={(phase as WBSPhase).risks ?? []} className="opacity-90" />
          <span className="text-gray-400">{totals.totalHours.toLocaleString()}h</span>
          {canViewFinancials && <span className="font-medium">{formatCurrency(totals.totalCost, currency)}</span>}
        </div>

        <div className="flex items-center gap-1 ml-2">
          <Button size="icon" variant="ghost" className="h-7 w-7 text-gray-300 hover:text-white hover:bg-gray-700"
            onClick={() => setEpicDialogOpen(true)} title="Добавить эпик">
            <Plus className="h-3.5 w-3.5" />
          </Button>
          <Button size="icon" variant="ghost" className="h-7 w-7 text-gray-300 hover:text-white hover:bg-gray-700"
            onClick={() => setEditDialogOpen(true)} title="Редактировать">
            <Pencil className="h-3.5 w-3.5" />
          </Button>
          <Button size="icon" variant="ghost" className="h-7 w-7 text-gray-300 hover:text-white hover:bg-gray-700"
            onClick={handleClone} title="Клонировать фазу">
            <Copy className="h-3.5 w-3.5" />
          </Button>
          <Button size="icon" variant="ghost" className="h-7 w-7 text-gray-300 hover:text-white hover:bg-gray-700"
            onClick={() => setCopyDialogOpen(true)} title="Скопировать в другой проект">
            <ArrowRightFromLine className="h-3.5 w-3.5" />
          </Button>
          <Button size="icon" variant="ghost" className="h-7 w-7 text-gray-300 hover:text-red-400 hover:bg-gray-700"
            onClick={handleDelete} title="Удалить фазу">
            <Trash2 className="h-3.5 w-3.5" />
          </Button>
        </div>
      </div>

      {/* Epics */}
      {expanded && (
        <div ref={setEpicDropRef} className={`divide-y${isEpicDropOver ? " ring-2 ring-blue-300 ring-inset rounded-b" : ""}`}>
          {epics.length === 0 ? (
            <div className="px-8 py-4 text-sm text-gray-400">
              Нет эпиков.{" "}
              <button onClick={() => setEpicDialogOpen(true)} className="text-blue-500 hover:underline">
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
