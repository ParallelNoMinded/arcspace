import { useCallback, useEffect, useMemo, useState } from "react";
import { X, AlertTriangle, Plus, Pencil, Trash2 } from "lucide-react";
import type { OutlineNode } from "./outline-tree";
import * as store from "../wbs-store";

interface Role {
  id: string;
  name: string;
  labelRu?: string | null;
  isActive: boolean;
}

interface RiskDTO {
  id: string;
  scopeLevel: "project" | "phase" | "epic" | "story" | "task";
  phaseId?: string | null;
  projectId?: string | null;
  epicId?: string | null;
  storyId?: string | null;
  taskId?: string | null;
  type: "technical" | "business" | "resource" | "external";
  title: string;
  description?: string | null;
  probability: number;
  impact: "low" | "medium" | "high" | "critical";
  multiplier: number;
  mitigationPlan?: string | null;
}

interface OutlineDetailPanelProps {
  node: OutlineNode | null;
  projectId: string;
  roles: Role[];
  onChange: (patch: Partial<OutlineNode>) => void;
  onClose: () => void;
  /** Callback: дельта (+1 / -1) на счётчик рисков для node — чтобы синхронизировать
   * UI-бейджик ⚠N на строке Outline без полного refresh tree. */
  onRiskCountDelta?: (nodeId: string, delta: number) => void;
}

const COMPLEXITY_OPTIONS = ["", "XS", "S", "M", "L", "XL"];

const RISK_TYPE_LABEL: Record<RiskDTO["type"], string> = {
  technical: "Техн.",
  business: "Бизнес",
  resource: "Ресурс",
  external: "Внешн.",
};

const RISK_IMPACT_LABEL: Record<RiskDTO["impact"], string> = {
  low: "Низкий",
  medium: "Средний",
  high: "Высокий",
  critical: "Критич.",
};

const RISK_IMPACT_COLOR: Record<RiskDTO["impact"], string> = {
  low: "bg-blue-100 text-blue-800",
  medium: "bg-yellow-100 text-yellow-800",
  high: "bg-orange-100 text-orange-800",
  critical: "bg-red-100 text-red-800",
};

const RISK_TYPE_COLOR: Record<RiskDTO["type"], string> = {
  technical: "bg-purple-100 text-purple-800",
  business: "bg-green-100 text-green-800",
  resource: "bg-blue-100 text-blue-800",
  external: "bg-gray-100 text-gray-700",
};

/**
 * Правая панель с полным набором полей для выбранной строки.
 * Поля type-specific: phase → даты+description, epic → businessValue/assumptions,
 * story → acceptanceCriteria/constraints/complexity, task → role/hours/criteria/...
 *
 * Изменения базовых полей уходят через onChange наружу — родитель (WBSOutlineView)
 * делает оптимистичное обновление + debounced PUT.
 *
 * Управление рисками — внутри панели (фидбек архитектора: «чтобы было меньше
 * перемещений между вкладками»). List/add/edit/delete без перехода на /risks.
 */
