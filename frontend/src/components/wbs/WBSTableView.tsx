import { forwardRef, useCallback, useEffect, useImperativeHandle, useMemo, useRef, useState } from "react";
import { AgGridReact } from "ag-grid-react";
import {
  AllCommunityModule,
  ModuleRegistry,
  type ColDef,
  type CellValueChangedEvent,
  type GridReadyEvent,
  type CellKeyDownEvent,
  type RowClassParams,
  type ValueGetterParams,
  type ValueSetterParams,
  type CellClassParams,
  type ICellRendererParams,
  themeQuartz,
} from "ag-grid-community";
import type { WBSPhase } from "@/domain/wbs/types";
import { RefreshCw } from "lucide-react";
import { wbsFetch } from "./wbs-api";
import { EstimateHours } from "./EstimatePopover";
import { useEstimateMode } from "./estimate-mode";
import { useWBSReadOnly } from "./readonly";
import { formatHours, isPendingNorm, type EstimateMode } from "@/domain/wbs/estimate";
import { trackForMode } from "@/domain/wbs/tracks";
import * as store from "./wbs-store";

ModuleRegistry.registerModules([AllCommunityModule]);

// Тема ag-grid (Theming API) на токенах ArcSpace: значения — CSS-переменные, поэтому
// переключение data-theme dark/light перекрашивает таблицу без пересоздания темы.
const wbsGridTheme = themeQuartz.withParams({
  backgroundColor: "var(--bg-panel)",
  foregroundColor: "var(--text-primary)",
  textColor: "var(--text-primary)",
  accentColor: "var(--accent)",
  borderColor: "var(--border-color)",
  chromeBackgroundColor: "var(--bg-elevated)",
  headerBackgroundColor: "var(--bg-elevated)",
  headerTextColor: "var(--text-muted)",
  headerFontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
  headerFontSize: 11,
  headerFontWeight: 600,
  fontFamily: "inherit",
  fontSize: 13,
  rowBorder: { color: "var(--border-subtle)" },
  columnBorder: { color: "var(--border-subtle)" },
  headerColumnBorder: { color: "var(--border-color)" },
  rowHoverColor: "var(--hover-row)",
  selectedRowBackgroundColor: "var(--accent-bg)",
  oddRowBackgroundColor: "var(--bg-panel)",
  inputFocusBorder: { color: "var(--accent)" },
  wrapperBorderRadius: 8,
  borderRadius: 6,
  spacing: 6,
  browserColorScheme: "inherit",
});

// ─── Custom select editor (native <select> with auto-focus + keyboard nav) ────

const NativeSelectEditor = forwardRef((props: any, ref) => {
  const selectRef = useRef<HTMLSelectElement>(null);

  useEffect(() => {
    // Timeout needed so AG Grid finishes mounting the cell before we steal focus
    const t = setTimeout(() => selectRef.current?.focus(), 0);
    return () => clearTimeout(t);
  }, []);

  useImperativeHandle(ref, () => ({
    getValue: () => selectRef.current?.value ?? props.value,
    isPopup: () => false,
    isCancelAfterEnd: () => false,
  }));

  return (
    <select
      ref={selectRef}
      defaultValue={props.value ?? ""}
      style={{ width: "100%", height: "100%", border: "none", outline: "none", background: "var(--bg-input)", color: "var(--text-primary)", fontSize: "inherit" }}
    >
      {(props.values ?? []).map((v: string) => (
        <option key={v} value={v}>{v || "—"}</option>
      ))}
    </select>
  );
});
NativeSelectEditor.displayName = "NativeSelectEditor";

// ─── Types ────────────────────────────────────────────────────────────────────

type RowType = "phase" | "epic" | "story" | "task";

interface WBSRow {
  id: string;
  type: RowType;
  // Context for creating siblings/children
  phaseId?: string;
  epicId?: string;
  storyId?: string;
  // All possible fields
  name: string;
  description: string | null;
  startDate: string | null;
  endDate: string | null;
  businessValue: string | null;
  assumptions: string | null;
  acceptanceCriteria: string | null;
  constraints: string | null;
  complexityLabel: string | null;
  roleId: string | null;
  roleName: string | null;
  estimatedHours: number | null;
  customRate: number | null;
  // Оценка по нормированию (ADR-027) — только у задач.
  aiHours: number | null;
  normId: string | null;
  normTitle: string | null;
  /** Откуда задача: раздел документа ML Delivery Pipeline (только чтение). */
  mlSource: string | null;
  normScale: number | null;
  estimateRationale: string | null;
  normRisk: "pending" | "confirmed" | null;
  /** Трек задачи: "ai" — AI-разработка (domain/wbs/tracks.ts). */
  track: "ai" | null;
}

