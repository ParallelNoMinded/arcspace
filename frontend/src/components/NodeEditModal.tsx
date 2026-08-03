import { useState, useEffect } from "react";
import { X } from "lucide-react";

interface NodeEditModalProps {
  open: boolean;
  nodeId: string;
  initialLabel: string;
  initialTechnology: string;
  onClose: () => void;
  onSave: (nodeId: string, label: string, technology: string) => void;
}

export function NodeEditModal({ open, nodeId, initialLabel, initialTechnology, onClose, onSave }: NodeEditModalProps) {
  const [label, setLabel] = useState(initialLabel);
  const [technology, setTechnology] = useState(initialTechnology);

  useEffect(() => {
    setLabel(initialLabel);
    setTechnology(initialTechnology);
  }, [initialLabel, initialTechnology, nodeId]);

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50" onClick={onClose}>
      <div
        className="bg-[var(--bg-panel)] border border-[var(--border-color)] rounded-lg shadow-2xl w-full max-w-sm mx-4 p-5"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between mb-4">
          <span className="text-xs font-mono font-bold text-primary tracking-wider uppercase">Редактировать узел</span>
          <button onClick={onClose} className="text-muted hover:text-primary">
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="mb-3">
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Название</label>
          <input
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            className="w-full bg-[var(--bg-canvas)] border border-[var(--border-color)] rounded px-2 py-1.5 text-xs font-mono text-primary outline-none focus:border-cyan-700 transition-colors"
          />
        </div>

        <div className="mb-4">
          <label className="text-[12.5px] font-mono text-secondary block mb-1">Technology ID</label>
          <input
            value={technology}
            onChange={(e) => setTechnology(e.target.value)}
            className="w-full bg-[var(--bg-canvas)] border border-[var(--border-color)] rounded px-2 py-1.5 text-xs font-mono text-primary outline-none focus:border-cyan-700 transition-colors"
            placeholder="SEC-OP-08"
          />
        </div>

        <div className="flex gap-2 justify-end">
          <button
            onClick={onClose}
            className="px-3 py-1.5 text-[12.5px] font-mono text-muted border border-[var(--border-color)] rounded hover:text-primary transition-colors"
          >
            Отмена
          </button>
          <button
            onClick={() => onSave(nodeId, label, technology)}
            className="px-3 py-1.5 text-[12.5px] font-mono font-bold bg-cyan-800 text-cyan-100 border border-cyan-700 rounded hover:bg-cyan-700 transition-colors"
          >
            Сохранить
          </button>
        </div>
      </div>
    </div>
  );
}
