import { useEffect, useState, useCallback } from "react";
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
import { Button } from "./ui/button";
import { PhaseRow } from "./PhaseRow";
import { PhaseDialog } from "./PhaseDialog";
import { WBSTableView } from "./WBSTableView";
import { WBSOutlineView } from "./outline/WBSOutlineView";
import type { WBSTree, WBSPhase } from "@/domain/wbs/types";
import { Plus, RefreshCw, LayoutList, Table2, ListTree, Check, AlertCircle } from "lucide-react";
import { WBSArcspaceActions } from "./WBSArcspaceActions";
import { wbsFetch } from "./wbs-api";
import * as store from "./wbs-store";


type ViewMode = "tree" | "table" | "outline";

// Режим просмотра WBS — личное предпочтение, общее для всех проектов, поэтому
// ключ не привязан к projectId (как в Доле).
const WBS_VIEW_MODE_KEY = "wbs-view-mode";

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
 * Редактор WBS — перенос WBSEditor из project-estimator (Доля): три вида
 * (Outline по умолчанию, Дерево с DnD и итогами, Таблица ag-grid), те же поля
 * и формулы. Данные — плоская WBS arcspace через wbs-store (автосохранение).
 */
export function WBSEditor({ projectId, projectName, currency = "RUB", canViewFinancials = true }: WBSEditorProps) {
  const [data, setData] = useState<WBSTree | null>(null);
  const [loading, setLoading] = useState(true);
  const [phaseDialogOpen, setPhaseDialogOpen] = useState(false);
  const [viewMode, setViewMode] = useState<ViewMode>(() => {
    try {
      const saved = window.localStorage.getItem(WBS_VIEW_MODE_KEY);
      return saved === "tree" || saved === "table" || saved === "outline" ? saved : "outline";
    } catch {
      return "outline";
    }
  });
  const [activeId, setActiveId] = useState<string | null>(null);
  const [message, setMessage] = useState<{ type: "error" | "success"; text: string } | null>(null);
  const [saveState, setSaveState] = useState(() => store.getSaveState(projectId));
  const [loadError, setLoadError] = useState<string | null>(null);
  const [revision, setRevision] = useState(() => store.getRevision(projectId));

  const handleViewModeChange = useCallback((mode: ViewMode) => {
    setViewMode(mode);
    try { window.localStorage.setItem(WBS_VIEW_MODE_KEY, mode); } catch { /* private mode */ }
  }, []);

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
      setData(await store.getTree(projectId, projectName ?? "", force));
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
  // в Outline/Таблице/Дереве или генерация задач сразу пересчитывает summary.
  useEffect(() => {
    if (projectId === "saving...") return;
    setSaveState(store.getSaveState(projectId));
    setRevision(store.getRevision(projectId));
    return store.subscribe(projectId, () => {
      setSaveState(store.getSaveState(projectId));
      setRevision(store.getRevision(projectId));
      setData(store.buildTree(projectId, projectName ?? "", store.getFlat(projectId)));
    });
  }, [projectId, projectName]);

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
      <div className="wbs-dolya flex items-center justify-center h-64">
        <RefreshCw className="h-5 w-5 animate-spin text-gray-400" />
      </div>
    );
  }

  if (loadError && !data) {
    return (
      <div className="wbs-dolya px-6 py-6">
        <div className="rounded-md border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-800">{loadError}</div>
      </div>
    );
  }

  const summary = data?.summary;
  const phases = data?.project.phases;
  const sortedPhases = phases ? [...phases].sort((a, b) => a.orderIndex - b.orderIndex) : [];

  return (
    // .wbs-dolya — палитра Доли (light) + тёмная схема под тему arcspace, см. index.css.
    // В Доле Tree-режим сужен до max-w-7xl; в arcspace в шапке больше кнопок, и при
    // сужении она переносится — поэтому все три вида на полную ширину.
    <div className="wbs-dolya min-h-full bg-gray-50">
    <div className="mx-auto px-6 py-6">
      {/* Summary bar */}
      <div className="flex items-center justify-between mb-6 gap-4 flex-wrap">
        <div>
          <h2 className="text-lg font-semibold text-gray-900">Структура / WBS</h2>
          {summary && (
            <p className="text-sm text-gray-500 mt-0.5 flex items-center gap-2">
              <span>{summary.phaseCount} фаз · {summary.epicCount} эпиков · {summary.storyCount} историй · {summary.taskCount} задач</span>
              {saveState.status === "saving" && <span className="text-xs text-gray-400 inline-flex items-center gap-1"><RefreshCw className="h-3 w-3 animate-spin" /> сохранение…</span>}
              {saveState.status === "saved" && <span className="text-xs text-emerald-700 inline-flex items-center gap-1"><Check className="h-3 w-3" /> сохранено</span>}
              {saveState.status === "error" && <span className="text-xs text-red-600 inline-flex items-center gap-1" title={saveState.error ?? ""}><AlertCircle className="h-3 w-3" /> не сохранено</span>}
            </p>
          )}
        </div>

        <div className="flex items-center gap-4 flex-wrap">
          {/* arcspace: генерация задач, экспорт, В Долю, В GitLab (в Доле здесь AI-ревью и Jira) */}
          <WBSArcspaceActions projectId={projectId} projectName={projectName} onMessage={setMessage} />

          {/* View mode toggle */}
          <div className="flex items-center rounded-md border border-gray-200 overflow-hidden">
            <button
              onClick={() => handleViewModeChange("outline")}
              className={`flex items-center gap-1.5 px-3 py-1.5 text-sm transition-colors ${
                viewMode === "outline" ? "bg-gray-900 text-white" : "bg-white text-gray-500 hover:bg-gray-50"
              }`}
            >
              <ListTree className="h-3.5 w-3.5" /> Outline
            </button>
            <button
              onClick={() => handleViewModeChange("tree")}
              className={`flex items-center gap-1.5 px-3 py-1.5 text-sm transition-colors ${
                viewMode === "tree" ? "bg-gray-900 text-white" : "bg-white text-gray-500 hover:bg-gray-50"
              }`}
            >
              <LayoutList className="h-3.5 w-3.5" /> Дерево
            </button>
            <button
              onClick={() => handleViewModeChange("table")}
              className={`flex items-center gap-1.5 px-3 py-1.5 text-sm transition-colors ${
                viewMode === "table" ? "bg-gray-900 text-white" : "bg-white text-gray-500 hover:bg-gray-50"
              }`}
            >
              <Table2 className="h-3.5 w-3.5" /> Таблица
            </button>
          </div>

          {summary && (
            <div className="flex items-center gap-6">
              <div className="text-right">
                <p className="text-xs text-gray-400">Всего часов</p>
                <p className="font-semibold text-gray-900">{summary.totalHours.toLocaleString()}ч</p>
              </div>
              {canViewFinancials && (
                <>
                  <div className="text-right">
                    <p className="text-xs text-gray-400">Базовая стоимость</p>
                    <p className="font-semibold text-gray-500">{formatCurrency(summary.baseCost, currency)}</p>
                  </div>
                  <div className="text-right">
                    <p className="text-xs text-gray-400">Итоговая стоимость</p>
                    <p className="font-semibold text-gray-900 text-lg">{formatCurrency(summary.totalCost, currency)}</p>
                  </div>
                </>
              )}
              {viewMode === "tree" && (
                <Button size="sm" onClick={() => setPhaseDialogOpen(true)}>
                  <Plus className="h-4 w-4 mr-1" /> Добавить фазу
                </Button>
              )}
            </div>
          )}
        </div>
      </div>

      {message && (
        <div className={`mb-4 rounded-md border px-3 py-2 text-sm flex items-start justify-between gap-3 ${
          message.type === "error" ? "border-red-200 bg-red-50 text-red-800" : "border-emerald-200 bg-emerald-50 text-emerald-800"
        }`}>
          <span className="break-all">{message.text}</span>
          <button onClick={() => setMessage(null)} className="opacity-60 hover:opacity-100">×</button>
        </div>
      )}
      {saveState.status === "error" && (
        <div className="mb-4 rounded-md border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-800">
          Изменения не сохранены: {saveState.error}. Следующая правка повторит сохранение.
        </div>
      )}

      {/* Outline view */}
      {viewMode === "outline" && (
        <WBSOutlineView
          key={`${projectId}:${revision}`}
          projectId={projectId}
          canViewFinancials={canViewFinancials}
          onWBSChanged={refresh}
        />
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
          <div className="border rounded-lg bg-white p-16 text-center">
            <p className="text-gray-400 font-medium mb-2">Нет фаз</p>
            <p className="text-sm text-gray-400 mb-4">Добавьте первую фазу проекта</p>
            <Button size="sm" onClick={() => setPhaseDialogOpen(true)}>
              <Plus className="h-4 w-4 mr-1" /> Добавить фазу
            </Button>
          </div>
        ) : (
          <DndContext
            sensors={sensors}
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
                <div className="bg-white border-2 border-blue-400 rounded px-3 py-2 text-sm font-medium shadow-lg opacity-90">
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
  );
}
