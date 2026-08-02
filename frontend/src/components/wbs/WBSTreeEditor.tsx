import { useState, useEffect, useCallback, useMemo, useRef } from "react";
import type { WBSFlatData, WBSPhase, WBSEpic, WBSStory, WBSTask, FrictionConfig } from "../../types";
import type { ProjectListItem } from "../../services/api";
import { listProjects, fetchFrictionConfig } from "../../services/api";
import * as wbsFlatApi from "../../services/wbsFlatApi";
import { useNorms } from "../../hooks/useNorms";
import { buildTree } from "../../domain/tree-builder";
import { calculateSummary, calculateTaskCost } from "../../domain/calculations";
import { categoryForRole, icorpForCategory } from "../../domain/friction";
import { DndContext, DragOverlay, closestCenter, PointerSensor, KeyboardSensor, useSensor, useSensors, type DragEndEvent, type DragStartEvent } from "@dnd-kit/core";
import { SortableContext, verticalListSortingStrategy, arrayMove, sortableKeyboardCoordinates } from "@dnd-kit/sortable";
import { PhaseRow } from "./PhaseRow";
import { EpicRow } from "./EpicRow";
import { StoryRow } from "./StoryRow";
import { TaskRow } from "./TaskRow";
import { PhaseDialog } from "./PhaseDialog";
import { EpicDialog } from "./EpicDialog";
import { StoryDialog } from "./StoryDialog";
import { TaskDialog } from "./TaskDialog";
import { Save, RefreshCw, Upload, Plus, Layers, FolderKanban, ListChecks, ChevronDown, Download, FileSpreadsheet, FileText, FileType, FileDown, GitBranch, X } from "lucide-react";
import * as XLSX from "xlsx";
import jsPDF from "jspdf";
import "jspdf-autotable";

type EntityType = "phases" | "epics" | "stories" | "tasks";

const TRANSLIT: Record<string, string> = {
  а: "a", б: "b", в: "v", г: "g", д: "d", е: "e", ё: "e", ж: "zh", з: "z", и: "i", й: "y",
  к: "k", л: "l", м: "m", н: "n", о: "o", п: "p", р: "r", с: "s", т: "t", у: "u", ф: "f",
  х: "h", ц: "ts", ч: "ch", ш: "sh", щ: "shch", ъ: "", ы: "y", ь: "", э: "e", ю: "yu", я: "ya",
};

function slugify(s: string): string {
  return s
    .toLowerCase()
    .split("")
    .map(ch => TRANSLIT[ch] ?? (/[a-z0-9]/.test(ch) ? ch : "-"))
    .join("")
    .replace(/-+/g, "-")
    .replace(/^-|-$/g, "")
    .slice(0, 63);
}

interface WBSTreeEditorProps {
  projectId: string;
  projectName?: string;
}

