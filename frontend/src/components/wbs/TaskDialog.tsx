import { useState, useEffect } from "react";
import { Modal } from "../ui/Modal";
import { MultiSelectDropdown } from "../ui/MultiSelectDropdown";
import type { WBSTask, NormItem } from "../../types";
import { DEFAULT_ROLES } from "../../domain/roles";
import { calculateTaskCost } from "../../domain/calculations";

interface TaskDialogProps {
  open: boolean;
  initial?: Partial<WBSTask>;
  norms: NormItem[];
  onSave: (data: Partial<WBSTask>) => void;
  onClose: () => void;
}

export function TaskDialog({ open, initial, norms, onSave, onClose }: TaskDialogProps) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [estimatedHours, setEstimatedHours] = useState(0);
  const [roleName, setRoleName] = useState("");
  const [dailyHours, setDailyHours] = useState(8);
  const [customRate, setCustomRate] = useState(0);
  const [riskMultiplier, setRiskMultiplier] = useState(1);
  const [acceptanceCriteria, setAcceptanceCriteria] = useState("");
  const [constraints, setConstraints] = useState("");
  const [startDate, setStartDate] = useState("");
  const [endDate, setEndDate] = useState("");
  const [normId, setNormId] = useState("");

  useEffect(() => {
    if (open) {
      setName(initial?.name ?? "");
      setDescription(initial?.description ?? "");
      setEstimatedHours(initial?.estimatedHours ?? 0);
      setRoleName(initial?.roleName ?? "");
      setDailyHours(initial?.dailyHours ?? 8);
      setCustomRate(initial?.customRate ?? 0);
      setRiskMultiplier(initial?.riskMultiplier ?? 1);
      setAcceptanceCriteria(initial?.acceptanceCriteria ?? "");
      setConstraints(initial?.constraints ?? "");
      setStartDate(initial?.startDate ?? "");
      setEndDate(initial?.endDate ?? "");
      setNormId(initial?.normId ?? "");
    }
  }, [open, initial]);

  const role = DEFAULT_ROLES.find(r => r.name === roleName);
  const effectiveRate = customRate > 0 ? customRate : (role?.defaultRate ?? 3000);

  const bindNorm = (id: string) => {
    if (id === "") {
      setNormId("");
      return;
    }
    const norm = norms.find(n => n.id === id);
    if (!norm) return;
    setNormId(id);
    setEstimatedHours(norm.baseHours);
    const dod = norm.dodItems.length > 0 ? norm.dodItems.join("\n") : norm.dod;
    const dor = norm.dorItems.length > 0 ? norm.dorItems.join("\n") : norm.dor;
    if (dod) setAcceptanceCriteria(dod);
    if (dor) setConstraints(dor);
  };

  const normOptions = [
    { value: "", label: "— без норматива —" },
    ...norms.map(n => ({ value: n.id, label: n.title, sub: n.id })),
  ];

  const handleSave = () => {
    if (!name.trim()) return;
    const bound = normId ? norms.find(n => n.id === normId) : undefined;
    onSave({
      name: name.trim(),
      description: description.trim() || undefined,
      estimatedHours,
      roleName: roleName || undefined,
      roleId: role?.id,
      dailyHours: dailyHours || undefined,
      customRate: customRate > 0 ? customRate : undefined,
      riskMultiplier: riskMultiplier !== 1 ? riskMultiplier : undefined,
      acceptanceCriteria: acceptanceCriteria.trim() || undefined,
      constraints: constraints.trim() || undefined,
      startDate: startDate || undefined,
      endDate: endDate || undefined,
      normId: bound ? bound.id : undefined,
      normTitle: bound ? bound.title : undefined,
    });
  };

  return (
    <Modal open={open} onClose={onClose} title={initial?.id ? "Редактировать задачу" : "Новая задача"} width="max-w-xl">
      <div className="flex flex-col gap-3">
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Название *</label>
          <input value={name} onChange={e => setName(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600" placeholder="Например: Создать API эндпоинт" autoFocus />
        </div>
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Описание</label>
          <textarea value={description} onChange={e => setDescription(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600 resize-none h-16" placeholder="Что нужно сделать" />
        </div>
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Норматив</label>
          <div className="border border-subtle rounded overflow-hidden">
            <MultiSelectDropdown
              label={normId ? (norms.find(n => n.id === normId)?.title ?? normId) : "Выбрать норматив"}
              options={normOptions}
              selected={normId ? [normId] : []}
              single
              onSelectSingle={bindNorm}
              emptyText="Нормативов нет"
            />
          </div>
          {normId && (
            <div className="mt-1 text-[11.25px] font-mono text-amber-400">
              NORM {normId} — часы и критерии приёмки подставлены из норматива
            </div>
          )}
        </div>
        <div className="grid grid-cols-3 gap-3">
          <div>
            <label className="text-[12.5px] font-mono text-secondary block mb-1">Часы</label>
            <input type="number" min={0} step={0.5} value={estimatedHours} onChange={e => setEstimatedHours(parseFloat(e.target.value) || 0)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600" />
          </div>
          <div>
            <label className="text-[12.5px] font-mono text-secondary block mb-1">Часов/день</label>
            <input type="number" min={1} max={24} value={dailyHours} onChange={e => setDailyHours(parseFloat(e.target.value) || 8)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600" />
          </div>
          <div>
            <label className="text-[12.5px] font-mono text-secondary block mb-1">Риск (×)</label>
            <input type="number" min={1} max={3} step={0.1} value={riskMultiplier} onChange={e => setRiskMultiplier(parseFloat(e.target.value) || 1)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600" />
          </div>
        </div>
        <div className="grid grid-cols-2 gap-3">
          <div>
            <label className="text-[12.5px] font-mono text-secondary block mb-1">Роль</label>
            <select value={roleName} onChange={e => setRoleName(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600">
              <option value="">—</option>
              {DEFAULT_ROLES.map(r => <option key={r.id} value={r.name}>{r.labelRu} ({r.defaultRate.toLocaleString("ru-RU")} ₽/ч)</option>)}
            </select>
          </div>
          <div>
            <label className="text-[12.5px] font-mono text-secondary block mb-1">Ставка (₽/ч)</label>
            <input type="number" min={0} step={100} value={customRate} onChange={e => setCustomRate(parseFloat(e.target.value) || 0)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600" placeholder={String(effectiveRate)} />
          </div>
        </div>
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Критерии приёмки</label>
          <textarea value={acceptanceCriteria} onChange={e => setAcceptanceCriteria(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600 resize-none h-12" />
        </div>
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Ограничения</label>
          <textarea value={constraints} onChange={e => setConstraints(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600 resize-none h-12" />
        </div>
        <div className="flex gap-3">
          <div className="flex-1">
            <label className="text-[12.5px] font-mono text-secondary block mb-1">Начало</label>
            <input type="date" value={startDate} onChange={e => setStartDate(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600" />
          </div>
          <div className="flex-1">
            <label className="text-[12.5px] font-mono text-secondary block mb-1">Окончание</label>
            <input type="date" value={endDate} onChange={e => setEndDate(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600" />
          </div>
        </div>
        <div className="bg-page border border-subtle rounded p-3 mt-1">
          <div className="flex justify-between text-[13.75px] font-mono">
            <span className="text-secondary">Расчёт стоимости</span>
            <span className="text-primary">{estimatedHours} ч × {effectiveRate.toLocaleString("ru-RU")} ₽/ч × {riskMultiplier} = <strong className="text-emerald-400">{calculateTaskCost({ estimatedHours, roleName, customRate: customRate > 0 ? customRate : undefined, riskMultiplier } as any).toLocaleString("ru-RU")} ₽</strong></span>
          </div>
        </div>
        <div className="flex justify-end gap-2 mt-2">
          <button onClick={onClose} className="px-4 py-1.5 text-[12.5px] font-mono text-secondary hover:text-primary border border-subtle rounded transition-colors">Отмена</button>
          <button onClick={handleSave} disabled={!name.trim()} className="px-4 py-1.5 text-[12.5px] font-mono rounded bg-cyan-950 text-cyan-300 hover:bg-cyan-900 border border-cyan-800 transition-colors disabled:opacity-40">Сохранить</button>
        </div>
      </div>
    </Modal>
  );
}