export function OutlineDetailPanel({
  node,
  projectId,
  roles,
  onChange,
  onClose,
  onRiskCountDelta,
}: OutlineDetailPanelProps) {
  if (!node) return null;

  return (
    <aside className="w-[400px] shrink-0 border-l bg-white flex flex-col h-full overflow-hidden">
      <header className="flex items-center justify-between px-4 py-2 border-b">
        <div className="flex items-center gap-2">
          <span className="text-xs uppercase tracking-wide text-gray-400">{TYPE_LABEL[node.type]}</span>
          <span className="text-sm font-medium text-gray-700 truncate">{node.name || "—"}</span>
        </div>
        <button
          onClick={onClose}
          className="w-6 h-6 rounded hover:bg-gray-100 flex items-center justify-center text-gray-500"
          title="Закрыть (Alt+D)"
        >
          <X className="h-4 w-4" />
        </button>
      </header>

      <div className="flex-1 overflow-y-auto p-4 space-y-4 text-sm">
        <Field label="Название">
          <input
            value={node.name}
            onChange={(e) => onChange({ name: e.target.value })}
            className="w-full px-2 py-1.5 border rounded focus:outline-none focus:ring-2 focus:ring-blue-300"
          />
        </Field>

        <Field label="Описание">
          <textarea
            value={node.description ?? ""}
            onChange={(e) => onChange({ description: e.target.value })}
            rows={3}
            className="w-full px-2 py-1.5 border rounded focus:outline-none focus:ring-2 focus:ring-blue-300 font-sans"
          />
        </Field>

        {node.type === "phase" && (
          <div className="grid grid-cols-2 gap-3">
            <Field label="Старт">
              <input
                type="date"
                value={node.startDate ?? ""}
                onChange={(e) => onChange({ startDate: e.target.value || null })}
                className="w-full px-2 py-1.5 border rounded"
              />
            </Field>
            <Field label="Конец">
              <input
                type="date"
                value={node.endDate ?? ""}
                onChange={(e) => onChange({ endDate: e.target.value || null })}
                className="w-full px-2 py-1.5 border rounded"
              />
            </Field>
          </div>
        )}

        {node.type === "epic" && (
          <>
            <Field label="Бизнес-ценность">
              <textarea
                value={node.businessValue ?? ""}
                onChange={(e) => onChange({ businessValue: e.target.value })}
                rows={2}
                className="w-full px-2 py-1.5 border rounded font-sans"
              />
            </Field>
            <Field label="Допущения">
              <textarea
                value={node.assumptions ?? ""}
                onChange={(e) => onChange({ assumptions: e.target.value })}
                rows={2}
                className="w-full px-2 py-1.5 border rounded font-sans"
              />
            </Field>
          </>
        )}

        {(node.type === "story" || node.type === "task") && (
          <>
            <Field label="Образ результата">
              <textarea
                value={node.acceptanceCriteria ?? ""}
                onChange={(e) => onChange({ acceptanceCriteria: e.target.value })}
                rows={3}
                placeholder="Что должно быть сделано/работать/выглядеть так-то"
                className="w-full px-2 py-1.5 border rounded font-sans"
              />
            </Field>
            <Field label="Ограничения / стопы">
              <textarea
                value={node.constraints ?? ""}
                onChange={(e) => onChange({ constraints: e.target.value })}
                rows={3}
                placeholder="Что препятствует реализации, технические ограничения"
                className="w-full px-2 py-1.5 border rounded font-sans"
              />
            </Field>
          </>
        )}

        {node.type === "story" && (
          <Field label="Сложность">
            <select
              value={node.complexityLabel ?? ""}
              onChange={(e) => onChange({ complexityLabel: e.target.value || null })}
              className="w-full px-2 py-1.5 border rounded bg-white"
            >
              {COMPLEXITY_OPTIONS.map((c) => (
                <option key={c} value={c}>
                  {c || "—"}
                </option>
              ))}
            </select>
          </Field>
        )}

        {node.type === "task" && (
          <div className="grid grid-cols-2 gap-3">
            <Field label="Роль">
              <select
                value={node.roleId ?? ""}
                onChange={(e) => {
                  const role = roles.find((r) => r.id === e.target.value);
                  onChange({
                    roleId: e.target.value || null,
                    roleName: role ? (role.labelRu ?? role.name) : null,
                  });
                }}
                className="w-full px-2 py-1.5 border rounded bg-white"
              >
                <option value="">—</option>
                {roles
                  .filter((r) => r.isActive)
                  .map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.labelRu ?? r.name}
                    </option>
                  ))}
              </select>
            </Field>
            <Field label="Часы (оценка)">
              <input
                type="number"
                min={0}
                step={0.5}
                value={node.estimatedHours ?? ""}
                onChange={(e) => {
                  const v = parseFloat(e.target.value);
                  onChange({ estimatedHours: isNaN(v) ? null : v });
                }}
                onWheel={(e) => e.currentTarget.blur()}
                className="w-full px-2 py-1.5 border rounded [appearance:textfield] [&::-webkit-inner-spin-button]:appearance-none [&::-webkit-outer-spin-button]:appearance-none"
              />
            </Field>
            <Field label="Часов в день">
              <input
                type="number"
                min={1}
                max={8}
                step={0.5}
                value={node.dailyHours ?? ""}
                onChange={(e) => {
                  const v = parseFloat(e.target.value);
                  onChange({ dailyHours: isNaN(v) ? null : v });
                }}
                className="w-full px-2 py-1.5 border rounded"
              />
            </Field>
            <Field label="Своя ставка">
              <input
                type="number"
                min={0}
                step={100}
                value={node.customRate ?? ""}
                onChange={(e) => {
                  const v = parseFloat(e.target.value);
                  onChange({ customRate: isNaN(v) ? null : v });
                }}
                placeholder="по умолчанию"
                className="w-full px-2 py-1.5 border rounded"
              />
            </Field>
          </div>
        )}

        {/* Полноценное управление рисками */}
        <RisksSection node={node} projectId={projectId} onRiskCountDelta={onRiskCountDelta} />
      </div>
    </aside>
  );
}

