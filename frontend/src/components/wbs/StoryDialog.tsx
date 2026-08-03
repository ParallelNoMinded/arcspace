import { useState, useEffect } from "react";
import { Modal } from "../ui/Modal";
import type { WBSStory } from "../../types";

interface StoryDialogProps {
  open: boolean;
  initial?: Partial<WBSStory>;
  onSave: (data: Partial<WBSStory>) => void;
  onClose: () => void;
}

const COMPLEXITY_OPTIONS = [
  { value: "", label: "—" },
  { value: "XS", label: "XS" },
  { value: "S", label: "S" },
  { value: "M", label: "M" },
  { value: "L", label: "L" },
  { value: "XL", label: "XL" },
];

export function StoryDialog({ open, initial, onSave, onClose }: StoryDialogProps) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [acceptanceCriteria, setAcceptanceCriteria] = useState("");
  const [constraints, setConstraints] = useState("");
  const [complexityLabel, setComplexityLabel] = useState("");

  useEffect(() => {
    if (open) {
      setName(initial?.name ?? "");
      setDescription(initial?.description ?? "");
      setAcceptanceCriteria(initial?.acceptanceCriteria ?? "");
      setConstraints(initial?.constraints ?? "");
      setComplexityLabel(initial?.complexityLabel ?? "");
    }
  }, [open, initial]);

  const handleSave = () => {
    if (!name.trim()) return;
    onSave({
      name: name.trim(),
      description: description.trim() || undefined,
      acceptanceCriteria: acceptanceCriteria.trim() || undefined,
      constraints: constraints.trim() || undefined,
      complexityLabel: complexityLabel || undefined,
    });
  };

  return (
    <Modal open={open} onClose={onClose} title={initial?.id ? "Редактировать историю" : "Новая история"}>
      <div className="flex flex-col gap-3">
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Название *</label>
          <input value={name} onChange={e => setName(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600" placeholder="Например: Просмотр списка задач" autoFocus />
        </div>
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Описание</label>
          <textarea value={description} onChange={e => setDescription(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600 resize-none h-16" placeholder="User story description" />
        </div>
        <div className="flex gap-3">
          <div className="flex-1">
            <label className="text-[12.5px] font-mono text-secondary block mb-1">Сложность</label>
            <select value={complexityLabel} onChange={e => setComplexityLabel(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600">
              {COMPLEXITY_OPTIONS.map(o => <option key={o.value} value={o.value}>{o.label}</option>)}
            </select>
          </div>
        </div>
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Критерии приёмки</label>
          <textarea value={acceptanceCriteria} onChange={e => setAcceptanceCriteria(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600 resize-none h-16" placeholder="- Пользователь может видеть список&#10;- Список отсортирован по дате" />
        </div>
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Ограничения</label>
          <textarea value={constraints} onChange={e => setConstraints(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600 resize-none h-16" placeholder="Технические или бизнес-ограничения" />
        </div>
        <div className="flex justify-end gap-2 mt-2">
          <button onClick={onClose} className="px-4 py-1.5 text-[12.5px] font-mono text-secondary hover:text-primary border border-subtle rounded transition-colors">Отмена</button>
          <button onClick={handleSave} disabled={!name.trim()} className="px-4 py-1.5 text-[12.5px] font-mono rounded bg-cyan-950 text-cyan-300 hover:bg-cyan-900 border border-cyan-800 transition-colors disabled:opacity-40">Сохранить</button>
        </div>
      </div>
    </Modal>
  );
}
