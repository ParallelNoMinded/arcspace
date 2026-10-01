import { memo } from "react";
import { ChevronDown, ChevronRight, FolderClosed, Target, BookOpen, CheckSquare, AlertTriangle, MoreHorizontal } from "lucide-react";
import type { OutlineNode } from "./outline-tree";

const TYPE_ICON = {
  phase: FolderClosed,
  epic: Target,
  story: BookOpen,
  task: CheckSquare,
} as const;

const TYPE_COLOR = {
  phase: "text-blue-700 bg-blue-50",
  epic: "text-gray-700 bg-gray-50",
  story: "text-emerald-700 bg-emerald-50",
  task: "text-gray-600 bg-white",
} as const;

const TYPE_INDENT_PX = 22;

/**
 * Все handler-ы принимают node (или id) первым параметром, а не closure,
 * заранее знающее node. Так в WBSOutlineView эти функции — stable refs через
 * useCallback, и React.memo выше может реально сэкономить ререндеры.
 */
interface OutlineRowProps {
  node: OutlineNode;
  depth: number;
  isFocused: boolean;
  isExpanded: boolean;
  hasChildren: boolean;
  onClick: (id: string) => void;
  onToggleExpand: (id: string) => void;
  onNameChange: (id: string, newName: string) => void;
  onOpenDetail: (id: string) => void;
  onOpenRisks: (id: string) => void;
  /** Регистрирует ref на name-input для focus management извне. */
  registerInputRef: (id: string, el: HTMLInputElement | null) => void;
  onKeyDown: (e: React.KeyboardEvent<HTMLInputElement>, node: OutlineNode) => void;
}

function OutlineRowImpl({
  node,
  depth,
  isFocused,
  isExpanded,
  hasChildren,
  onClick,
  onToggleExpand,
  onNameChange,
  onOpenDetail,
  onOpenRisks,
  registerInputRef,
  onKeyDown,
}: OutlineRowProps) {
  const Icon = TYPE_ICON[node.type];
  const colorClass = TYPE_COLOR[node.type];
  const indentPx = depth * TYPE_INDENT_PX;

  return (
    <div
      className={
        "group flex items-center gap-1 px-2 py-1 border-b border-gray-100 hover:bg-gray-50/60 cursor-text " +
        (isFocused ? "bg-blue-50/70 hover:bg-blue-50/70 outline outline-2 outline-blue-300 outline-offset-[-2px]" : "")
      }
      style={{ paddingLeft: 8 + indentPx }}
      onClick={() => onClick(node.id)}
    >
      {/* Chevron / spacer */}
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          if (hasChildren) onToggleExpand(node.id);
        }}
        className={
          "shrink-0 w-5 h-5 flex items-center justify-center rounded text-gray-400 " +
          (hasChildren ? "hover:bg-gray-200 hover:text-gray-700" : "invisible")
        }
        tabIndex={-1}
        aria-label={isExpanded ? "Свернуть" : "Развернуть"}
      >
        {isExpanded ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
      </button>

      {/* Type icon */}
      <span className={`shrink-0 w-5 h-5 flex items-center justify-center rounded ${colorClass}`}>
        <Icon className="h-3 w-3" />
      </span>

      {/* Name input */}
      <input
        ref={(el) => registerInputRef(node.id, el)}
        value={node.name}
        onChange={(e) => onNameChange(node.id, e.target.value)}
        onKeyDown={(e) => onKeyDown(e, node)}
        onClick={(e) => e.stopPropagation()}
        className={
          "flex-1 min-w-0 bg-transparent border-0 outline-none px-1 py-0.5 text-sm " +
          (node.type === "phase" ? "font-semibold " : "") +
          (node.type === "epic" ? "font-medium " : "") +
          (node.type === "story" ? "italic " : "")
        }
        placeholder={
          node.type === "phase"
            ? "Название фазы"
            : node.type === "epic"
              ? "Название эпика"
              : node.type === "story"
                ? "Название истории"
                : "Название задачи"
        }
      />

      {/* Inline metadata */}
      <InlineMeta node={node} />

      {/* Risks badge */}
      {node.riskCount && node.riskCount > 0 ? (
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onOpenRisks(node.id);
          }}
          className="shrink-0 inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded bg-amber-50 text-amber-700 text-[11px] hover:bg-amber-100"
          title={`Рисков: ${node.riskCount}`}
        >
          <AlertTriangle className="h-3 w-3" />
          {node.riskCount}
        </button>
      ) : null}

      {/* Detail / actions */}
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          onOpenDetail(node.id);
        }}
        className="shrink-0 w-6 h-6 rounded flex items-center justify-center text-gray-400 opacity-0 group-hover:opacity-100 hover:bg-gray-200 hover:text-gray-700"
        tabIndex={-1}
        title="Детали (Alt+D)"
      >
        <MoreHorizontal className="h-3.5 w-3.5" />
      </button>
    </div>
  );
}