const TYPE_LABEL = {
  phase: "Фаза",
  epic: "Эпик",
  story: "История",
  task: "Задача",
} as const;

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block">
      <span className="block text-[11px] uppercase tracking-wide text-gray-400 mb-1">{label}</span>
      {children}
    </label>
  );
}

// ─── Risks management ──────────────────────────────────────────────────────

interface RiskFormState {
  type: RiskDTO["type"];
  title: string;
  description: string;
  probability: string;
  impact: RiskDTO["impact"];
  multiplier: string;
  mitigationPlan: string;
}

const EMPTY_FORM: RiskFormState = {
  type: "technical",
  title: "",
  description: "",
  probability: "0.5",
  impact: "medium",
  multiplier: "1.1",
  mitigationPlan: "",
};

/**
 * Список рисков на текущем уровне (phase/epic/story/task) + inline-форма
 * добавления и редактирования. Фильтрация на клиенте: тянем все project-риски
 * один раз, отфильтровываем по соответствующему scope-id.
 */
function RisksSection({
  node,
  projectId,
  onRiskCountDelta,
}: {
  node: OutlineNode;
  projectId: string;
  onRiskCountDelta?: (nodeId: string, delta: number) => void;
}) {
  const [allRisks, setAllRisks] = useState<RiskDTO[]>([]);
  const [loading, setLoading] = useState(true);
  const [editingId, setEditingId] = useState<string | null>(null); // 'new' для create, id для edit
  const [form, setForm] = useState<RiskFormState>(EMPTY_FORM);

  // Фильтр рисков для текущей node по соответствующему scope-id.
  // useMemo чтобы не пересчитывать при изменении form/loading/editingId state,
  // а только когда реально меняется список рисков или нода.
  const ownRisks = useMemo(
    () =>
      allRisks.filter((r) => {
        if (node.type === "phase") return r.phaseId === node.id;
        if (node.type === "epic") return r.epicId === node.id;
        if (node.type === "story") return r.storyId === node.id;
        if (node.type === "task") return r.taskId === node.id;
        return false;
      }),
    [allRisks, node.id, node.type],
  );

  const refetch = useCallback(async () => {
    setLoading(true);
    try {
      const data = (await store.listRisks(projectId)) as RiskDTO[];
      setAllRisks(data);
    } catch (e) {
      console.error("Failed to fetch risks:", e);
    } finally {
      setLoading(false);
    }
  }, [projectId]);

  useEffect(() => {
    refetch();
  }, [refetch]);

  const startCreate = () => {
    setEditingId("new");
    setForm(EMPTY_FORM);
  };

  const startEdit = (risk: RiskDTO) => {
    setEditingId(risk.id);
    setForm({
      type: risk.type,
      title: risk.title,
      description: risk.description ?? "",
      probability: String(risk.probability),
      impact: risk.impact,
      multiplier: String(risk.multiplier),
      mitigationPlan: risk.mitigationPlan ?? "",
    });
  };

  const cancel = () => {
    setEditingId(null);
    setForm(EMPTY_FORM);
  };

  // Optimistic update: после POST/PUT/DELETE НЕ делаем GET refetch — мутируем
  // локальный state allRisks по ответу сервера. Экономит лишний round-trip
  // (~200-500мс) и лишний re-render списка после setAllRisks с тем же
  // содержимым (раньше save занимал ~8с — половина времени уходила в refetch).
  const save = async () => {
    if (!form.title.trim()) return;
    const body = {
      type: form.type,
      title: form.title.trim(),
      description: form.description || undefined,
      probability: parseFloat(form.probability) || 0.5,
      impact: form.impact,
      multiplier: parseFloat(form.multiplier) || 1.1,
      mitigationPlan: form.mitigationPlan || undefined,
    };
    try {
      if (editingId === "new") {
        const scope: Partial<RiskDTO> = { scopeLevel: node.type };
        if (node.type === "phase") scope.phaseId = node.id;
        else if (node.type === "epic") scope.epicId = node.id;
        else if (node.type === "story") scope.storyId = node.id;
        else if (node.type === "task") scope.taskId = node.id;
        const created = (await store.createRisk(projectId, { ...body, ...scope } as store.RiskInput)) as RiskDTO;
        setAllRisks((prev) => [...prev, created]);
        onRiskCountDelta?.(node.id, +1);
      } else if (editingId) {
        const updated = (await store.updateRisk(projectId, editingId, body)) as RiskDTO;
        setAllRisks((prev) => prev.map((r) => (r.id === updated.id ? updated : r)));
      }
      cancel();
    } catch (e) {
      console.error("Risk save failed:", e);
      // На ошибке refetch — восстановить состояние с сервера
      await refetch();
    }
  };

  const remove = async (risk: RiskDTO) => {
    if (!confirm(`Удалить риск «${risk.title}»?`)) return;
    try {
      await store.deleteRisk(projectId, risk.id);
      setAllRisks((prev) => prev.filter((r) => r.id !== risk.id));
      onRiskCountDelta?.(node.id, -1);
    } catch (e) {
      console.error("Risk delete failed:", e);
      await refetch();
    }
  };

  return (
    <div className="pt-2 mt-3 border-t">
      <div className="flex items-center justify-between mb-2">
        <span className="text-[11px] uppercase tracking-wide text-gray-400">
          Риски {ownRisks.length > 0 && <span className="text-gray-600 normal-case">· {ownRisks.length}</span>}
        </span>
        {editingId === null && (
          <button
            type="button"
            onClick={startCreate}
            className="inline-flex items-center gap-1 px-2 py-0.5 text-[11px] rounded border bg-white hover:bg-gray-50 text-gray-700"
          >
            <Plus className="h-3 w-3" />
            Добавить
          </button>
        )}
      </div>

      {loading && ownRisks.length === 0 && editingId === null && (
        <p className="text-xs text-gray-400">Загрузка…</p>
      )}

      {/* Form (create or edit) */}
      {editingId !== null && (
        <RiskForm form={form} setForm={setForm} onSave={save} onCancel={cancel} />
      )}

      {/* List */}
      {editingId === null && ownRisks.length === 0 && !loading && (
        <p className="text-xs text-gray-400">Рисков нет</p>
      )}
      {editingId === null && ownRisks.length > 0 && (
        <div className="space-y-1.5">
          {ownRisks.map((r) => (
            <RiskCard key={r.id} risk={r} onEdit={() => startEdit(r)} onDelete={() => remove(r)} />
          ))}
        </div>
      )}
    </div>
  );
}

