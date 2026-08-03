import { useState, useEffect } from "react";
import { Modal } from "../ui/Modal";
import type { WBSPhase } from "../../types";

interface PhaseDialogProps {
  open: boolean;
  initial?: Partial<WBSPhase>;
  onSave: (data: Partial<WBSPhase>) => void;
  onClose: () => void;
}

export function PhaseDialog({ open, initial, onSave, onClose }: PhaseDialogProps) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [startDate, setStartDate] = useState("");
  const [endDate, setEndDate] = useState("");

  useEffect(() => {
    if (open) {
      setName(initial?.name ?? "");
      setDescription(initial?.description ?? "");
      setStartDate(initial?.startDate ?? "");
      setEndDate(initial?.endDate ?? "");
    }
  }, [open, initial]);

  const handleSave = () => {
    if (!name.trim()) return;
    onSave({ name: name.trim(), description: description.trim() || undefined, startDate: startDate || undefined, endDate: endDate || undefined });
  };

  return (
    <Modal open={open} onClose={onClose} title={initial?.id ? "Редактировать фазу" : "Новая фаза"}>
      <div className="flex flex-col gap-3">
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Название *</label>
          <input value={name} onChange={e => setName(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600" placeholder="Например: Backend" autoFocus />
        </div>
        <div>
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Описание</label>
          <textarea value={description} onChange={e => setDescription(e.target.value)} className="w-full bg-page border border-subtle rounded px-3 py-1.5 text-[15px] font-mono text-primary outline-none focus:border-cyan-600 resize-none h-20" placeholder="Описание фазы" />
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
        <div className="flex justify-end gap-2 mt-2">
          <button onClick={onClose} className="px-4 py-1.5 text-[12.5px] font-mono text-secondary hover:text-primary border border-subtle rounded transition-colors">Отмена</button>
          <button onClick={handleSave} disabled={!name.trim()} className="px-4 py-1.5 text-[12.5px] font-mono rounded bg-cyan-950 text-cyan-300 hover:bg-cyan-900 border border-cyan-800 transition-colors disabled:opacity-40">Сохранить</button>
        </div>
      </div>
    </Modal>
  );
}