/**
 * React.memo с custom comparator: ререндерим строку только если изменились
 * её собственные данные (содержимое node, флаги isFocused/isExpanded/hasChildren)
 * или handler-ы.
 *
 * Без этого setRoots в WBSOutlineView (e.g. из onRiskCountDelta) перерисовывал
 * все 80 OutlineRow синхронно даже когда в самой строке ничего не изменилось —
 * именно это давало UI-«заморозку» после save риска.
 *
 * Сравнение по полям node — поверхностное (для задачи: id, name, type, depth,
 * type-specific fields, riskCount, parentId, orderIndex). Всё остальное —
 * children — не передаётся в строку напрямую, не влияет на её рендер.
 */
export const OutlineRow = memo(OutlineRowImpl, (prev, next) => {
  if (prev.depth !== next.depth) return false;
  if (prev.isFocused !== next.isFocused) return false;
  if (prev.isExpanded !== next.isExpanded) return false;
  if (prev.hasChildren !== next.hasChildren) return false;
  // Handler-ы — reference equality (предполагается стабилизация useCallback)
  if (prev.onClick !== next.onClick) return false;
  if (prev.onToggleExpand !== next.onToggleExpand) return false;
  if (prev.onNameChange !== next.onNameChange) return false;
  if (prev.onOpenDetail !== next.onOpenDetail) return false;
  if (prev.onOpenRisks !== next.onOpenRisks) return false;
  if (prev.registerInputRef !== next.registerInputRef) return false;
  if (prev.onKeyDown !== next.onKeyDown) return false;
  // Сравнение содержимого node по полям, влияющим на рендер
  const a = prev.node;
  const b = next.node;
  return (
    a.id === b.id &&
    a.name === b.name &&
    a.type === b.type &&
    a.riskCount === b.riskCount &&
    a.startDate === b.startDate &&
    a.endDate === b.endDate &&
    a.complexityLabel === b.complexityLabel &&
    a.roleName === b.roleName &&
    a.estimatedHours === b.estimatedHours
  );
});

function InlineMeta({ node }: { node: OutlineNode }) {
  if (node.type === "phase") {
    if (!node.startDate && !node.endDate) return null;
    return (
      <span className="shrink-0 text-[11px] text-gray-500 tabular-nums">
        {node.startDate ?? "—"} → {node.endDate ?? "—"}
      </span>
    );
  }
  if (node.type === "story") {
    if (!node.complexityLabel) return null;
    return (
      <span className="shrink-0 inline-flex items-center px-1.5 py-0.5 rounded bg-emerald-100 text-emerald-800 text-[11px] font-medium">
        {node.complexityLabel}
      </span>
    );
  }
  if (node.type === "task") {
    return (
      <span className="shrink-0 flex items-center gap-1.5">
        {node.roleName && (
          <span className="inline-flex items-center px-1.5 py-0.5 rounded bg-gray-100 text-gray-700 text-[11px]">
            {node.roleName}
          </span>
        )}
        {node.estimatedHours != null && (
          <span className="text-[11px] text-gray-500 tabular-nums">{node.estimatedHours}ч</span>
        )}
      </span>
    );
  }
  return null;
}