const NO_ESTIMATE = {
  aiHours: null, normId: null, normTitle: null, mlSource: null, normScale: null, estimateRationale: null, normRisk: null, track: null,
} as const;

interface Role {
  id: string;
  name: string;
  labelRu: string | null;
  isActive: boolean;
}

// ─── Flatten WBS tree ─────────────────────────────────────────────────────────

function flattenWBS(phases: WBSPhase[]): WBSRow[] {
  const rows: WBSRow[] = [];
  const sorted = [...phases].sort((a, b) => a.orderIndex - b.orderIndex);

  for (const phase of sorted) {
    rows.push({
      id: phase.id, type: "phase", phaseId: phase.id,
      name: phase.name,
      description: phase.description ?? null,
      startDate: phase.startDate ? new Date(phase.startDate).toISOString().slice(0, 10) : null,
      endDate: phase.endDate ? new Date(phase.endDate).toISOString().slice(0, 10) : null,
      businessValue: null, assumptions: null,
      acceptanceCriteria: null, constraints: null, complexityLabel: null,
      roleId: null, roleName: null, estimatedHours: null, customRate: null, ...NO_ESTIMATE,
    });

    const epics = [...(phase.epics ?? [])].sort((a, b) => a.orderIndex - b.orderIndex);
    for (const epic of epics) {
      rows.push({
        id: epic.id, type: "epic", phaseId: phase.id, epicId: epic.id,
        name: epic.name,
        description: epic.description ?? null,
        startDate: null, endDate: null,
        businessValue: epic.businessValue ?? null,
        assumptions: epic.assumptions ?? null,
        acceptanceCriteria: null, constraints: null, complexityLabel: null,
        roleId: null, roleName: null, estimatedHours: null, customRate: null, ...NO_ESTIMATE,
      });

      const stories = [...(epic.stories ?? [])].sort((a, b) => a.orderIndex - b.orderIndex);
      for (const story of stories) {
        rows.push({
          id: story.id, type: "story", phaseId: phase.id, epicId: epic.id, storyId: story.id,
          name: story.name,
          description: story.description ?? null,
          startDate: null, endDate: null, businessValue: null, assumptions: null,
          acceptanceCriteria: story.acceptanceCriteria ?? null,
          constraints: story.constraints ?? null,
          complexityLabel: story.complexityLabel ?? null,
          roleId: null, roleName: null, estimatedHours: null, customRate: null, ...NO_ESTIMATE,
        });

        const tasks = [...(story.tasks ?? [])].sort((a, b) => a.orderIndex - b.orderIndex);
        for (const task of tasks) {
          rows.push({
            id: task.id, type: "task",
            phaseId: phase.id, epicId: epic.id, storyId: story.id,
            name: task.name,
            description: task.description ?? null,
            startDate: null, endDate: null, businessValue: null, assumptions: null,
            acceptanceCriteria: task.acceptanceCriteria ?? null,
            constraints: task.constraints ?? null,
            complexityLabel: null,
            roleId: task.role?.id ?? (task as any).roleId ?? null,
            roleName: task.role?.labelRu ?? task.role?.name ?? null,
            estimatedHours: task.estimatedHours ?? null,
            customRate: null,
            aiHours: typeof task.aiHours === "number" ? task.aiHours : null,
            normId: task.normId ?? null,
            normTitle: task.normTitle ?? null,
            mlSource: task.mlRef ? `ML Delivery Pipeline · ${task.mlRef}${task.mlBasis === "draft" ? " · черновик" : ""}` : null,
            normScale: typeof task.normScale === "number" ? task.normScale : null,
            estimateRationale: task.estimateRationale ?? null,
            normRisk: task.normRisk ?? null,
            track: task.track ?? null,
          });
        }
      }
    }
  }
  return rows;
}

// ─── Optimistic-state helpers ─────────────────────────────────────────────────

/**
 * Вставляет новую строку после последней строки её sibling-группы (того же типа
 * + того же родителя), сохраняя порядок остальных детей. Совпадает с тем, что
 * сделает бек при append-семантике (orderIndex не передан) — после reload юзер увидит её там же.
 *
 * Алгоритм: проходим список, находим последний индекс среди sibling'ов или их
 * descendant'ов (для phase это последний epic/story/task в этой фазе и т.п.).
 * Вставляем после этого индекса.
 */
