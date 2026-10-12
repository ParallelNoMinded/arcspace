import { useState } from "react";
import { Cpu, X } from "lucide-react";
import { ModelSelect } from "./ModelSelect";
import type { ModelChoice } from "../domain/modelPick";

interface ModelPickerModalProps {
  title: string;
  /** Что будет сгенерировано — строка под заголовком. */
  description?: string;
  confirmLabel?: string;
  onConfirm: (choice: ModelChoice) => void;
  onClose: () => void;
}

// Окно перед генерацией/догенерацией схем и WBS: чем генерировать — плашка,
// своя или общая модель (по умолчанию — назначения администратора).
export function ModelPickerModal({ title, description, confirmLabel = "Сгенерировать", onConfirm, onClose }: ModelPickerModalProps) {
  const [choice, setChoice] = useState<ModelChoice>(null);
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-overlay backdrop-blur-sm" onClick={onClose}>
      <div
        role="dialog"
        aria-label={title}
        className="bg-panel border border-panel rounded-lg shadow-xl w-full max-w-md mx-4"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
          <span className="text-xs font-mono font-bold text-cyan-400 uppercase tracking-wider flex items-center gap-2">
            <Cpu className="w-3.5 h-3.5" />
            {title}
          </span>
          <button onClick={onClose} className="text-muted hover:text-primary transition-colors" aria-label="Закрыть">
            <X className="w-4 h-4" />
          </button>
        </div>
        <div className="p-4 flex flex-col gap-3">
          {description && <p className="text-[12.5px] font-mono text-secondary">{description}</p>}
          <label className="block text-[12.5px] font-mono text-secondary uppercase tracking-wider">Модель</label>
          <ModelSelect value={choice} onChange={setChoice} />
        </div>
        <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
          <button
            onClick={onClose}
            className="px-3 py-1.5 text-[12.5px] font-mono text-secondary hover:text-primary border border-panel rounded transition-colors"
          >
            Отмена
          </button>
          <button
            onClick={() => onConfirm(choice)}
            className="px-3 py-1.5 text-[12.5px] font-mono rounded bg-cyan-800 text-cyan-200 hover:bg-cyan-700 hover:text-white transition-colors"
          >
            {confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}
