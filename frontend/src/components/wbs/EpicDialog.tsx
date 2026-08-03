import { useState, useEffect } from "react";
import { Modal } from "../ui/Modal";
import type { WBSEpic } from "../../types";

interface EpicDialogProps {
  open: boolean;
  initial?: Partial<WBSEpic>;
  onSave: (data: Partial<WBSEpic>) => void;
  onClose: () => void;
}

export function EpicDialog({ open, initial, onSave, onClose }: EpicDialogProps) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [businessValue, setBusinessValue] = useState("");

  useEffect(() => {
    if (open) {
      setName(initial?.name ?? "");
      setDescription(initial?.description ?? "");
      setBusinessValue(initial?.businessValue ?? "");
    }
  }, [open, initial]);

  const handleSave = () => {
    if (!name.trim()) return;
    onSave({ name: name.trim(), description: description.trim() || undefined, businessValue: businessValue.trim() || undefined });
  };

  return (
    <Modal open={open} onClose={onClose} title={initial?.id ? "Редактировать эпик" : "Новый эпик"}>
      <div className="flex flex-col gap-3">
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Название *</label>
          <input value={name} onChange={e => setName(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600" placeholder="Например: Авторизация" autoFocus />
        </div>
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Описание</label>
          <textarea value={description} onChange={e => setDescription(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600 resize-none h-20" placeholder="Цель эпика" />
        </div>
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Бизнес-ценность</label>
          <input value={businessValue} onChange={e => setBusinessValue(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600" placeholder="Например: Критично для запуска" />
        </div>
        <div className="flex justify-end gap-2 mt-2">
          <button onClick={onClose} className="px-4 py-1.5 text-[12.5px] font-mono text-secondary hover:text-primary border border-subtle rounded transition-colors">Отмена</button>
          <button onClick={handleSave} disabled={!name.trim()} className="px-4 py-1.5 text-[12.5px] font-mono rounded bg-cyan-950 text-cyan-300 hover:bg-cyan-900 border border-cyan-800 transition-colors disabled:opacity-40">Сохранить</button>
        </div>
      </div>
    </Modal>
  );
}