function insertAfterLastSibling(rows: WBSRow[], newRow: WBSRow): WBSRow[] {
  // Находим последний индекс родителя или его descendant'ов
  let lastIdx = -1;
  if (newRow.type === "phase") {
    // Phase — самый верхний уровень. Просто в конец списка.
    return [...rows, newRow];
  } else if (newRow.type === "epic") {
    // Последний row в этой фазе (включая stories/tasks внутри неё)
    for (let i = 0; i < rows.length; i++) {
      if (rows[i].phaseId === newRow.phaseId) lastIdx = i;
    }
  } else if (newRow.type === "story") {
    // Последний row в этом эпике (включая tasks)
    for (let i = 0; i < rows.length; i++) {
      if (rows[i].epicId === newRow.epicId) lastIdx = i;
    }
  } else if (newRow.type === "task") {
    // Последний task в этой story
    for (let i = 0; i < rows.length; i++) {
      if (rows[i].storyId === newRow.storyId && rows[i].type === "task") lastIdx = i;
    }
    // Если ни одного task'а ещё нет — сразу после story-row
    if (lastIdx === -1) {
      for (let i = 0; i < rows.length; i++) {
        if (rows[i].id === newRow.storyId && rows[i].type === "story") lastIdx = i;
      }
    }
  }

  if (lastIdx === -1) return [...rows, newRow];
  return [...rows.slice(0, lastIdx + 1), newRow, ...rows.slice(lastIdx + 1)];
}

/**
 * Удаляет строку и все её потомки из плоского списка. Каскад в БД сделает
 * Prisma (onDelete: Cascade) — здесь только зеркалим в UI.
 */
function removeRowAndDescendants(rows: WBSRow[], removed: WBSRow): WBSRow[] {
  return rows.filter((r) => {
    if (r.id === removed.id) return false;
    if (removed.type === "phase" && r.phaseId === removed.phaseId) return false;
    if (removed.type === "epic" && r.epicId === removed.epicId) return false;
    if (removed.type === "story" && r.storyId === removed.storyId) return false;
    return true;
  });
}

// ─── API helpers ──────────────────────────────────────────────────────────────

const ENDPOINTS: Record<RowType, (id: string) => string> = {
  phase: (id) => `/api/phases/${id}`,
  epic:  (id) => `/api/epics/${id}`,
  story: (id) => `/api/stories/${id}`,
  task:  (id) => `/api/tasks/${id}`,
};

async function saveField(row: WBSRow, field: string, value: unknown) {
  const res = await wbsFetch(ENDPOINTS[row.type](row.id), {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ [field]: value }),
  });
  if (!res.ok) {
    console.error(`WBS save failed [${row.type}/${row.id}] ${field}=`, value, await res.text());
  }
}

// ─── Column helpers ───────────────────────────────────────────────────────────
// Каждая колонка = одно логическое поле, общее для всех типов строк (если
// применимо). Если для конкретного row.type поле не задано → ячейка серая,
// нередактируемая. Это убирает «лесенку» из старой схемы — теперь PM видит
// ровные колонки с понятными заголовками, как в Excel.
//
//  Колонка             │ phase │ epic │ story │ task
// ─────────────────────┼───────┼──────┼───────┼──────
//  Название            │  ✓    │  ✓   │  ✓    │  ✓     (с visual indent по типу)
//  Описание            │  ✓    │  ✓   │  ✓    │  ✓
//  Бизнес-ценность     │       │  ✓   │       │
//  Допущения           │       │  ✓   │       │
//  Образ результата    │       │      │  ✓    │  ✓
//  Ограничения         │       │      │  ✓    │  ✓
//  Сложность           │       │      │  ✓    │
//  Роль                │       │      │       │  ✓
//  Часы (полная / AI)  │       │      │       │  ✓     (клик/наведение — обоснование)
//  Норматив            │       │      │       │  ✓     (только чтение; «нет норматива» — риск)
//  Источник            │       │      │       │  ✓     (только чтение; «ML Delivery Pipeline · 02 §3» у DS-задач)
//  Обоснование         │       │      │       │  ✓
//  Старт               │  ✓    │      │       │
//  Конец               │  ✓    │      │       │