function RiskCard({
  risk,
  onEdit,
  onDelete,
}: {
  risk: RiskDTO;
  onEdit: () => void;
  onDelete: () => void;
}) {
  return (
    <div className="group border rounded p-2 hover:bg-gray-50">
      <div className="flex items-start justify-between gap-2">
        <div className="flex-1 min-w-0">
          <div className="text-xs font-medium text-gray-900 truncate" title={risk.title}>
            {risk.title}
          </div>
          <div className="flex items-center gap-1 mt-1 flex-wrap">
            <span className={`px-1.5 py-0.5 rounded text-[10px] ${RISK_TYPE_COLOR[risk.type]}`}>
              {RISK_TYPE_LABEL[risk.type]}
            </span>
            <span className={`px-1.5 py-0.5 rounded text-[10px] ${RISK_IMPACT_COLOR[risk.impact]}`}>
              {RISK_IMPACT_LABEL[risk.impact]}
            </span>
            <span className="px-1.5 py-0.5 rounded text-[10px] bg-amber-50 text-amber-800 inline-flex items-center gap-0.5">
              <AlertTriangle className="h-2.5 w-2.5" />
              ×{risk.multiplier.toFixed(2)}
            </span>
            <span className="text-[10px] text-gray-500">P {Math.round(risk.probability * 100)}%</span>
          </div>
          {risk.description && (
            <div className="text-[11px] text-gray-600 mt-1 line-clamp-2">{risk.description}</div>
          )}
        </div>
        <div className="flex items-center gap-0.5 opacity-0 group-hover:opacity-100 shrink-0">
          <button
            type="button"
            onClick={onEdit}
            className="w-6 h-6 rounded hover:bg-gray-200 flex items-center justify-center text-gray-500"
            title="Редактировать"
          >
            <Pencil className="h-3 w-3" />
          </button>
          <button
            type="button"
            onClick={onDelete}
            className="w-6 h-6 rounded hover:bg-red-100 hover:text-red-700 flex items-center justify-center text-gray-500"
            title="Удалить"
          >
            <Trash2 className="h-3 w-3" />
          </button>
        </div>
      </div>
    </div>
  );
}

