import { SelectBox } from "./selection";
import { useState } from "react";
import { Pencil, Trash2, Copy, ArrowRight, GripVertical, AlertTriangle, CheckCircle2 } from "lucide-react";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { Button } from "./ui/button";
import { formatCurrency, calculateTaskCost } from "@/domain/wbs/calculations";
import { TaskDialog } from "./TaskDialog";
import type { WBSTask } from "@/domain/wbs/types";
import { wbsFetch } from "./wbs-api";
import { EstimateHours } from "./EstimatePopover";
import { useEstimateMode } from "./estimate-mode";
import { useWBSReadOnly } from "./readonly";
import { estimateTask, isPendingNorm, formatHours } from "@/domain/wbs/estimate";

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

// Риски задачи — бейджи ArcSpace по уровню влияния.
const impactChipClass: Record<string, string> = {
  critical: "badge-danger",
  high:     "badge-warning",
  medium:   "badge-warning",
  low:      "badge-info",
};

export function TaskRow({ task, taskIndex, storyIndex, epicIndex, phaseIndex, currency, onRefresh, canViewFinancials }: TaskRowProps) {
  const readOnly = useWBSReadOnly();
  const [editDialogOpen, setEditDialogOpen] = useState(false);
  const mode = useEstimateMode();
  // Часы и стоимость — по выбранной оценке (Полная / AI, ADR-027).
  const counted = estimateTask(task, mode);
  const cost = calculateTaskCost(counted as Parameters<typeof calculateTaskCost>[0]);
  const pending = isPendingNorm(task);
  const risks = task.risks ?? [];

  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    disabled: readOnly,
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
      className="group flex items-center gap-2 pl-2 pr-3 py-1.5 border-t border-subtle bg-[color-mix(in_srgb,var(--text-primary)_1.5%,var(--bg-panel))] hover:bg-[var(--hover-row)] transition-colors"
    >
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

      <SelectBox kind="task" id={task.id} name={task.name} />
      <div className="w-14 shrink-0 self-stretch border-r border-subtle" /> {/* extra indent vs story */}

      <span className="text-[11.25px] font-mono text-muted w-14 shrink-0 pl-1">
        {phaseIndex + 1}.{epicIndex + 1}.{storyIndex + 1}.{taskIndex + 1}
      </span>

      <div className="flex-1 min-w-0">
        <div className="flex items-center gap-1.5 flex-wrap">
          <span className="text-[13px] text-secondary truncate">{task.name}</span>
          {task.mlRef && (
            <span className="text-[10.5px] shrink-0 rounded bg-[var(--accent)]/15 px-1.5 py-0.5 text-[var(--accent)]"
              title={`Из ML Delivery Pipeline: ${task.mlRef}${task.mlBasis === "draft" ? ". Основано на непроверенных документах" : ""}`}>
              ML Delivery Pipeline{task.mlBasis === "draft" ? " · черновик" : ""}
            </span>
          )}
          {task.predecessor && (
            <span className="text-[11.25px] font-mono text-muted flex items-center gap-0.5 shrink-0">
              <ArrowRight className="h-3 w-3" />
              {task.predecessor.name}
            </span>
          )}
          {pending && (
            <span
              className="badge badge-warning leading-none shrink-0 whitespace-nowrap"
              title="Норматива нет: задача не входит в итоги, пока риск не подтверждён во вкладке «Риски»"
            >
              <AlertTriangle className="inline h-3 w-3 mr-1 align-[-2px]" />Риск: нет норматива
            </span>
          )}
          {task.normRisk === "confirmed" && (
            <span
              className="badge badge-neutral leading-none shrink-0 whitespace-nowrap"
              title="Работа без норматива, риск подтверждён — входит в итоги"
            >
              <CheckCircle2 className="inline h-3 w-3 mr-1 align-[-2px] text-success" />без норматива · подтверждено
            </span>
          )}
          {risks.map((r) => (
            <span
              key={r.id}
              className={`badge leading-none shrink-0 ${impactChipClass[r.impact] ?? "badge-neutral"}`}
              title={r.description ?? r.title}
            >
              {r.title}
            </span>
          ))}
        </div>
      </div>

      <div className="flex items-center gap-4 font-mono text-[12px] shrink-0">
        <span className="badge badge-neutral leading-none">{task.role.labelRu ?? task.role.name}</span>
        <span className="text-secondary w-16 text-right">
          <EstimateHours info={task} mode={mode} label={task.name} />
        </span>
        {canViewFinancials && (
          <span className="text-muted w-20 text-right">{cost.rate.toLocaleString("ru-RU")} ₽/ч</span>
        )}
        {cost.riskMultiplier > 1 && (
          <span className="badge badge-warning leading-none">
            ×{cost.riskMultiplier.toFixed(2)}
          </span>
        )}
        {canViewFinancials ? (
          <span
            className={`w-28 text-right ${pending ? "text-muted line-through decoration-[var(--warning)]" : "text-primary"}`}
            title={pending ? "Не входит в итоги до подтверждения риска" : undefined}
          >
            {formatCurrency(cost.adjustedCost, currency)}
          </span>
        ) : (
          <span className={`text-muted w-28 text-right ${pending ? "line-through decoration-[var(--warning)]" : ""}`}>
            ~{formatHours(counted.estimatedHours * cost.riskMultiplier)}ч
          </span>
        )}
      </div>

      <div className="flex items-center gap-0.5 ml-2 shrink-0 w-[150px] justify-end opacity-0 group-hover:opacity-100 focus-within:opacity-100 transition-opacity">
{!readOnly && (<>
        <Button size="icon" variant="ghost" className="h-6 w-6" onClick={() => setEditDialogOpen(true)} title="Редактировать">
          <Pencil className="h-3 w-3" />
        </Button>
        <Button size="icon" variant="ghost" className="h-6 w-6" onClick={handleClone} title="Клонировать задачу">
          <Copy className="h-3 w-3" />
        </Button>
        <Button size="icon" variant="ghost" className="h-6 w-6 hover:text-[var(--danger)] hover:bg-[var(--danger-bg)]" onClick={handleDelete} title="Удалить задачу">
          <Trash2 className="h-3 w-3" />
        </Button>
      </>)}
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