type ColSlot = {
  phase?: keyof WBSRow;
  epic?: keyof WBSRow;
  story?: keyof WBSRow;
  task?: keyof WBSRow;
  header: string;
  width: number;
  editor?: string;
  editorParams?: object;
  /** Только чтение (норматив выбирается при генерации). */
  readOnly?: boolean;
};

const SLOTS: ColSlot[] = [
  { header: "Название",        width: 280, phase: "name",         epic: "name",         story: "name",               task: "name",               editor: "agTextCellEditor" },
  { header: "Описание",        width: 240, phase: "description",  epic: "description",  story: "description",        task: "description",        editor: "agTextCellEditor" },
  { header: "Бизнес-ценность", width: 200,                        epic: "businessValue",                                                          editor: "agTextCellEditor" },
  { header: "Допущения",       width: 200,                        epic: "assumptions",                                                            editor: "agTextCellEditor" },
  { header: "Образ результата",width: 240,                                              story: "acceptanceCriteria", task: "acceptanceCriteria", editor: "agTextCellEditor" },
  { header: "Ограничения",     width: 220,                                              story: "constraints",        task: "constraints",        editor: "agTextCellEditor" },
  { header: "Сложность",       width: 120,                                              story: "complexityLabel",                                editor: "agSelectCellEditor" },
  { header: "Роль",            width: 160,                                                                           task: "roleName",           editor: "agSelectCellEditor" },
  { header: "Полная, ч",       width: 100,                                                                           task: "estimatedHours",     editor: "agTextCellEditor" },
  { header: "AI, ч",           width: 90,                                                                            task: "aiHours",            editor: "agTextCellEditor" },
  { header: "Норматив",        width: 240,                                                                           task: "normTitle",          readOnly: true },
  { header: "Источник",        width: 220,                                                                           task: "mlSource",           readOnly: true },
  { header: "Обоснование",     width: 300,                                                                           task: "estimateRationale",  editor: "agLargeTextCellEditor" },
  { header: "Старт",           width: 120, phase: "startDate",                                                                                   editor: "agTextCellEditor" },
  { header: "Конец",           width: 120, phase: "endDate",                                                                                     editor: "agTextCellEditor" },
];

// ─── Оценка (ADR-027): ячейки часов и норматива ───────────────────────────────

const HOURS_MODE: Partial<Record<keyof WBSRow, EstimateMode>> = { estimatedHours: "full", aiHours: "ai" };

function HoursCell({ row, field, mode }: { row: WBSRow; field: "estimatedHours" | "aiHours"; mode: EstimateMode }) {
  const value = row[field];
  return (
    <EstimateHours
      info={{ ...row, estimatedHours: row.estimatedHours ?? 0 }}
      mode={mode}
      hours={value}
      label={row.name}
      className={field === "aiHours" && value === null ? "text-muted" : undefined}
    />
  );
}

function NormCell({ row }: { row: WBSRow }) {
  if (isPendingNorm(row)) {
    return <span className="badge badge-warning leading-none whitespace-nowrap" title="Не входит в итоги, пока риск не подтверждён во вкладке «Риски»">Риск: нет норматива</span>;
  }
  const scale = row.normScale !== null ? ` ×${formatHours(row.normScale)}` : "";
  return (
    <span className="inline-flex items-center gap-1.5 min-w-0 max-w-full">
      {row.normRisk === "confirmed" && <span className="badge badge-success leading-none whitespace-nowrap" title="Работа без норматива, риск подтверждён — входит в итоги">без норматива · подтверждено</span>}
      {row.normId || row.normTitle ? (
        <span className="truncate" title={`${row.normTitle ?? ""}${row.normId ? ` (${row.normId})` : ""}${scale}`}>
          {row.normTitle || row.normId}
          {scale && <span className="font-mono text-muted">{scale}</span>}
        </span>
      ) : (
        row.normRisk !== "confirmed" && <span className="text-muted">—</span>
      )}
    </span>
  );
}

// ─── Component ────────────────────────────────────────────────────────────────

interface WBSTableViewProps {
  projectId: string;
  canViewFinancials: boolean;
  /** Fire-and-forget callback после create/delete/PUT — родителю (WBSEditor)
   *  чтобы тот пересчитал summary в шапке и обновил данные tree-вьюхи. */
  onWBSChanged?: () => void;
}