export function WBSTreeEditor({ projectId, projectName }: WBSTreeEditorProps) {
  const [data, setData] = useState<WBSFlatData>({ phases: [], epics: [], stories: [], tasks: [] });
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [pushing, setPushing] = useState(false);
  const [generating, setGenerating] = useState(false);
  const [gitlabOpen, setGitlabOpen] = useState(false);
  const [gitlabName, setGitlabName] = useState("");
  const [gitlabNamespace, setGitlabNamespace] = useState("");
  const [pushingGitlab, setPushingGitlab] = useState(false);
  const [gitlabError, setGitlabError] = useState<string | null>(null);
  const [projects, setProjects] = useState<ProjectListItem[]>([]);
  const [showProjectDropdown, setShowProjectDropdown] = useState(false);
  const [showExportDropdown, setShowExportDropdown] = useState(false);
  const [loadingProjects, setLoadingProjects] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const [activeId, setActiveId] = useState<string | null>(null);
  const [frictionConfig, setFrictionConfig] = useState<FrictionConfig | null>(null);
  const { allNorms } = useNorms();

  useEffect(() => {
    fetchFrictionConfig().then(setFrictionConfig).catch(() => setFrictionConfig(null));
  }, []);

  type DialogState = { type: "phase"; initial?: Partial<WBSPhase> } | { type: "epic"; parentId: string; initial?: Partial<WBSEpic> } | { type: "story"; parentId: string; initial?: Partial<WBSStory> } | { type: "task"; parentId: string; initial?: Partial<WBSTask> } | null;
  const [dialog, setDialog] = useState<DialogState>(null);

  const load = useCallback(async () => {
    if (projectId === "saving...") {
      setLoading(false);
      setError("Проект ещё не сохранён — обновите данные через пару секунд.");
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const d = await wbsFlatApi.getWBSFlat(projectId);
      setData(d);
      const allIds = new Set<string>();
      d.phases.forEach(p => allIds.add(p.id));
      d.epics.forEach(e => allIds.add(e.id));
      d.stories.forEach(s => allIds.add(s.id));
      setExpanded(allIds);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  }, [projectId]);

  useEffect(() => { load(); }, [load]);

  const tree = useMemo(() => buildTree(data), [data]);
  const summary = useMemo(() => calculateSummary(data), [data]);

  const frictionMultiplier = useMemo(() => {
    if (!frictionConfig) return null;
    return (task: WBSTask) => icorpForCategory(frictionConfig, categoryForRole(task.roleName));
  }, [frictionConfig]);

  const adjustedCost = useMemo(() => {
    if (!frictionMultiplier) return null;
    const total = data.tasks.reduce((s, t) => s + calculateTaskCost(t) * frictionMultiplier(t), 0);
    return Math.round(total);
  }, [data, frictionMultiplier]);

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates })
  );

  const save = useCallback(async () => {
    setSaving(true);
    setError(null);
    setSuccess(null);
    try {
      await wbsFlatApi.putWBSFlat(projectId, data);
      setSuccess("Сохранено");
    } catch (e: any) {
      setError(e.message);
    } finally {
      setSaving(false);
    }
  }, [projectId, data]);

  const loadFromProject = useCallback(async (sourceProjectId: string) => {
    setSyncing(true);
    setError(null);
    setShowProjectDropdown(false);
    try {
      const d = await wbsFlatApi.getWBSFlat(sourceProjectId);
      setData(d);
      const allIds = new Set<string>();
      d.phases.forEach(p => allIds.add(p.id));
      d.epics.forEach(e => allIds.add(e.id));
      d.stories.forEach(s => allIds.add(s.id));
      setExpanded(allIds);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setSyncing(false);
    }
  }, []);

  const syncFromAnalysis = useCallback(async () => {
    setSyncing(true);
    setError(null);
    setShowProjectDropdown(false);
    try {
      const d = await wbsFlatApi.syncWBSFromAnalysis(projectId);
      setData(d);
      const allIds = new Set<string>();
      d.phases.forEach(p => allIds.add(p.id));
      d.epics.forEach(e => allIds.add(e.id));
      d.stories.forEach(s => allIds.add(s.id));
      setExpanded(allIds);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setSyncing(false);
    }
  }, [projectId]);

  const openProjectDropdown = useCallback(async () => {
    if (showProjectDropdown) {
      setShowProjectDropdown(false);
      return;
    }
    setLoadingProjects(true);
    try {
      const list = await listProjects();
      setProjects(list);
      setShowProjectDropdown(true);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setLoadingProjects(false);
    }
  }, [showProjectDropdown]);

  const dropdownRef = useRef<HTMLDivElement>(null);
  const exportDropdownRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!showProjectDropdown) return;
    const handler = (e: MouseEvent) => {
      if (dropdownRef.current && !dropdownRef.current.contains(e.target as Node)) {
        setShowProjectDropdown(false);
      }
    };
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [showProjectDropdown]);

  useEffect(() => {
    if (!showExportDropdown) return;
    const handler = (e: MouseEvent) => {
      if (exportDropdownRef.current && !exportDropdownRef.current.contains(e.target as Node)) {
        setShowExportDropdown(false);
      }
    };
    document.addEventListener("mousedown", handler);
    return () => document.removeEventListener("mousedown", handler);
  }, [showExportDropdown]);

  const buildExportRows = useCallback(() => {
    const rows: string[][] = [];
    rows.push(["Phase", "Epic", "Story", "Ref Code", "Task Name", "Description", "Hours", "Vibecoding Hours", "Norm"]);
    for (const t of data.tasks) {
      const story = data.stories.find(s => s.id === t.storyId);
      const epic = data.epics.find(e => e.id === story?.epicId);
      const phase = data.phases.find(p => p.id === epic?.phaseId);
      rows.push([
        phase?.name || "",
        epic?.name || "",
        story?.name || "",
        t.id,
        t.name || "",
        t.description || story?.description || "",
        String(t.estimatedHours ?? 0),
        String(Math.round((t.estimatedHours ?? 0) * 0.4)),
        t.normId ? `NORM ${t.normId}` : "",
      ]);
    }
    return rows;
  }, [data]);

  const exportCSV = useCallback(() => {
    setShowExportDropdown(false);
    const rows = buildExportRows();
    const bom = "\uFEFF";
    const csv = bom + rows.map(r => r.map(c => `"${c.replace(/"/g, '""')}"`).join(";")).join("\n");
    const blob = new Blob([csv], { type: "text/csv;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "wbs.csv";
    a.click();
    URL.revokeObjectURL(url);
  }, [buildExportRows]);

  const exportExcel = useCallback(() => {
    setShowExportDropdown(false);
    const rows = buildExportRows();
    const ws = XLSX.utils.aoa_to_sheet(rows);
    const wb = XLSX.utils.book_new();
    XLSX.utils.book_append_sheet(wb, ws, "WBS");
    XLSX.writeFile(wb, "wbs.xlsx");
  }, [buildExportRows]);

  const exportTxt = useCallback(() => {
    setShowExportDropdown(false);
    const rows = buildExportRows();
    const txt = rows.map(r => r.join("\t")).join("\n");
    const blob = new Blob([txt], { type: "text/plain;charset=utf-8;" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "wbs.txt";
    a.click();
    URL.revokeObjectURL(url);
  }, [buildExportRows]);

  const exportPdf = useCallback(() => {
    setShowExportDropdown(false);
    const rows = buildExportRows();
    const doc = new jsPDF({ orientation: "landscape", unit: "mm", format: "a4" });
    const headers = rows[0];
    const body = rows.slice(1).map(r => r);
    (doc as any).autoTable({
      head: [headers],
      body,
      styles: { fontSize: 6, cellPadding: 1 },
      headStyles: { fillColor: [6, 182, 212] },
    });
    doc.save("wbs.pdf");
  }, [buildExportRows]);

  const push = useCallback(async () => {
    setPushing(true);
    setError(null);
    setSuccess(null);
    try {
      const r = await wbsFlatApi.pushWBSToEstimator(projectId, { estimatorProjectName: projectName });
      if (r.status === "pushed") {
        setSuccess(`Отправлено в Долю (ID: ${r.estimatorProjectId})`);
      } else if (r.status === "partial") {
        setError(`Частично: ${r.error} (ID: ${r.estimatorProjectId})`);
      } else {
        setError(`Ошибка Доли: ${r.error || "неизвестно"}`);
      }
    } catch (e: any) {
      setError(e.message);
    } finally {
      setPushing(false);
    }
  }, [projectId]);

  const openGitLabExport = useCallback(() => {
    setGitlabName(slugify(projectName || "project") + "-architecture");
    setGitlabNamespace("");
    setGitlabError(null);
    setGitlabOpen(true);
  }, [projectName]);

  const pushGitlab = useCallback(async () => {
    setPushingGitlab(true);
    setError(null);
    setSuccess(null);
    setGitlabError(null);
    try {
      const r = await wbsFlatApi.exportToGitLab(projectId, {
        projectName: gitlabName.trim() || slugify(projectName || "project") + "-architecture",
        displayName: projectName || gitlabName.trim(),
        namespace: gitlabNamespace.trim() || undefined,
      });
      if (r.status === "pushed") {
        setGitlabOpen(false);
        setSuccess(`Экспортировано в GitLab: ${r.gitlabProjectUrl}`);
      } else {
        setGitlabError(r.error || "неизвестная ошибка GitLab");
      }
    } catch (e: any) {
      setGitlabError(e.message);
    } finally {
      setPushingGitlab(false);
    }
  }, [projectId, gitlabName, gitlabNamespace, projectName]);

  const generateTasks = useCallback(async () => {
    setGenerating(true);
    setError(null);
    setSuccess(null);
    try {
      const d = await wbsFlatApi.generateTasks(projectId);
      setData(d);
      setSuccess(`Сгенерировано ${d.tasks.length} задач`);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setGenerating(false);
    }
  }, [projectId]);

  function toggleExpand(id: string) {
    setExpanded(prev => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id); else next.add(id);
      return next;
    });
  }

  function expandAll() {
    const allIds = new Set<string>();
    data.phases.forEach(p => allIds.add(p.id));
    data.epics.forEach(e => allIds.add(e.id));
    data.stories.forEach(s => allIds.add(s.id));
    setExpanded(allIds);
  }

  function collapseAll() {
    setExpanded(new Set());
  }

  function handleDragStart(event: DragStartEvent) {
    setActiveId(String(event.active.id));
  }

  function handleDragEnd(event: DragEndEvent) {
    setActiveId(null);
    const { active, over } = event;
    if (!over || active.id === over.id) return;

    const sortable = active.data.current?.sortable;
    if (!sortable) return;

    const items: string[] = sortable.items;
    const activeIdStr = String(active.id);
    const overIdStr = String(over.id);

    if (!items.includes(overIdStr)) return;

    const oldIdx = items.indexOf(activeIdStr);
    const newIdx = items.indexOf(overIdStr);
    if (oldIdx === -1 || newIdx === -1) return;

    const reordered = arrayMove(items, oldIdx, newIdx);

    const firstId = reordered[0];
    let type: EntityType | null = null;
    if (data.phases.some(p => p.id === firstId)) type = "phases";
    else if (data.epics.some(e => e.id === firstId)) type = "epics";
    else if (data.stories.some(s => s.id === firstId)) type = "stories";
    else if (data.tasks.some(t => t.id === firstId)) type = "tasks";
    if (!type) return;

    setData(prev => {
      const arr = [...prev[type]];
      const newArr = reordered.map((id, idx) => {
        const item = arr.find(i => i.id === id)!;
        return { ...item, orderIndex: idx };
      });
      return { ...prev, [type]: newArr };
    });
  }

  function handleDragCancel() {
    setActiveId(null);
  }

  // --- CRUD ---

  function addEntity(type: EntityType, parentId?: string) {
    if (type === "phases") setDialog({ type: "phase" });
    else if (type === "epics" && parentId) setDialog({ type: "epic", parentId });
    else if (type === "stories" && parentId) setDialog({ type: "story", parentId });
    else if (type === "tasks" && parentId) setDialog({ type: "task", parentId });
  }

  function saveEntity(values: any) {
    const id = values.id || crypto.randomUUID();
    const entity = { ...values, id };

    setData(prev => {
      switch (dialog?.type) {
        case "phase": {
          const item: WBSPhase = { id, projectId, name: entity.name, orderIndex: prev.phases.length, description: entity.description, startDate: entity.startDate, endDate: entity.endDate };
          return { ...prev, phases: [...prev.phases, item] };
        }
        case "epic": {
          const item: WBSEpic = { id, phaseId: dialog.parentId, name: entity.name, orderIndex: prev.epics.length, description: entity.description, businessValue: entity.businessValue };
          const newEpics = [...prev.epics, item];
          setExpanded(ex => { const n = new Set(ex); n.add(dialog.parentId); return n; });
          return { ...prev, epics: newEpics };
        }
        case "story": {
          const item: WBSStory = { id, epicId: dialog.parentId, name: entity.name, orderIndex: prev.stories.length, description: entity.description, acceptanceCriteria: entity.acceptanceCriteria, constraints: entity.constraints, complexityLabel: entity.complexityLabel };
          const newStories = [...prev.stories, item];
          setExpanded(ex => { const n = new Set(ex); n.add(dialog.parentId); return n; });
          return { ...prev, stories: newStories };
        }
        case "task": {
          const item: WBSTask = { id, storyId: dialog.parentId, name: entity.name, estimatedHours: entity.estimatedHours ?? 0, orderIndex: prev.tasks.length, description: entity.description, roleId: entity.roleId, roleName: entity.roleName, dailyHours: entity.dailyHours, customRate: entity.customRate, riskMultiplier: entity.riskMultiplier, acceptanceCriteria: entity.acceptanceCriteria, constraints: entity.constraints, startDate: entity.startDate, endDate: entity.endDate };
          const newTasks = [...prev.tasks, item];
          setExpanded(ex => { const n = new Set(ex); n.add(dialog.parentId); return n; });
          return { ...prev, tasks: newTasks };
        }
        default:
          return prev;
      }
    });

    setDialog(null);
  }

  function editEntity(type: EntityType, id: string) {
    const item = data[type].find(i => i.id === id);
    if (!item) return;
    if (type === "phases") setDialog({ type: "phase", initial: item as WBSPhase });
    else if (type === "epics") setDialog({ type: "epic", parentId: (item as WBSEpic).phaseId, initial: item as WBSEpic });
    else if (type === "stories") setDialog({ type: "story", parentId: (item as WBSStory).epicId, initial: item as WBSStory });
    else if (type === "tasks") setDialog({ type: "task", parentId: (item as WBSTask).storyId, initial: item as WBSTask });
  }

  function updateEntity(values: any) {
    const { id } = values;
    if (!id) return;

    setData(prev => {
      switch (dialog?.type) {
        case "phase": {
          return { ...prev, phases: prev.phases.map(p => p.id === id ? { ...p, ...values } : p) };
        }
        case "epic": {
          return { ...prev, epics: prev.epics.map(e => e.id === id ? { ...e, ...values } : e) };
        }
        case "story": {
          return { ...prev, stories: prev.stories.map(s => s.id === id ? { ...s, ...values } : s) };
        }
        case "task": {
          return { ...prev, tasks: prev.tasks.map(t => t.id === id ? { ...t, ...values } : t) };
        }
        default:
          return prev;
      }
    });

    setDialog(null);
  }

  function deleteEntity(type: EntityType, id: string) {
    setData(prev => {
      switch (type) {
        case "phases": {
          const epicIds = prev.epics.filter(e => e.phaseId === id).map(e => e.id);
          const storyIds = prev.stories.filter(s => epicIds.includes(s.epicId)).map(s => s.id);
          return {
            phases: prev.phases.filter(p => p.id !== id).map((p, i) => ({ ...p, orderIndex: i })),
            epics: prev.epics.filter(e => e.phaseId !== id),
            stories: prev.stories.filter(s => !epicIds.includes(s.epicId)),
            tasks: prev.tasks.filter(t => !storyIds.includes(t.storyId)),
          };
        }
        case "epics": {
          const storyIds = prev.stories.filter(s => s.epicId === id).map(s => s.id);
          return {
            ...prev,
            epics: prev.epics.filter(e => e.id !== id).map((e, i) => ({ ...e, orderIndex: i })),
            stories: prev.stories.filter(s => s.epicId !== id),
            tasks: prev.tasks.filter(t => !storyIds.includes(t.storyId)),
          };
        }
        case "stories": {
          return {
            ...prev,
            stories: prev.stories.filter(s => s.id !== id).map((s, i) => ({ ...s, orderIndex: i })),
            tasks: prev.tasks.filter(t => t.storyId !== id),
          };
        }
        case "tasks": {
          return {
            ...prev,
            tasks: prev.tasks.filter(t => t.id !== id).map((t, i) => ({ ...t, orderIndex: i })),
          };
        }
        default:
          return prev;
      }
    });
  }

  const activeEntity = useMemo(() => {
    if (!activeId) return null;
    for (const arr of [data.phases, data.epics, data.stories, data.tasks]) {
      const found = arr.find(i => i.id === activeId);
      if (found) return found;
    }
    return null;
  }, [activeId, data]);

  if (loading) {
    return <div className="flex items-center justify-center h-full">
      <div className="flex items-center gap-2 text-muted">
        <RefreshCw className="w-4 h-4 animate-spin" />
        <span className="text-[11px] font-mono">Загрузка WBS...</span>
      </div>
    </div>;
  }

  return (
    <div className="flex flex-col h-full">
      {/* Header */}
      <div className="flex items-center gap-3 px-4 py-2.5 border-b border-panel bg-panel/40">
        <FolderKanban className="w-4 h-4 text-cyan-400" />
        <span className="text-[10px] font-mono text-secondary uppercase tracking-wider">Структура / WBS</span>

        <div className="flex items-center gap-2 text-[9px] font-mono text-muted">
          <span>{summary.phaseCount} фаз</span>
          <span className="text-subtle">·</span>
          <span>{summary.epicCount} эпиков</span>
          <span className="text-subtle">·</span>
          <span>{summary.storyCount} историй</span>
          <span className="text-subtle">·</span>
          <span>{summary.taskCount} задач</span>
          {data.tasks.some(t => t.normId) && (
            <>
              <span className="text-subtle">·</span>
              <span className="text-amber-400">{data.tasks.filter(t => t.normId).length} из норм</span>
            </>
          )}
        </div>

        <div className="flex items-center gap-2 text-[9px] font-mono border-l border-panel pl-3">
          <span className="text-muted">Всего часов:</span>
          <span className="text-primary font-semibold">{summary.totalHours}</span>
          <span className="text-muted">Базовая стоимость:</span>
          <span className="text-emerald-400 font-semibold">{summary.totalCost.toLocaleString("ru-RU")} ₽</span>
          {adjustedCost != null && adjustedCost !== summary.totalCost && (
            <>
              <span className="text-subtle">·</span>
              <span className="text-muted">С учётом трения:</span>
              <span className="text-emerald-300 font-semibold">{adjustedCost.toLocaleString("ru-RU")} ₽</span>
            </>
          )}
        </div>

        <div className="flex-1" />

        <button onClick={() => addEntity("phases")} className="px-2.5 py-1.5 text-[9px] font-mono rounded bg-accent/10 text-accent hover:bg-accent/20 border border-accent/20 transition-colors flex items-center gap-1">
          <Plus className="w-3 h-3" /> Фазу
        </button>
        <div className="relative" ref={dropdownRef}>
          <button onClick={openProjectDropdown} disabled={syncing} className="px-2.5 py-1.5 text-[9px] font-mono rounded bg-amber-900/20 text-amber-400 hover:bg-amber-900/30 border border-amber-800/30 transition-colors flex items-center gap-1 disabled:opacity-50">
            <RefreshCw className={`w-3 h-3 ${syncing ? "animate-spin" : ""}`} />
            {syncing ? "..." : "Извлечь"}
            <ChevronDown className="w-2.5 h-2.5" />
          </button>
          {showProjectDropdown && (
            <div className="absolute top-full left-0 mt-1 w-72 max-h-64 overflow-y-auto bg-panel border border-border rounded-lg shadow-xl z-50 py-1">
              <button onClick={syncFromAnalysis} className="w-full px-3 py-2 text-[10px] font-mono text-amber-400 hover:bg-amber-900/20 text-left flex items-center gap-2 border-b border-border/50">
                <RefreshCw className="w-3 h-3" />
                Извлечь из анализа
              </button>
              {projects.length === 0 && !loadingProjects && (
                <div className="px-3 py-2 text-[9px] font-mono text-muted">Нет сохранённых проектов</div>
              )}
              {loadingProjects && (
                <div className="px-3 py-2 text-[9px] font-mono text-muted">Загрузка...</div>
              )}
              {projects.map(p => (
                <button key={p.id} onClick={() => loadFromProject(p.id)} className="w-full px-3 py-2 text-[10px] font-mono text-secondary hover:bg-panel-hover text-left truncate border-b border-border/20 last:border-0">
                  {p.author}
                </button>
              ))}
            </div>
          )}
        </div>
        <button onClick={generateTasks} disabled={generating} className="px-2.5 py-1.5 text-[9px] font-mono rounded bg-violet-900/20 text-violet-400 hover:bg-violet-900/30 border border-violet-800/30 transition-colors flex items-center gap-1 disabled:opacity-50">
          <ListChecks className={`w-3 h-3 ${generating ? "animate-pulse" : ""}`} />
          {generating ? "..." : "Перегенерировать задачи"}
        </button>
        <div className="relative" ref={exportDropdownRef}>
          <button onClick={() => setShowExportDropdown(!showExportDropdown)} className="px-2.5 py-1.5 text-[9px] font-mono rounded bg-sky-900/20 text-sky-400 hover:bg-sky-900/30 border border-sky-800/30 transition-colors flex items-center gap-1">
            <Download className="w-3 h-3" />
            Экспорт
            <ChevronDown className="w-2.5 h-2.5" />
          </button>
          {showExportDropdown && (
            <div className="absolute top-full left-0 mt-1 w-44 bg-panel border border-border rounded-lg shadow-xl z-50 py-1">
              <button onClick={exportCSV} className="w-full px-3 py-2 text-[10px] font-mono text-secondary hover:bg-panel-hover text-left flex items-center gap-2">
                <FileSpreadsheet className="w-3 h-3 text-sky-400" />
                CSV
              </button>
              <button onClick={exportExcel} className="w-full px-3 py-2 text-[10px] font-mono text-secondary hover:bg-panel-hover text-left flex items-center gap-2">
                <FileType className="w-3 h-3 text-emerald-400" />
                Excel (.xlsx)
              </button>
              <button onClick={exportTxt} className="w-full px-3 py-2 text-[10px] font-mono text-secondary hover:bg-panel-hover text-left flex items-center gap-2">
                <FileText className="w-3 h-3 text-amber-400" />
                TXT
              </button>
              <button onClick={exportPdf} className="w-full px-3 py-2 text-[10px] font-mono text-secondary hover:bg-panel-hover text-left flex items-center gap-2">
                <FileDown className="w-3 h-3 text-red-400" />
                PDF
              </button>
            </div>
          )}
        </div>
        <button onClick={push} disabled={pushing} className="px-2.5 py-1.5 text-[9px] font-mono rounded bg-emerald-900/20 text-emerald-400 hover:bg-emerald-900/30 border border-emerald-800/30 transition-colors flex items-center gap-1 disabled:opacity-50">
          <Upload className={`w-3 h-3 ${pushing ? "animate-bounce" : ""}`} />
          {pushing ? "..." : "В Долю"}
        </button>
        <button onClick={openGitLabExport} className="px-2.5 py-1.5 text-[9px] font-mono rounded bg-orange-900/20 text-orange-400 hover:bg-orange-900/30 border border-orange-800/30 transition-colors flex items-center gap-1">
          <GitBranch className="w-3 h-3" />
          В GitLab
        </button>
        <button onClick={save} disabled={saving} className="px-3 py-1.5 text-[9px] font-mono rounded bg-cyan-950/40 text-cyan-300 hover:bg-cyan-900/60 border border-cyan-800/40 transition-colors flex items-center gap-1 disabled:opacity-50">
          <Save className="w-3 h-3" />
          {saving ? "..." : "Сохранить в базу"}
        </button>
      </div>

      {/* Expand/Collapse bar */}
      <div className="flex items-center gap-2 px-4 py-1 border-b border-panel/40 bg-panel/20">
        <button onClick={expandAll} className="text-[8px] font-mono text-muted hover:text-primary transition-colors">Развернуть всё</button>
        <span className="text-[8px] text-subtle">·</span>
        <button onClick={collapseAll} className="text-[8px] font-mono text-muted hover:text-primary transition-colors">Свернуть всё</button>
      </div>

      {/* Messages */}
      {error && (
        <div className="mx-4 mt-2 px-3 py-1.5 text-[10px] font-mono text-red-400 bg-red-950/30 border border-red-900/40 rounded">{error}</div>
      )}
      {success && (
        <div className="mx-4 mt-2 px-3 py-1.5 text-[10px] font-mono text-emerald-400 bg-emerald-950/30 border border-emerald-900/40 rounded">{success}</div>
      )}

      {/* Tree */}
      <div className="flex-1 overflow-y-auto">
        {tree.length === 0 ? (
          <div className="p-8 text-center text-[10px] font-mono text-muted">
            <Layers className="w-8 h-8 mx-auto mb-2 opacity-40" />
            <p>Нет элементов WBS</p>
            <p className="mt-1">Нажмите «Из анализа» для генерации или «Фазу» для создания вручную</p>
          </div>
        ) : (
          <DndContext sensors={sensors} collisionDetection={closestCenter} onDragStart={handleDragStart} onDragEnd={handleDragEnd} onDragCancel={handleDragCancel}>
            <SortableContext items={tree.map(p => p.id)} strategy={verticalListSortingStrategy}>
              {tree.map(phase => (
                <PhaseRow key={phase.id} phase={phase} expanded={expanded.has(phase.id)} onToggle={() => toggleExpand(phase.id)} onAddEpic={() => addEntity("epics", phase.id)} onEdit={() => editEntity("phases", phase.id)} onDelete={() => deleteEntity("phases", phase.id)}>
                  <SortableContext items={phase.epics.map(e => e.id)} strategy={verticalListSortingStrategy}>
                    {phase.epics.map(epic => (
                      <EpicRow key={epic.id} epic={epic} expanded={expanded.has(epic.id)} onToggle={() => toggleExpand(epic.id)} onAddStory={() => addEntity("stories", epic.id)} onEdit={() => editEntity("epics", epic.id)} onDelete={() => deleteEntity("epics", epic.id)}>
                        <SortableContext items={epic.stories.map(s => s.id)} strategy={verticalListSortingStrategy}>
                          {epic.stories.map(story => (
                            <StoryRow key={story.id} story={story} expanded={expanded.has(story.id)} onToggle={() => toggleExpand(story.id)} onAddTask={() => addEntity("tasks", story.id)} onEdit={() => editEntity("stories", story.id)} onDelete={() => deleteEntity("stories", story.id)}>
                              <SortableContext items={story.tasks.map(t => t.id)} strategy={verticalListSortingStrategy}>
                                {story.tasks.map(task => (
                                  <TaskRow key={task.id} task={task} onEdit={() => editEntity("tasks", task.id)} onDelete={() => deleteEntity("tasks", task.id)} />
                                ))}
                              </SortableContext>
                            </StoryRow>
                          ))}
                        </SortableContext>
                      </EpicRow>
                    ))}
                  </SortableContext>
                </PhaseRow>
              ))}
            </SortableContext>
            <DragOverlay>
              {activeEntity ? (
                <div className="bg-panel border border-accent/30 rounded px-3 py-1.5 shadow-lg flex items-center gap-2">
                  <span className="text-[10px] font-mono text-primary">{activeEntity.name || "..."}</span>
                </div>
              ) : null}
            </DragOverlay>
          </DndContext>
        )}
      </div>

      {/* Dialogs */}
      <PhaseDialog
        open={dialog?.type === "phase"}
        initial={dialog?.type === "phase" ? dialog.initial : undefined}
        onSave={vals => { const d = dialog; if (d?.type === "phase") { d.initial?.id ? updateEntity({ id: d.initial.id, ...vals }) : saveEntity(vals); } }}
        onClose={() => setDialog(null)}
      />
      <EpicDialog
        open={dialog?.type === "epic"}
        initial={dialog?.type === "epic" ? dialog.initial : undefined}
        onSave={vals => { const d = dialog; if (d?.type === "epic") { d.initial?.id ? updateEntity({ id: d.initial.id, ...vals }) : saveEntity(vals); } }}
        onClose={() => setDialog(null)}
      />
      <StoryDialog
        open={dialog?.type === "story"}
        initial={dialog?.type === "story" ? dialog.initial : undefined}
        onSave={vals => { const d = dialog; if (d?.type === "story") { d.initial?.id ? updateEntity({ id: d.initial.id, ...vals }) : saveEntity(vals); } }}
        onClose={() => setDialog(null)}
      />
      <TaskDialog
        open={dialog?.type === "task"}
        initial={dialog?.type === "task" ? dialog.initial : undefined}
        norms={allNorms}
        onSave={vals => { const d = dialog; if (d?.type === "task") { d.initial?.id ? updateEntity({ id: d.initial.id, ...vals }) : saveEntity(vals); } }}
        onClose={() => setDialog(null)}
      />

      {/* GitLab export modal */}
      {gitlabOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4">
          <div className="bg-panel border border-border rounded-lg shadow-2xl w-[440px] p-4">
            <div className="flex items-center justify-between mb-3">
              <h3 className="text-xs font-mono font-bold text-primary flex items-center gap-2">
                <GitBranch className="w-3.5 h-3.5 text-orange-400" />
                Экспорт архитектуры в GitLab
              </h3>
              <button onClick={() => setGitlabOpen(false)} className="text-muted hover:text-primary">
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <label className="block text-[9px] uppercase tracking-wider text-muted font-mono mb-1">
              Название проекта (путь)
            </label>
            <input
              value={gitlabName}
              onChange={e => setGitlabName(e.target.value)}
              className="w-full bg-input border border-panel rounded px-2 py-1.5 text-xs text-primary font-mono outline-none focus:border-orange-700"
              placeholder="project-architecture"
            />
            <label className="block text-[9px] uppercase tracking-wider text-muted font-mono mb-1 mt-3">
              Группа / namespace (необязательно)
            </label>
            <input
              value={gitlabNamespace}
              onChange={e => setGitlabNamespace(e.target.value)}
              className="w-full bg-input border border-panel rounded px-2 py-1.5 text-xs text-primary font-mono outline-none focus:border-orange-700"
              placeholder="architects или пусто (личный неймспейс)"
            />
            <p className="text-[9px] font-mono text-muted mt-3 leading-relaxed">
              Будет создан новый проект GitLab (internal) с папкой architecture/: CI/CD, схемы C4 (puml + png),
              отчёт, нулевой ADR на основе расчёта WBS и PRD.
            </p>
            {gitlabError && (
              <div className="mt-2 px-3 py-1.5 text-[10px] font-mono text-red-400 bg-red-950/30 border border-red-900/40 rounded break-all">
                {gitlabError}
              </div>
            )}
            <div className="flex justify-end gap-2 mt-4">
              <button onClick={() => setGitlabOpen(false)} disabled={pushingGitlab} className="px-3 py-1.5 text-[10px] font-mono rounded border border-panel text-muted hover:text-primary transition-colors">
                Отмена
              </button>
              <button onClick={pushGitlab} disabled={pushingGitlab} className="px-3 py-1.5 text-[10px] font-mono rounded bg-orange-900/40 text-orange-300 hover:bg-orange-900/60 border border-orange-800/40 transition-colors flex items-center gap-1.5 disabled:opacity-50">
                <GitBranch className="w-3 h-3" />
                {pushingGitlab ? "Создание..." : "Создать и экспортировать"}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
