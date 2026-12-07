import { useEffect, useState, useCallback, useMemo, useRef } from "react";
import {
  DndContext,
  DragEndEvent,

  PointerSensor,
  useSensor,
  useSensors,
  closestCenter,
  DragOverlay,
  DragStartEvent,
} from "@dnd-kit/core";
import { SortableContext, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { formatCurrency } from "@/domain/wbs/calculations";
import { SHOW_FINANCIALS } from "@/domain/financials";
import { Button } from "./ui/button";
import { PhaseRow } from "./PhaseRow";
import { PhaseDialog } from "./PhaseDialog";
import { WBSTableView } from "./WBSTableView";
import type { WBSTree, WBSPhase } from "@/domain/wbs/types";
import { Plus, RefreshCw, LayoutList, Table2, Check, AlertCircle, AlertTriangle, X, Hammer, Sparkles } from "lucide-react";
import { WBSArcspaceActions } from "./WBSArcspaceActions";
import { wbsFetch } from "./wbs-api";
import * as store from "./wbs-store";
import { EstimateModeContext, readEstimateMode, writeEstimateMode } from "./estimate-mode";
import { estimateStats, formatHours, plural, summarizeForEstimate, type EstimateMode } from "@/domain/wbs/estimate";
import { hasAiTrack, trackForMode } from "@/domain/wbs/tracks";
import { WBSReadOnlyContext } from "./readonly";
import { WBSSelectionContext, type WBSSelection } from "./selection";
import { HermesGenerationNote } from "./HermesGenerationNote";
import { getWBSConfig, type WBSConfig } from "../../services/wbsConfig";


type ViewMode = "tree" | "table";

// Режим просмотра WBS — личное предпочтение, общее для всех проектов, поэтому
// ключ не привязан к projectId (как в Доле).
const WBS_VIEW_MODE_KEY = "wbs-view-mode";

// Вид Outline убран: сохранённое "outline" (и любое неизвестное значение)
// превращается в "tree" и перезаписывается, чтобы не мигрировать при каждом входе.
function readViewMode(): ViewMode {
  try {
    const saved = window.localStorage.getItem(WBS_VIEW_MODE_KEY);
    if (saved === "table") return "table";
    if (saved !== null && saved !== "tree") window.localStorage.setItem(WBS_VIEW_MODE_KEY, "tree");
  } catch { /* private mode */ }
  return "tree";
}

const VIEW_MODES: { mode: ViewMode; label: string; Icon: typeof LayoutList }[] = [
  { mode: "tree", label: "Дерево", Icon: LayoutList },
  { mode: "table", label: "Таблица", Icon: Table2 },
];

// Переключатель оценки (ADR-027): какая оценка идёт в часы, итоги, стоимость и «В Долю».
const ESTIMATE_MODES: { mode: EstimateMode; label: string; title: string; Icon: typeof LayoutList }[] = [
  { mode: "full", label: "Полная", title: "Полная разработка (норматив × коэффициент)", Icon: Hammer },
  { mode: "ai", label: "AI", title: "AI-разработка / вайбкодинг (норматив × коэффициент)", Icon: Sparkles },
];

interface WBSEditorProps {
  projectId: string;
  projectName?: string;
  currency?: string;
  canViewFinancials?: boolean;
}

// Extract raw ID from prefixed dnd-kit ID (e.g. "epic-abc123" → "abc123")
function parseId(prefixedId: string): { type: string; id: string } {
  const idx = prefixedId.indexOf("-");
  return { type: prefixedId.slice(0, idx), id: prefixedId.slice(idx + 1) };
}

/**
 * Редактор WBS — перенос WBSEditor из project-estimator (Доля): два вида
 * (Дерево с DnD и итогами — по умолчанию, Таблица ag-grid), те же поля и формулы.
 * Оформление — дизайн-система ArcSpace (токены темы dark/light, ADR-026).
 * Данные — плоская WBS arcspace через wbs-store (автосохранение).
 */
export function WBSEditor({ projectId, projectName, currency = "RUB", canViewFinancials = SHOW_FINANCIALS }: WBSEditorProps) {
  const [data, setData] = useState<WBSTree | null>(null);
  const [loading, setLoading] = useState(true);
  const [phaseDialogOpen, setPhaseDialogOpen] = useState(false);
  // Выбор строк для точечной перегенерации задач (wbs_scope.go на сервере).
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const selection = useMemo<WBSSelection>(() => ({
    selected,
    toggle: (key) => setSelected((prev) => { const next = new Set(prev); if (!next.delete(key)) next.add(key); return next; }),
    clear: () => setSelected(new Set()),
  }), [selected]);
  const [viewMode, setViewMode] = useState<ViewMode>(readViewMode);
  const [estimateMode, setEstimateMode] = useState<EstimateMode>(readEstimateMode);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [message, setMessage] = useState<{ type: "error" | "success" | "info"; text: string } | null>(null);
  const [saveState, setSaveState] = useState(() => store.getSaveState(projectId));
  const [loadError, setLoadError] = useState<string | null>(null);
  const [revision, setRevision] = useState(() => store.getRevision(projectId));
  // Режим WBS (ADR-030): при генерации Hermes ArcSpace только показывает WBS.
  const [wbsConfig, setWbsConfig] = useState<WBSConfig | null>(null);
  useEffect(() => {
    let alive = true;
    getWBSConfig().then((c) => { if (alive) setWbsConfig(c); });
    return () => { alive = false; };
  }, []);
  const readOnly = !!wbsConfig?.readOnly;

  const handleViewModeChange = useCallback((mode: ViewMode) => {
    setViewMode(mode);
    try { window.localStorage.setItem(WBS_VIEW_MODE_KEY, mode); } catch { /* private mode */ }
  }, []);

  const handleEstimateModeChange = useCallback((mode: EstimateMode) => {
    setEstimateMode(mode);
    writeEstimateMode(mode);
  }, []);

  // Режим оценки выбирает и набор задач (треки, domain/wbs/tracks.ts): ref —
  // для загрузки и подписки на хранилище, которые не должны пересоздаваться.
  const estimateModeRef = useRef(estimateMode);
  estimateModeRef.current = estimateMode;
  // revision — пересчёт при любой правке хранилища.
  const aiTrackReady = useMemo(() => hasAiTrack(store.getFlat(projectId).tasks), [projectId, revision]); // eslint-disable-line react-hooks/exhaustive-deps

  // Итоги шапки — по выбранной оценке, без задач без норматива (ждут решения).
  const project = data?.project;
  const summary = useMemo(() => (project ? summarizeForEstimate(project, estimateMode) : undefined), [project, estimateMode]);
  const stats = useMemo(() => (project ? estimateStats(project, estimateMode) : null), [project, estimateMode]);

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } })
  );

  const refresh = useCallback(async (force = false) => {
    if (projectId === "saving...") {
      setLoading(false);
      setLoadError("Проект ещё не сохранён — обновите данные через пару секунд.");
      return;
    }
    setLoading(true);
    setLoadError(null);
    try {
      setData(await store.getTree(projectId, projectName ?? "", force, estimateModeRef.current));
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, [projectId, projectName]);

  useEffect(() => {
    store.setCurrentProject(projectId);
    return () => store.setCurrentProject(null);
  }, [projectId]);

  useEffect(() => { refresh(true); }, [refresh]);

  // Итоги в шапке и статус автосохранения следят за хранилищем: любая правка
  // в Таблице/Дереве или генерация задач сразу пересчитывает summary.
  useEffect(() => {
    if (projectId === "saving...") return;
    setSaveState(store.getSaveState(projectId));
    setRevision(store.getRevision(projectId));
    return store.subscribe(projectId, () => {
      setSaveState(store.getSaveState(projectId));
      setRevision(store.getRevision(projectId));
      setData(store.buildTree(projectId, projectName ?? "", store.getFlat(projectId), estimateModeRef.current));
    });
  }, [projectId, projectName]);

  // Смена «Полная / AI» показывает задачи другого трека — дерево из хранилища,
  // без перезагрузки (она отбросила бы несохранённые правки).
  useEffect(() => {
    if (projectId === "saving...") return;
    setData((prev) => (prev ? store.buildTree(projectId, projectName ?? "", store.getFlat(projectId), estimateMode) : prev));
  }, [estimateMode, projectId, projectName]);

  // Новые задачи создаются в треке, который сейчас на экране.
  useEffect(() => {
    store.setCreateTrack(projectId, trackForMode(store.getFlat(projectId).tasks, estimateMode));
  }, [projectId, estimateMode, aiTrackReady]);

  // ── Drag handlers ──────────────────────────────────────────────────────────

  const handleDragStart = useCallback((event: DragStartEvent) => {
    setActiveId(String(event.active.id));
  }, []);

  const handleDragEnd = useCallback(async (event: DragEndEvent) => {
    setActiveId(null);
    const { active, over } = event;
    if (!over || active.id === over.id) return;

    const activeInfo = parseId(String(active.id));
    const overInfo = parseId(String(over.id));
    const phases = (data?.project.phases ?? []) as WBSPhase[];

    // ── Phases: reorder only within project ──────────────────────────────────
    if (activeInfo.type === "phase") {
      if (overInfo.type !== "phase") return;
      const sorted = [...phases].sort((a, b) => a.orderIndex - b.orderIndex);
      const oldIdx = sorted.findIndex((p) => p.id === activeInfo.id);
      const newIdx = sorted.findIndex((p) => p.id === overInfo.id);
      if (oldIdx === -1 || newIdx === -1) return;
      const reordered = [...sorted];
      reordered.splice(newIdx, 0, reordered.splice(oldIdx, 1)[0]);
      await wbsFetch("/api/phases/reorder", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ projectId, ids: reordered.map((p) => p.id) }),
      });
      refresh();
      return;
    }

    // ── Epics: reorder within phase OR move to another phase ─────────────────
    if (activeInfo.type === "epic") {
      let sourcePhase: WBSPhase | null = null;
      let targetPhase: WBSPhase | null = null;

      for (const phase of phases) {
        if ((phase.epics ?? []).some((e) => e.id === activeInfo.id)) sourcePhase = phase;
        if (overInfo.type === "epic" && (phase.epics ?? []).some((e) => e.id === overInfo.id)) targetPhase = phase;
        if (overInfo.type === "phasedrop" && phase.id === overInfo.id) targetPhase = phase;
        if (overInfo.type === "phaseheader" && phase.id === overInfo.id) targetPhase = phase;
      }
      if (!sourcePhase || !targetPhase) return;

      if (sourcePhase.id === targetPhase.id) {
        // Same-phase reorder
        const epics = [...(sourcePhase.epics ?? [])].sort((a, b) => a.orderIndex - b.orderIndex);
        const oldIdx = epics.findIndex((e) => e.id === activeInfo.id);
        const newIdx = overInfo.type === "epic" ? epics.findIndex((e) => e.id === overInfo.id) : epics.length;
        if (oldIdx === -1 || newIdx === -1) return;
        const reordered = [...epics];
        reordered.splice(newIdx, 0, reordered.splice(oldIdx, 1)[0]);
        await wbsFetch("/api/epics/reorder", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ ids: reordered.map((e) => e.id) }),
        });
      } else {
        // Cross-phase move
        const targetEpics = [...(targetPhase.epics ?? [])].sort((a, b) => a.orderIndex - b.orderIndex);
        const newIds = targetEpics.map((e) => e.id);
        if (overInfo.type === "epic") {
          const insertIdx = newIds.indexOf(overInfo.id);
          newIds.splice(insertIdx, 0, activeInfo.id);
        } else {
          newIds.push(activeInfo.id);
        }
        await wbsFetch("/api/epics/reorder", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ ids: newIds, newPhaseId: targetPhase.id }),
        });
      }
      refresh();
      return;
    }

    // ── Stories: reorder within epic OR move to another epic ─────────────────
    if (activeInfo.type === "story") {
      let sourceEpicId: string | null = null;
      let targetEpicId: string | null = null;
      const epicMap = new Map<string, { phaseId: string; stories: { id: string; orderIndex: number }[] }>();

      for (const phase of phases) {
        for (const epic of phase.epics ?? []) {
          epicMap.set(epic.id, { phaseId: phase.id, stories: (epic.stories ?? []).sort((a, b) => a.orderIndex - b.orderIndex) });
          if ((epic.stories ?? []).some((s) => s.id === activeInfo.id)) sourceEpicId = epic.id;
          if (overInfo.type === "story" && (epic.stories ?? []).some((s) => s.id === overInfo.id)) targetEpicId = epic.id;
          if (overInfo.type === "epicdrop" && epic.id === overInfo.id) targetEpicId = epic.id;
        }
      }
      if (!sourceEpicId || !targetEpicId) return;

      const sourceStories = epicMap.get(sourceEpicId)!.stories;
      const targetStories = epicMap.get(targetEpicId)!.stories;

      if (sourceEpicId === targetEpicId) {
        const oldIdx = sourceStories.findIndex((s) => s.id === activeInfo.id);
        const newIdx = overInfo.type === "story" ? sourceStories.findIndex((s) => s.id === overInfo.id) : sourceStories.length;
        if (oldIdx === -1 || newIdx === -1) return;
        const reordered = [...sourceStories];
        reordered.splice(newIdx, 0, reordered.splice(oldIdx, 1)[0]);
        await wbsFetch("/api/stories/reorder", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ ids: reordered.map((s) => s.id) }),
        });
      } else {
        const newIds = targetStories.map((s) => s.id);
        if (overInfo.type === "story") {
          newIds.splice(newIds.indexOf(overInfo.id), 0, activeInfo.id);
        } else {
          newIds.push(activeInfo.id);
        }
        await wbsFetch("/api/stories/reorder", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ ids: newIds, newEpicId: targetEpicId }),
        });
      }
      refresh();
      return;
    }

    // ── Tasks: reorder within story OR move to another story ─────────────────
    if (activeInfo.type === "task") {
      let sourceStoryId: string | null = null;
      let targetStoryId: string | null = null;
      const storyMap = new Map<string, { tasks: { id: string; orderIndex: number }[] }>();

      for (const phase of phases) {
        for (const epic of phase.epics ?? []) {
          for (const story of epic.stories ?? []) {
            storyMap.set(story.id, { tasks: (story.tasks ?? []).sort((a, b) => a.orderIndex - b.orderIndex) });
            if ((story.tasks ?? []).some((t) => t.id === activeInfo.id)) sourceStoryId = story.id;
            if (overInfo.type === "task" && (story.tasks ?? []).some((t) => t.id === overInfo.id)) targetStoryId = story.id;
            if (overInfo.type === "storydrop" && story.id === overInfo.id) targetStoryId = story.id;
          }
        }
      }
      if (!sourceStoryId || !targetStoryId) return;

      const sourceTasks = storyMap.get(sourceStoryId)!.tasks;
      const targetTasks = storyMap.get(targetStoryId)!.tasks;

      if (sourceStoryId === targetStoryId) {
        const oldIdx = sourceTasks.findIndex((t) => t.id === activeInfo.id);
        const newIdx = overInfo.type === "task" ? sourceTasks.findIndex((t) => t.id === overInfo.id) : sourceTasks.length;
        if (oldIdx === -1 || newIdx === -1) return;
        const reordered = [...sourceTasks];
        reordered.splice(newIdx, 0, reordered.splice(oldIdx, 1)[0]);
        await wbsFetch("/api/tasks/reorder", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ ids: reordered.map((t) => t.id) }),
        });
      } else {
        const newIds = targetTasks.map((t) => t.id);
        if (overInfo.type === "task") {
          newIds.splice(newIds.indexOf(overInfo.id), 0, activeInfo.id);
        } else {
          newIds.push(activeInfo.id);
        }
        await wbsFetch("/api/tasks/reorder", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ ids: newIds, newStoryId: targetStoryId }),
        });
      }
      refresh();
    }
  }, [data, projectId, refresh]);


  if (loading && !data) {
    return (
      <div className="wbs-ui flex items-center justify-center h-64 bg-page">
        <RefreshCw className="h-5 w-5 animate-spin text-muted" />
      </div>
    );
  }

  if (loadError && !data) {
    return (
      <div className="wbs-ui px-6 py-6 bg-page">
        <div className="rounded-lg border border-[var(--danger-border)] bg-[var(--danger-bg)] px-3 py-2 text-[12.5px] text-[var(--danger)]">{loadError}</div>
      </div>
    );
  }

  const phases = data?.project.phases;
  const sortedPhases = phases ? [...phases].sort((a, b) => a.orderIndex - b.orderIndex) : [];

  return (
    // Все виды на полную ширину: в шапке arcspace больше кнопок, при сужении она переносится.
    <WBSReadOnlyContext.Provider value={readOnly}>
    <WBSSelectionContext.Provider value={readOnly ? null : selection}>
    <EstimateModeContext.Provider value={estimateMode}>
    <div className="wbs-ui min-h-full bg-page">
    <div className="px-6 py-5">
      {/* Summary bar */}
      <div className="flex items-center justify-between mb-4 gap-x-6 gap-y-3 flex-wrap">
        <div className="min-w-0">
          <div className="flex items-center gap-3">
            <h2 className="text-[12.5px] font-mono font-bold uppercase tracking-wider text-heading whitespace-nowrap">Структура / WBS</h2>
            {saveState.status === "saving" && <span className="text-[11.25px] font-mono text-muted inline-flex items-center gap-1 whitespace-nowrap"><RefreshCw className="h-3 w-3 animate-spin" /> сохранение…</span>}
            {saveState.status === "saved" && <span className="text-[11.25px] font-mono text-success inline-flex items-center gap-1 whitespace-nowrap"><Check className="h-3 w-3" /> сохранено</span>}
            {saveState.status === "error" && <span className="text-[11.25px] font-mono text-danger inline-flex items-center gap-1 whitespace-nowrap" title={saveState.error ?? ""}><AlertCircle className="h-3 w-3" /> не сохранено</span>}
          </div>
          {summary && (
            <p className="text-[12px] font-mono text-muted mt-1 whitespace-nowrap">
              {summary.phaseCount} фаз · {summary.epicCount} эпиков · {summary.storyCount} историй · {summary.taskCount} задач
            </p>
          )}
        </div>

        <div className="flex items-center gap-4 flex-wrap">
          {/* View mode toggle */}
          <div className="flex items-center rounded-lg border border-panel bg-elevated p-0.5 shrink-0" role="tablist" aria-label="Вид WBS">
            {VIEW_MODES.map(({ mode, label, Icon }) => (
              <button
                key={mode}
                role="tab"
                aria-selected={viewMode === mode}
                onClick={() => handleViewModeChange(mode)}
                className={`flex items-center gap-1.5 h-7 px-3 rounded-md text-[11.25px] font-mono uppercase tracking-wider transition-colors cursor-pointer focus-ring ${
                  viewMode === mode
                    ? "bg-[var(--accent-bg)] text-[var(--accent)]"
                    : "text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                }`}
              >
                <Icon className="h-3.5 w-3.5" /> {label}
              </button>
            ))}
          </div>

          {/* Оценка: полная / AI (ADR-027) */}
          <div className="flex items-center rounded-lg border border-panel bg-elevated p-0.5 shrink-0" role="radiogroup" aria-label="Оценка задач">
            {ESTIMATE_MODES.map(({ mode, label, title, Icon }) => (
              <button
                key={mode}
                role="radio"
                aria-checked={estimateMode === mode}
                title={title}
                onClick={() => handleEstimateModeChange(mode)}
                className={`flex items-center gap-1.5 h-7 px-3 rounded-md text-[11.25px] font-mono uppercase tracking-wider transition-colors cursor-pointer focus-ring ${
                  estimateMode === mode
                    ? "bg-[var(--accent-bg)] text-[var(--accent)]"
                    : "text-[var(--text-muted)] hover:text-[var(--text-primary)]"
                }`}
              >
                <Icon className="h-3.5 w-3.5" /> {label}
              </button>
            ))}
          </div>

          {/* arcspace: генерация задач, экспорт, В Долю, В GitLab (в Доле здесь AI-ревью и Jira) */}
          <WBSArcspaceActions projectId={projectId} projectName={projectName} estimateMode={estimateMode} onMessage={setMessage} hermesAvailable={!!wbsConfig?.hermesConfigured} />

          {summary && (
            <div className="flex items-center gap-5 pl-4 border-l border-panel shrink-0">
              <div className="text-right">
                <p className="text-[10.5px] font-mono uppercase tracking-wider text-muted">Часов · {estimateMode === "ai" ? "AI" : "полн."}</p>
                <p className="font-mono font-semibold text-[14px] text-heading whitespace-nowrap">{formatHours(summary.totalHours)}ч</p>
              </div>
              {canViewFinancials && (
                <>
                  <div className="text-right">
                    <p className="text-[10.5px] font-mono uppercase tracking-wider text-muted">База</p>
                    <p className="font-mono font-semibold text-[14px] text-secondary whitespace-nowrap">{formatCurrency(summary.baseCost, currency)}</p>
                  </div>
                  <div className="text-right">
                    <p className="text-[10.5px] font-mono uppercase tracking-wider text-muted">Итого</p>
                    <p className="font-mono font-bold text-[15px] text-[var(--accent)] whitespace-nowrap">{formatCurrency(summary.totalCost, currency)}</p>
                  </div>
                </>
              )}
            </div>
          )}

          {viewMode === "tree" && !readOnly && (
            <Button onClick={() => setPhaseDialogOpen(true)}>
              <Plus className="h-3.5 w-3.5" /> Фаза
            </Button>
          )}
        </div>
      </div>

      {estimateMode === "ai" && !aiTrackReady && !!project?.phases?.length && (
        <div className="mb-3 rounded-lg border border-[var(--info-border)] bg-[var(--info-bg)] px-3 py-1.5 text-[12.5px] text-[var(--info)] inline-flex items-center gap-2" role="status" data-testid="ai-track-missing">
          <Sparkles className="h-3.5 w-3.5 shrink-0" />
          <span>
            Задач AI-разработки ещё нет — показаны задачи полной разработки с их AI-оценкой.
            Отдельный набор: «Перегенерировать задачи» → «AI-разработка».
          </span>
        </div>
      )}

      {stats && (stats.pendingCount > 0 || stats.aiFallbackCount > 0) && (
        <div className="mb-4 flex flex-wrap gap-2">
          {stats.pendingCount > 0 && (
            <div className="rounded-lg border border-[var(--warning-border)] bg-[var(--warning-bg)] px-3 py-1.5 text-[12.5px] text-[var(--warning)] inline-flex items-center gap-2" role="status">
              <AlertTriangle className="h-3.5 w-3.5 shrink-0" />
              <span>
                <b className="font-mono">{stats.pendingCount}</b> {plural(stats.pendingCount, ["задача", "задачи", "задач"])} без норматива{" "}
                {plural(stats.pendingCount, ["ждёт", "ждут", "ждут"])} решения во вкладке «Риски» — {formatHours(stats.pendingHours)}ч не входят в итоги
              </span>
            </div>
          )}
          {stats.aiFallbackCount > 0 && (
            <div className="rounded-lg border border-[var(--info-border)] bg-[var(--info-bg)] px-3 py-1.5 text-[12.5px] text-[var(--info)] inline-flex items-center gap-2" role="status">
              <Sparkles className="h-3.5 w-3.5 shrink-0" />
              <span>
                У <b className="font-mono">{stats.aiFallbackCount}</b> {plural(stats.aiFallbackCount, ["задачи", "задач", "задач"])} нет AI-оценки — учтена полная (помечены <span className="font-mono font-bold">*</span>)
              </span>
            </div>
          )}
        </div>
      )}

      {/* Пометка о генерации Hermes — если текущая WBS сделана им. */}
      <HermesGenerationNote projectId={projectId} refreshKey={revision} />

      {readOnly && (
        <div className="mb-3 rounded-lg border border-[var(--border-color)] bg-[var(--bg-panel)] px-3 py-1.5 text-[12.5px] text-secondary inline-flex items-center gap-2" role="note" data-testid="wbs-readonly">
          <AlertCircle className="h-3.5 w-3.5 shrink-0" />
          <span>WBS только для просмотра: её генерирует Hermes, правки вносятся в «Доле».</span>
        </div>
      )}

      {message && (
        <div className={`mb-4 rounded-lg border px-3 py-2 text-[12.5px] flex items-start justify-between gap-3 ${
          message.type === "error"
            ? "border-[var(--danger-border)] bg-[var(--danger-bg)] text-[var(--danger)]"
            : message.type === "info"
              ? "border-[var(--info-border)] bg-[var(--info-bg)] text-[var(--info)]"
              : "border-[var(--success-border)] bg-[var(--success-bg)] text-[var(--success)]"
        }`}>
          <span className="break-all">{message.text}</span>
          <button onClick={() => setMessage(null)} className="opacity-60 hover:opacity-100 cursor-pointer" title="Скрыть"><X className="h-3.5 w-3.5" /></button>
        </div>
      )}
      {saveState.status === "error" && (
        <div className="mb-4 rounded-lg border border-[var(--danger-border)] bg-[var(--danger-bg)] px-3 py-2 text-[12.5px] text-[var(--danger)]">
          Изменения не сохранены: {saveState.error}. Следующая правка повторит сохранение.
        </div>
      )}

      {/* Table view */}
      {viewMode === "table" && (
        <WBSTableView
          key={`${projectId}:${revision}`}
          projectId={projectId}
          canViewFinancials={canViewFinancials}
          onWBSChanged={refresh}
        />
      )}

      {/* WBS Tree with DnD */}
      {viewMode === "tree" && (
        sortedPhases.length === 0 ? (
          <div className="rounded-lg border border-dashed border-panel bg-panel p-16 flex flex-col items-center text-center">
            <LayoutList className="h-8 w-8 text-muted opacity-50 mb-3" />
            <p className="text-[12.5px] font-mono font-bold uppercase tracking-wider text-secondary mb-1">Нет фаз</p>
            <p className="text-[12.5px] text-muted mb-4">{readOnly ? "WBS только для просмотра — правки вносятся в «Доле»" : "Добавьте первую фазу проекта или перегенерируйте задачи"}</p>
            {!readOnly && (
              <Button onClick={() => setPhaseDialogOpen(true)}>
                <Plus className="h-3.5 w-3.5" /> Добавить фазу
              </Button>
            )}
          </div>
        ) : (
          <DndContext
            sensors={readOnly ? [] : sensors}
            collisionDetection={closestCenter}
            onDragStart={handleDragStart}
            onDragEnd={handleDragEnd}
          >
            <SortableContext
              items={sortedPhases.map((p) => `phase-${p.id}`)}
              strategy={verticalListSortingStrategy}
            >
              <div className="space-y-3">
                {sortedPhases.map((phase, phaseIdx) => (
                  <PhaseRow
                    key={phase.id}
                    phase={phase}
                    phaseIndex={phaseIdx}
                    currency={currency}
                    projectId={projectId}
                    onRefresh={refresh}
                    canViewFinancials={canViewFinancials}
                  />
                ))}
              </div>
            </SortableContext>
            <DragOverlay>
              {activeId && (
                <div className="bg-elevated border border-[var(--accent)] rounded-lg px-3 py-2 text-[12.5px] font-mono text-primary shadow-card opacity-95">
                  Перемещение...
                </div>
              )}
            </DragOverlay>
          </DndContext>
        )
      )}

      <PhaseDialog
        open={phaseDialogOpen}
        onClose={() => setPhaseDialogOpen(false)}
        projectId={projectId}
        onSaved={refresh}
        nextOrderIndex={phases?.length ?? 0}
      />
    </div>
    </div>
    </EstimateModeContext.Provider>
    </WBSSelectionContext.Provider>
    </WBSReadOnlyContext.Provider>
  );
}