export function WBSTableView({ projectId, canViewFinancials: _canViewFinancials, onWBSChanged }: WBSTableViewProps) {
  const gridRef = useRef<AgGridReact<WBSRow>>(null);
  const estimateMode = useEstimateMode();
  // Режим просмотра (ADR-030): правки только в Доле.
  const readOnly = useWBSReadOnly();
  const [rows, setRows] = useState<WBSRow[]>([]);
  const [roles, setRoles] = useState<Role[]>([]);
  const [loading, setLoading] = useState(true);

  // ── Load ───────────────────────────────────────────────────────────────────
  const refresh = useCallback(async () => {
    setLoading(true);
    try {
      const [wbsRes, rolesRes] = await Promise.all([
        wbsFetch(`/api/projects/${projectId}/wbs?mode=${estimateMode}`, { cache: "no-store" }),
        wbsFetch(`/api/roles`),
      ]);
      const wbs = await wbsRes.json();
      const rolesData = await rolesRes.json();
      const phases: WBSPhase[] = (wbs.project as any)?.phases ?? [];
      setRows(flattenWBS(phases));
      const rolesArray = Array.isArray(rolesData) ? rolesData : (rolesData.roles ?? []);
      setRoles(rolesArray.filter((r: Role) => r.isActive));
    } catch (err) {
      console.error("WBSTableView load error:", err);
    } finally {
      setLoading(false);
    }
  }, [projectId, estimateMode]);

  // В режиме AI с AI-треком задачи — AI-разработка: одна колонка часов.
  const aiTrackView = useMemo(
    () => trackForMode(store.getFlat(projectId).tasks, estimateMode) === "ai",
    [projectId, estimateMode, rows], // eslint-disable-line react-hooks/exhaustive-deps
  );

  useEffect(() => { refresh(); }, [refresh]);

  const roleOptions = useMemo(() => roles.map((r) => r.labelRu ?? r.name), [roles]);
  const getRoleId = useCallback(
    (label: string) => roles.find((r) => (r.labelRu ?? r.name) === label)?.id ?? null,
    [roles]
  );

  // ── Column definitions from SLOTS ──────────────────────────────────────────
  const colDefs = useMemo<ColDef<WBSRow>[]>(() => {
    const visibleSlots = SLOTS;

    return visibleSlots.map((slot, slotIdx) => {
      const fieldForRow = (type: RowType): keyof WBSRow | undefined =>
        slot[type] as keyof WBSRow | undefined;

      const isApplicable = (row: WBSRow) => !!fieldForRow(row.type);

      const taskField = slot.task;
      // У задач AI-трека «estimatedHours» — часы AI-разработки.
      const hoursMode = taskField === "estimatedHours" && aiTrackView ? "ai" : taskField ? HOURS_MODE[taskField] : undefined;

      return {
        headerName: aiTrackView && taskField === "estimatedHours" ? "AI-разработка, ч" : slot.header,
        hide: aiTrackView && taskField === "aiHours",
        colId: `slot_${slotIdx}`,
        width: slot.width,
        // Колонка часов выбранной оценки подсвечена — она идёт в итоги.
        headerClass: hoursMode === estimateMode ? "wbs-col-active" : undefined,
        headerTooltip: hoursMode === estimateMode ? "Выбранная оценка — идёт в итоги" : undefined,
        editable: (p) => !readOnly && !slot.readOnly && !!p.data && isApplicable(p.data),
        cellRenderer: hoursMode || taskField === "normTitle"
          ? (p: ICellRendererParams<WBSRow>) => {
              if (!p.data || p.data.type !== "task") return p.value ?? "";
              if (taskField === "normTitle") return <NormCell row={p.data} />;
              return <HoursCell row={p.data} field={taskField as "estimatedHours" | "aiHours"} mode={estimateMode} />;
            }
          : undefined,
        cellEditorSelector: (p: { data?: WBSRow }) => {
          if (!p.data) return { component: "agTextCellEditor" };
          const field = fieldForRow(p.data.type);
          if (field === "complexityLabel") return { component: "NativeSelectEditor", params: { values: ["", "XS", "S", "M", "L", "XL"] } };
          if (field === "roleName") return { component: "NativeSelectEditor", params: { values: roleOptions } };
          if (field === "estimateRationale") return { component: "agLargeTextCellEditor", popup: true, params: { maxLength: 4000, rows: 8, cols: 60 } };
          return { component: "agTextCellEditor" };
        },

        valueGetter: (p: ValueGetterParams<WBSRow>) => {
          if (!p.data) return "";
          const field = fieldForRow(p.data.type);
          if (!field) return "";
          return (p.data[field] as string | number | null) ?? "";
        },

        valueSetter: (p: ValueSetterParams<WBSRow>) => {
          if (!p.data) return false;
          const field = fieldForRow(p.data.type);
          if (!field) return false;
          // Special case: roleName → also update roleId
          if (field === "roleName") {
            (p.data as WBSRow).roleName = p.newValue;
            (p.data as WBSRow).roleId = getRoleId(p.newValue);
          } else {
            (p.data as any)[field] = p.newValue === "" ? null : p.newValue;
          }
          return true;
        },

        cellStyle: (p: CellClassParams<WBSRow>) => {
          if (!p.data || isApplicable(p.data)) return null;
          // Неприменимое поле: лёгкая тень поверх цвета уровня строки (обе темы).
          return { background: "color-mix(in srgb, var(--text-primary) 4%, transparent)", color: "var(--disabled-text)", cursor: "default" };
        },

        // «Название»: bold + visual indent по типу строки (фаза → эпик → стори → задача).
        // Indent имитирует tree-вид внутри плоской таблицы — PM сразу видит уровень.
        cellClass: (p) => {
          if (!p.data) return "";
          const field = fieldForRow(p.data.type);
          if (field !== "name") return "";
          const indent = {
            phase: "wbs-indent-0",
            epic: "wbs-indent-1",
            story: "wbs-indent-2",
            task: "wbs-indent-3",
          }[p.data.type];
          return `wbs-cell-name ${indent}`;
        },
      } as ColDef<WBSRow>;
    });
  }, [roleOptions, getRoleId, estimateMode, aiTrackView, readOnly]);

  // ── Save on edit ───────────────────────────────────────────────────────────
  const onCellValueChanged = useCallback(async (e: CellValueChangedEvent<WBSRow>) => {
    const row = e.data;
    if (!row) return;

    // Find which field was edited via the slot
    const slotIdx = Number((e.colDef as any).colId?.replace("slot_", "") ?? -1);
    const slot = SLOTS[slotIdx];
    if (!slot) return;

    const field = slot[row.type] as string | undefined;
    if (!field) return;

    // Skip empty name
    if (field === "name" && !e.newValue) return;

    // roleName → save roleId instead
    const apiField = field === "roleName" ? "roleId" : field;
    let apiValue: unknown;
    if (field === "roleName") {
      apiValue = row.roleId;
    } else if (field === "estimatedHours") {
      const num = parseFloat(String(e.newValue));
      if (isNaN(num) || num <= 0) return;
      apiValue = num;
      row.estimatedHours = num;
    } else if (field === "aiHours") {
      // Пусто — убрать AI-оценку (в режиме AI задача считается по полной).
      if (e.newValue === null || String(e.newValue).trim() === "") {
        apiValue = null;
      } else {
        const num = parseFloat(String(e.newValue).replace(",", "."));
        if (isNaN(num) || num < 0) return;
        apiValue = num;
        row.aiHours = num;
      }
    } else {
      apiValue = e.newValue === "" ? null : e.newValue;
    }

    await saveField(row, apiField, apiValue);
    // После inline-edit (часы/роль/имя и т.п.) — обновить summary в шапке.
    // Изменения часов/ставки влияют на стоимость, поэтому нельзя оставить
    // parent state устаревшим.
    onWBSChanged?.();
  }, [onWBSChanged]);

  // ── Row colours ────────────────────────────────────────────────────────────
  const getRowClass = useCallback((p: RowClassParams<WBSRow>) => {
    switch (p.data?.type) {
      case "phase": return "wbs-row-phase";
      case "epic":  return "wbs-row-epic";
      case "story": return "wbs-row-story";
      default:      return isPendingNorm(p.data ?? {}) ? "wbs-row-task wbs-row-pending" : "wbs-row-task";
    }
  }, []);

  // Optimistic-вставка: POST → принимаем созданную сущность → добавляем в локальный
  // state. Без `refresh()` (который тянул весь WBS-tree + roles) — мгновенно и без
  // визуального «refresh страницы».
  //
  // Позиция новой строки: фронт не передаёт orderIndex → бек делает append
  // (max(siblings)+1). Чтобы UI не отличался от того, что юзер увидит после
  // reload, вставляем сразу в конец последовательности соответствующих сиблингов.
  const insertOptimistic = useCallback(
    (newRow: WBSRow) => {
      setRows((prev) => insertAfterLastSibling(prev, newRow));
    },
    [],
  );

  const buildRowFromCreatedEntity = useCallback(
    (
      type: RowType,
      created: { id: string; name: string },
      ctx: { phaseId?: string; epicId?: string; storyId?: string; roleId?: string },
    ): WBSRow => {
      const role = roles.find((r) => r.id === ctx.roleId);
      return {
        id: created.id,
        type,
        phaseId: ctx.phaseId,
        epicId: ctx.epicId,
        storyId: ctx.storyId,
        name: created.name,
        description: null,
        startDate: null,
        endDate: null,
        businessValue: null,
        assumptions: null,
        acceptanceCriteria: null,
        constraints: null,
        complexityLabel: null,
        roleId: ctx.roleId ?? null,
        roleName: role ? role.labelRu ?? role.name : null,
        estimatedHours: type === "task" ? 1 : null,
        customRate: null,
        ...NO_ESTIMATE,
      };
    },
    [roles],
  );

  const createSibling = useCallback(
    async (row: WBSRow) => {
      const name = { phase: "Новая фаза", epic: "Новый эпик", story: "Новая история", task: "Новая задача" }[row.type];
      try {
        if (row.type === "phase") {
          const r = await wbsFetch("/api/phases", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ projectId, name }),
          });
          if (!r.ok) throw new Error(await r.text());
          const data = await r.json();
          insertOptimistic(buildRowFromCreatedEntity("phase", data, { phaseId: data.id }));
        } else if (row.type === "epic") {
          const r = await wbsFetch("/api/epics", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ phaseId: row.phaseId, name }),
          });
          if (!r.ok) throw new Error(await r.text());
          const data = await r.json();
          insertOptimistic(buildRowFromCreatedEntity("epic", data, { phaseId: row.phaseId, epicId: data.id }));
        } else if (row.type === "story") {
          const r = await wbsFetch("/api/stories", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ epicId: row.epicId, name }),
          });
          if (!r.ok) throw new Error(await r.text());
          const data = await r.json();
          insertOptimistic(
            buildRowFromCreatedEntity("story", data, { phaseId: row.phaseId, epicId: row.epicId, storyId: data.id }),
          );
        } else if (row.type === "task" && roles[0]) {
          const r = await wbsFetch("/api/tasks", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ storyId: row.storyId, name, roleId: roles[0].id, estimatedHours: 1 }),
          });
          if (!r.ok) throw new Error(await r.text());
          const data = await r.json();
          insertOptimistic(
            buildRowFromCreatedEntity("task", data, {
              phaseId: row.phaseId,
              epicId: row.epicId,
              storyId: row.storyId,
              roleId: roles[0].id,
            }),
          );
        }
        // Уведомить parent — обновить summary часов/стоимости в шапке.
        onWBSChanged?.();
      } catch (err) {
        console.error("WBSTableView createSibling failed:", err);
        // На ошибке — откатываемся к серверному состоянию
        await refresh();
      }
    },
    [projectId, roles, refresh, insertOptimistic, buildRowFromCreatedEntity, onWBSChanged],
  );

  const createChild = useCallback(
    async (row: WBSRow) => {
      try {
        if (row.type === "phase") {
          const r = await wbsFetch("/api/epics", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ phaseId: row.phaseId, name: "Новый эпик" }),
          });
          if (!r.ok) throw new Error(await r.text());
          const data = await r.json();
          insertOptimistic(buildRowFromCreatedEntity("epic", data, { phaseId: row.phaseId, epicId: data.id }));
        } else if (row.type === "epic") {
          const r = await wbsFetch("/api/stories", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ epicId: row.epicId, name: "Новая история" }),
          });
          if (!r.ok) throw new Error(await r.text());
          const data = await r.json();
          insertOptimistic(
            buildRowFromCreatedEntity("story", data, { phaseId: row.phaseId, epicId: row.epicId, storyId: data.id }),
          );
        } else if (row.type === "story" && roles[0]) {
          const r = await wbsFetch("/api/tasks", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ storyId: row.storyId, name: "Новая задача", roleId: roles[0].id, estimatedHours: 1 }),
          });
          if (!r.ok) throw new Error(await r.text());
          const data = await r.json();
          insertOptimistic(
            buildRowFromCreatedEntity("task", data, {
              phaseId: row.phaseId,
              epicId: row.epicId,
              storyId: row.storyId,
              roleId: roles[0].id,
            }),
          );
        }
        onWBSChanged?.();
      } catch (err) {
        console.error("WBSTableView createChild failed:", err);
        await refresh();
      }
    },
    [roles, refresh, insertOptimistic, buildRowFromCreatedEntity, onWBSChanged],
  );

  // ── Keyboard shortcuts ─────────────────────────────────────────────────────
  // Alt+Enter  — новая строка того же уровня (сиблинг)
  // Tab        — новая дочерняя строка (phase→epic, epic→story, story→task)
  // Delete     — удалить строку (вне режима редактирования)
  // ArrowDown/Up на select-ячейке — открыть дропдаун
  const onCellKeyDown = useCallback(async (e: CellKeyDownEvent<WBSRow>) => {
    const event = e.event as KeyboardEvent;
    const row = e.data;
    if (!row || readOnly) return;

    const isEditing = e.api.getEditingCells().length > 0;

    if (event.altKey && event.key === "Enter") {
      event.preventDefault();
      await createSibling(row);
    } else if (event.key === "Tab" && !isEditing) {
      event.preventDefault();
      await createChild(row);
    } else if (event.key === "Delete" && !isEditing) {
      event.preventDefault();
      if (confirm(`Удалить "${row.name}"?`)) {
        try {
          const res = await wbsFetch(ENDPOINTS[row.type](row.id), { method: "DELETE" });
          if (!res.ok && res.status !== 204) throw new Error(await res.text());
          // Optimistic: убираем строку и все её потомки из state — без полного refresh.
          setRows((prev) => removeRowAndDescendants(prev, row));
          onWBSChanged?.();
        } catch (err) {
          console.error("WBSTableView delete failed:", err);
          await refresh();
        }
      }
    } else if ((event.key === "ArrowDown" || event.key === "ArrowUp" || event.key === "Enter") && !isEditing) {
      // Open select dropdown on arrow keys for select cells
      const colId = (e.column as any).getColId?.() ?? "";
      const slotIdx = Number(colId.replace("slot_", ""));
      const slot = SLOTS[slotIdx];
      if (!slot) return;
      const field = slot[row.type] as string | undefined;
      if (field === "complexityLabel" || field === "roleName") {
        event.preventDefault();
        e.api.startEditingCell({ rowIndex: e.rowIndex ?? 0, colKey: colId });
      }
    }
  }, [createSibling, createChild, refresh, onWBSChanged, readOnly]);

  const onGridReady = useCallback((_e: GridReadyEvent) => {
    // Не вызываем sizeColumnsToFit — с 11 колонками AG Grid начнёт сжимать их
    // ниже разумной ширины. Лучше дать таблице горизонтальный скролл (она и так
    // wide), а пользователь подгонит ширину resize-ручками если нужно.
  }, []);

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <RefreshCw className="h-5 w-5 animate-spin text-muted" />
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-2">
      {!readOnly && (
        <p className="text-[11.25px] font-mono text-muted">
          Двойной клик — редактировать · Enter внутри ячейки — перенос строки · Alt+Enter — новая строка того же уровня · Tab — новая дочерняя строка · Delete — удалить строку
        </p>
      )}
      <div className="wbs-table" style={{ height: "calc(100vh - 240px)", width: "100%" }}>
        <AgGridReact<WBSRow>
          theme={wbsGridTheme}
          ref={gridRef}
          rowData={rows}
          columnDefs={colDefs}
          components={{ NativeSelectEditor }}
          animateRows
          rowSelection="multiple"
          enableCellTextSelection
          onCellValueChanged={onCellValueChanged}
          onCellKeyDown={onCellKeyDown}
          onGridReady={onGridReady}
          getRowClass={getRowClass}
          defaultColDef={{
            resizable: true,
            sortable: false,
            suppressHeaderMenuButton: true,
            // AG Grid по дефолту на Enter (в т.ч. Alt+Enter / Tab) запускает свои
            // действия — открывает редактор, прыгает на следующую ячейку и т.п.
            // Это перехватывает наши шорткаты в onCellKeyDown ДО того, как наш
            // handler успевает создать сиблинг/чайлд. suppressKeyboardEvent
            // возвращает true → AG Grid игнорирует event и пропускает его в наш
            // обработчик. Editing-state оставляем AG'у — внутри редактора всё
            // должно работать как раньше.
            suppressKeyboardEvent: (params) => {
              if (params.editing || readOnly) return false;
              const e = params.event;
              if (e.altKey && e.key === "Enter") return true;
              if (e.key === "Tab") return true;
              if (e.key === "Delete") return true;
              return false;
            },
          }}
          stopEditingWhenCellsLoseFocus
          singleClickEdit={false}
        />
      </div>
    </div>
  );
}
