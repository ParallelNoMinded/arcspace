import { useState, useEffect, useCallback } from "react";
import type { WBSFlatData, WBSPhase, WBSEpic, WBSStory, WBSTask } from "../types";
import * as wbsFlatApi from "../services/wbsFlatApi";
import { Plus, ChevronUp, ChevronDown, Save, RefreshCw, Upload, GripVertical } from "lucide-react";

type EntityType = "phases" | "epics" | "stories" | "tasks";

interface WBSEditorFlatProps {
  projectId: string;
}

const LABELS: Record<EntityType, string> = {
  phases: "Фазы",
  epics: "Эпики",
  stories: "Истории",
  tasks: "Задачи",
};

export function WBSEditorFlat({ projectId }: WBSEditorFlatProps) {
  const [data, setData] = useState<WBSFlatData>({ phases: [], epics: [], stories: [], tasks: [] });
  const [activeTab, setActiveTab] = useState<EntityType>("phases");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [pushing, setPushing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const [editId, setEditId] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const d = await wbsFlatApi.getWBSFlat(projectId);
      setData(d);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  }, [projectId]);

  useEffect(() => { load(); }, [load]);

  const save = useCallback(async () => {
    setSaving(true);
    setError(null);
    try {
      await wbsFlatApi.putWBSFlat(projectId, data);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setSaving(false);
    }
  }, [projectId, data]);

  const sync = useCallback(async () => {
    setSyncing(true);
    setError(null);
    try {
      const d = await wbsFlatApi.syncWBSFromAnalysis(projectId);
      setData(d);
    } catch (e: any) {
      setError(e.message);
    } finally {
      setSyncing(false);
    }
  }, [projectId]);

  const push = useCallback(async () => {
    setPushing(true);
    setError(null);
    setSuccess(null);
    try {
      const r = await wbsFlatApi.pushWBSToEstimator(projectId);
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

  const moveItem = useCallback((type: EntityType, index: number, dir: -1 | 1) => {
    setData(prev => {
      const arr = [...prev[type]];
      const target = index + dir;
      if (target < 0 || target >= arr.length) return prev;
      [arr[index], arr[target]] = [arr[target], arr[index]];
      arr.forEach((item, i) => { item.orderIndex = i; });
      return { ...prev, [type]: arr };
    });
  }, []);

  const addItem = useCallback((type: EntityType) => {
    const id = crypto.randomUUID();
    setData(prev => {
      switch (type) {
        case "phases": {
          const item: WBSPhase = { id, projectId, name: "Новая фаза", orderIndex: prev.phases.length };
          return { ...prev, phases: [...prev.phases, item] };
        }
        case "epics": {
          const phaseId = prev.phases[0]?.id || "";
          const item: WBSEpic = { id, phaseId, name: "Новый эпик", orderIndex: prev.epics.length };
          return { ...prev, epics: [...prev.epics, item] };
        }
        case "stories": {
          const epicId = prev.epics[0]?.id || "";
          const item: WBSStory = { id, epicId, name: "Новая история", orderIndex: prev.stories.length };
          return { ...prev, stories: [...prev.stories, item] };
        }
        case "tasks": {
          const storyId = prev.stories[0]?.id || "";
          const item: WBSTask = { id, storyId, name: "Новая задача", estimatedHours: 0, orderIndex: prev.tasks.length };
          return { ...prev, tasks: [...prev.tasks, item] };
        }
      }
      return prev;
    });
    setEditId(id);
  }, [projectId]);

  const deleteItem = useCallback((type: EntityType, id: string) => {
    setData(prev => ({
      ...prev,
      [type]: prev[type].filter(i => i.id !== id).map((i, idx) => ({ ...i, orderIndex: idx })),
    }));
  }, []);

  const updateField = useCallback((type: EntityType, id: string, field: string, value: any) => {
    setData(prev => ({
      ...prev,
      [type]: prev[type].map(i => i.id === id ? { ...i, [field]: value } : i),
    }));
  }, []);

  const renderRow = (item: any, index: number, type: EntityType) => {
    const isEditing = editId === item.id;
    const fields = getFields(type);
    return (
      <div key={item.id} className="flex items-center gap-2 py-1.5 px-2 border-b border-panel/60 hover:bg-elevated/30 group">
        <GripVertical className="w-3 h-3 text-muted cursor-grab opacity-0 group-hover:opacity-100 transition-opacity flex-shrink-0" />
        <button onClick={() => moveItem(type, index, -1)} className="p-0.5 text-muted hover:text-cyan-300 disabled:opacity-20 flex-shrink-0" disabled={index === 0}>
          <ChevronUp className="w-3 h-3" />
        </button>
        <button onClick={() => moveItem(type, index, 1)} className="p-0.5 text-muted hover:text-cyan-300 disabled:opacity-20 flex-shrink-0" disabled={index === data[type].length - 1}>
          <ChevronDown className="w-3 h-3" />
        </button>
        <span className="text-[10px] font-mono text-muted w-6 flex-shrink-0">{index + 1}</span>
        {fields.map(f => (
          isEditing ? (
            <input
              key={f.key}
              type={f.type === "number" ? "number" : "text"}
              value={String(item[f.key] ?? "")}
              onChange={e => updateField(type, item.id, f.key, f.type === "number" ? parseFloat(e.target.value) || 0 : e.target.value)}
              className="flex-1 min-w-0 bg-page border border-subtle rounded px-2 py-0.5 text-[11px] font-mono text-primary outline-none focus:border-cyan-600"
              autoFocus
            />
          ) : (
            <span
              key={f.key}
              onClick={() => setEditId(item.id)}
              className="flex-1 min-w-0 truncate text-[11px] font-mono text-secondary cursor-pointer hover:text-primary transition-colors"
              title={String(item[f.key] ?? "")}
            >
              {String(item[f.key] ?? "") || <span className="text-muted italic">пусто</span>}
            </span>
          )
        ))}
        {isEditing && (
          <button onClick={() => setEditId(null)} className="text-[10px] font-mono text-cyan-400 hover:text-cyan-300 flex-shrink-0">OK</button>
        )}
        <button onClick={() => deleteItem(type, item.id)} className="p-0.5 text-muted hover:text-red-400 opacity-0 group-hover:opacity-100 transition-opacity flex-shrink-0 text-[10px] font-mono">✕</button>
      </div>
    );
  };

  const list = data[activeTab];

  if (loading) {
    return <div className="p-6 text-xs font-mono text-muted">Загрузка WBS...</div>;
  }

  return (
    <div className="flex flex-col h-full">
      <div className="flex items-center gap-2 px-4 py-2 border-b border-panel bg-panel/40">
        <span className="text-[10px] font-mono text-muted uppercase tracking-wider">WBS Flat Editor</span>
        <div className="flex-1" />
        <button onClick={sync} disabled={syncing} className="px-2 py-1 text-[10px] font-mono rounded bg-accent/10 text-accent hover:bg-accent/20 border border-accent/20 transition-colors flex items-center gap-1 disabled:opacity-50">
          <RefreshCw className={`w-3 h-3 ${syncing ? "animate-spin" : ""}`} />
          {syncing ? "Синхр..." : "Извлечь"}
        </button>
        <button onClick={push} disabled={pushing} className="px-2 py-1 text-[10px] font-mono rounded bg-emerald-900/20 text-emerald-400 hover:bg-emerald-900/30 border border-emerald-800/30 transition-colors flex items-center gap-1 disabled:opacity-50">
          <Upload className={`w-3 h-3 ${pushing ? "animate-bounce" : ""}`} />
          {pushing ? "..." : "В Долю"}
        </button>
        <button onClick={save} disabled={saving} className="px-3 py-1 text-[10px] font-mono rounded bg-cyan-950/40 text-cyan-300 hover:bg-cyan-900/60 border border-cyan-800/40 transition-colors flex items-center gap-1 disabled:opacity-50">
          <Save className="w-3 h-3" />
          {saving ? "Сохранение..." : "Сохранить"}
        </button>
      </div>

      {error && (
        <div className="mx-4 mt-2 px-3 py-1.5 text-[10px] font-mono text-red-400 bg-red-950/30 border border-red-900/40 rounded">
          {error}
        </div>
      )}
      {success && (
        <div className="mx-4 mt-2 px-3 py-1.5 text-[10px] font-mono text-emerald-400 bg-emerald-950/30 border border-emerald-900/40 rounded">
          {success}
        </div>
      )}

      <div className="flex gap-0 border-b border-panel bg-panel/20 px-4">
        {(Object.keys(LABELS) as EntityType[]).map(tab => (
          <button
            key={tab}
            onClick={() => setActiveTab(tab)}
            className={`px-4 py-2 text-[10px] font-mono uppercase tracking-wider transition-colors border-b-2 ${
              activeTab === tab
                ? "border-cyan-400 text-cyan-300 bg-cyan-950/20"
                : "border-transparent text-secondary hover:text-primary"
            }`}
          >
            {LABELS[tab]}
            <span className="ml-1.5 text-[9px] text-muted">({data[tab].length})</span>
          </button>
        ))}
        <div className="flex-1" />
        <button onClick={() => addItem(activeTab)} className="px-3 py-2 text-[10px] font-mono text-muted hover:text-accent transition-colors flex items-center gap-1">
          <Plus className="w-3 h-3" />
          Добавить
        </button>
      </div>

      <div className="flex-1 overflow-y-auto">
        {list.length === 0 ? (
          <div className="p-6 text-center text-[10px] font-mono text-muted">
            Нет элементов. Нажмите «Добавить» или «Извлечь» для заполнения.
          </div>
        ) : (
          list.map((item, idx) => renderRow(item, idx, activeTab))
        )}
      </div>
    </div>
  );
}

function getFields(type: EntityType): { key: string; label: string; type: string }[] {
  switch (type) {
    case "phases":
      return [
        { key: "name", label: "Название", type: "text" },
        { key: "description", label: "Описание", type: "text" },
      ];
    case "epics":
      return [
        { key: "name", label: "Название", type: "text" },
        { key: "businessValue", label: "Ценность", type: "text" },
      ];
    case "stories":
      return [
        { key: "name", label: "Название", type: "text" },
        { key: "acceptanceCriteria", label: "Критерии", type: "text" },
      ];
    case "tasks":
      return [
        { key: "name", label: "Название", type: "text" },
        { key: "estimatedHours", label: "Часы", type: "number" },
      ];
  }
}