function RiskForm({
  form,
  setForm,
  onSave,
  onCancel,
}: {
  form: RiskFormState;
  setForm: (f: RiskFormState) => void;
  onSave: () => void;
  onCancel: () => void;
}) {
  return (
    <div className="border rounded p-2 bg-gray-50 space-y-2">
      <input
        type="text"
        value={form.title}
        onChange={(e) => setForm({ ...form, title: e.target.value })}
        placeholder="Название риска"
        className="w-full px-2 py-1 text-xs border rounded bg-white"
        autoFocus
      />
      <div className="grid grid-cols-2 gap-1.5">
        <select
          value={form.type}
          onChange={(e) => setForm({ ...form, type: e.target.value as RiskDTO["type"] })}
          className="px-1.5 py-1 text-[11px] border rounded bg-white"
        >
          {(Object.keys(RISK_TYPE_LABEL) as RiskDTO["type"][]).map((t) => (
            <option key={t} value={t}>
              {RISK_TYPE_LABEL[t]}
            </option>
          ))}
        </select>
        <select
          value={form.impact}
          onChange={(e) => setForm({ ...form, impact: e.target.value as RiskDTO["impact"] })}
          className="px-1.5 py-1 text-[11px] border rounded bg-white"
        >
          {(Object.keys(RISK_IMPACT_LABEL) as RiskDTO["impact"][]).map((i) => (
            <option key={i} value={i}>
              {RISK_IMPACT_LABEL[i]}
            </option>
          ))}
        </select>
        <label className="flex items-center gap-1 text-[10px] text-gray-500">
          ×
          <input
            type="number"
            min="1"
            max="5"
            step="0.05"
            value={form.multiplier}
            onChange={(e) => setForm({ ...form, multiplier: e.target.value })}
            className="flex-1 px-1.5 py-0.5 text-[11px] border rounded bg-white"
          />
        </label>
        <label className="flex items-center gap-1 text-[10px] text-gray-500">
          P
          <input
            type="number"
            min="0"
            max="1"
            step="0.05"
            value={form.probability}
            onChange={(e) => setForm({ ...form, probability: e.target.value })}
            className="flex-1 px-1.5 py-0.5 text-[11px] border rounded bg-white"
          />
        </label>
      </div>
      <textarea
        value={form.description}
        onChange={(e) => setForm({ ...form, description: e.target.value })}
        placeholder="Описание (опц.)"
        rows={2}
        className="w-full px-2 py-1 text-xs border rounded bg-white font-sans"
      />
      <textarea
        value={form.mitigationPlan}
        onChange={(e) => setForm({ ...form, mitigationPlan: e.target.value })}
        placeholder="План митигации (опц.)"
        rows={2}
        className="w-full px-2 py-1 text-xs border rounded bg-white font-sans"
      />
      <div className="flex items-center justify-end gap-2">
        <button
          type="button"
          onClick={onCancel}
          className="px-2 py-1 text-[11px] rounded text-gray-600 hover:bg-gray-200"
        >
          Отмена
        </button>
        <button
          type="button"
          onClick={onSave}
          disabled={!form.title.trim()}
          className="px-3 py-1 text-[11px] rounded bg-blue-600 text-white hover:bg-blue-700 disabled:opacity-50 disabled:cursor-not-allowed"
        >
          Сохранить
        </button>
      </div>
    </div>
  );
}
