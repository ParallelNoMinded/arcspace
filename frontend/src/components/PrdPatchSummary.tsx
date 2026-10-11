import { GitBranch } from "lucide-react";
import type { PrdPatch } from "../types";

// Итог патча новой версии PRD от базового проекта (ADR-043).

export function prdPatchLine(p: PrdPatch): string {
  if (p.unchanged) return "требования не изменились — артефакты базового проекта сохранены";
  return `+${p.addedCount} / −${p.removedCount} требований · сохранено ${p.keptStories} стори и ${p.keptTasks} задач`;
}

/** Строка в шапке проекта: «Новая версия PRD: …» и ссылка на подробности. */
export function PrdPatchBadge({ patch, onDetails }: { patch: PrdPatch; onDetails?: () => void }) {
  return (
    <div className="flex items-center gap-2 text-[12px] font-mono text-cyan-300 min-w-0" data-testid="prd-patch-badge">
      <GitBranch className="w-3.5 h-3.5 shrink-0" aria-hidden />
      <span className="truncate">Новая версия PRD: {prdPatchLine(patch)}</span>
      {onDetails && !patch.unchanged && (
        <button onClick={onDetails} className="underline hover:text-accent shrink-0">
          что изменилось
        </button>
      )}
    </div>
  );
}

function PatchList({ title, items, cls }: { title: string; items?: string[]; cls: string }) {
  if (!items || items.length === 0) return null;
  return (
    <div className="flex flex-col gap-1">
      <div className="text-[11px] font-mono uppercase tracking-wider text-muted">{title}</div>
      {items.map((x, i) => (
        <div key={i} className={`text-[12px] font-mono ${cls}`}>
          {x}
        </div>
      ))}
    </div>
  );
}

/** Подробности патча: добавленные и удалённые требования. */
export function PrdPatchDetails({ patch }: { patch: PrdPatch }) {
  const hiddenAdded = patch.addedCount - (patch.added?.length ?? 0);
  const hiddenRemoved = patch.removedCount - (patch.removed?.length ?? 0);
  return (
    <div className="rounded-xl border border-cyan-800/40 bg-cyan-950/10 p-3 flex flex-col gap-3">
      <PrdPatchBadge patch={patch} />
      <PatchList title={`Добавлено (${patch.addedCount})`} items={patch.added} cls="text-emerald-400" />
      {hiddenAdded > 0 && <div className="text-[11px] font-mono text-muted">…и ещё {hiddenAdded}</div>}
      <PatchList title={`Удалено (${patch.removedCount})`} items={patch.removed} cls="text-red-400 line-through" />
      {hiddenRemoved > 0 && <div className="text-[11px] font-mono text-muted">…и ещё {hiddenRemoved}</div>}
    </div>
  );
}
