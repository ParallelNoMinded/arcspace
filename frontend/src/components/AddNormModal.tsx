import { useState } from "react";
import { X } from "lucide-react";
import { TechMapping } from "../types";

interface AddNormModalProps {
  techName: string;
  onSave: (norm: TechMapping["newNorm"]) => void;
  onClose: () => void;
}

export function AddNormModal({ techName, onSave, onClose }: AddNormModalProps) {
  const [title, setTitle] = useState(techName);
  const [category, setCategory] = useState("DATA-OP");
  const [description, setDescription] = useState(
    `Норматив для технологии ${techName}`
  );
  const [recipeText, setRecipeText] = useState("");
  const [dorText, setDorText] = useState("");
  const [dodText, setDodText] = useState("");
  const [bdd, setBdd] = useState("");
  const [traditionalHours, setTraditionalHours] = useState(16);
  const [vibecodingHours, setVibecodingHours] = useState(2);

  const handleSave = () => {
    onSave({
      title,
      category,
      description,
      dor: dorText
        .split("\n")
        .map((s) => s.trim())
        .filter(Boolean),
      dod: dodText
        .split("\n")
        .map((s) => s.trim())
        .filter(Boolean),
      traditionalHours,
      vibecodingHours,
    });
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-overlay backdrop-blur-sm">
      <div className="bg-panel border border-panel rounded-xl w-full max-w-lg max-h-[90vh] overflow-y-auto shadow-2xl">
        <div className="flex items-center justify-between p-4 border-b border-panel">
          <h2 className="text-xs font-bold text-primary font-mono">
            Новый норматив: {techName}
          </h2>
          <button
            onClick={onClose}
            className="text-muted hover:text-primary cursor-pointer"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <div className="p-4 space-y-3">
          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1">
              <label className="text-[11.25px] uppercase tracking-wider text-muted font-mono">
                Название
              </label>
              <input
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                className="w-full bg-input border border-panel rounded px-2 py-1.5 text-xs text-primary font-mono outline-none focus:border-cyan-700"
              />
            </div>
            <div className="space-y-1">
              <label className="text-[11.25px] uppercase tracking-wider text-muted font-mono">
                Категория
              </label>
              <select
                value={category}
                onChange={(e) => setCategory(e.target.value)}
                className="w-full bg-input border border-panel rounded px-2 py-1.5 text-xs text-primary font-mono outline-none focus:border-cyan-700"
              >
                <option value="DATA-OP">DATA-OP</option>
                <option value="INFRA-OP">INFRA-OP</option>
                <option value="SEC-OP">SEC-OP</option>
                <option value="RAG-OP">RAG-OP</option>
                <option value="APP-OP">APP-OP</option>
              </select>
            </div>
          </div>

          <div className="space-y-1">
            <label className="text-[11.25px] uppercase tracking-wider text-muted font-mono">
              Описание
            </label>
            <textarea
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              rows={2}
              className="w-full bg-input border border-panel rounded px-2 py-1.5 text-xs text-primary font-mono outline-none focus:border-cyan-700 resize-none"
            />
          </div>

          <div className="space-y-1">
            <label className="text-[11.25px] uppercase tracking-wider text-muted font-mono">
              DoR (Definition of Ready) — по одной на строку
            </label>
            <textarea
              value={dorText}
              onChange={(e) => setDorText(e.target.value)}
              rows={2}
              placeholder="Требования утверждены заказчиком
Критерии приёмки определены"
              className="w-full bg-input border border-panel rounded px-2 py-1.5 text-xs text-primary font-mono outline-none focus:border-cyan-700 resize-none"
            />
          </div>

          <div className="space-y-1">
            <label className="text-[11.25px] uppercase tracking-wider text-muted font-mono">
              DoD (Definition of Done) — по одной на строку
            </label>
            <textarea
              value={dodText}
              onChange={(e) => setDodText(e.target.value)}
              rows={2}
              placeholder="Код написан и проверен
Unit-тесты пройдены
Документация обновлена"
              className="w-full bg-input border border-panel rounded px-2 py-1.5 text-xs text-primary font-mono outline-none focus:border-cyan-700 resize-none"
            />
          </div>

          <div className="space-y-1">
            <label className="text-[11.25px] uppercase tracking-wider text-muted font-mono">
              Рецепт (шаги) — по одному на строку
            </label>
            <textarea
              value={recipeText}
              onChange={(e) => setRecipeText(e.target.value)}
              rows={3}
              placeholder="Шаг 1
Шаг 2
Шаг 3"
              className="w-full bg-input border border-panel rounded px-2 py-1.5 text-xs text-primary font-mono outline-none focus:border-cyan-700 resize-none"
            />
          </div>

          <div className="space-y-1">
            <label className="text-[11.25px] uppercase tracking-wider text-muted font-mono">
              BDD сценарий
            </label>
            <textarea
              value={bdd}
              onChange={(e) => setBdd(e.target.value)}
              rows={2}
              placeholder="Scenario: ..."
              className="w-full bg-input border border-panel rounded px-2 py-1.5 text-xs text-primary font-mono outline-none focus:border-cyan-700 resize-none"
            />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-1">
              <label className="text-[11.25px] uppercase tracking-wider text-muted font-mono">
                Traditional (часы)
              </label>
              <input
                type="number"
                value={traditionalHours}
                onChange={(e) => setTraditionalHours(Number(e.target.value))}
                min={0}
                className="w-full bg-input border border-panel rounded px-2 py-1.5 text-xs text-primary font-mono outline-none focus:border-cyan-700"
              />
            </div>
            <div className="space-y-1">
              <label className="text-[11.25px] uppercase tracking-wider text-muted font-mono">
                Vibecoding (часы)
              </label>
              <input
                type="number"
                value={vibecodingHours}
                onChange={(e) => setVibecodingHours(Number(e.target.value))}
                min={0}
                className="w-full bg-input border border-panel rounded px-2 py-1.5 text-xs text-primary font-mono outline-none focus:border-cyan-700"
              />
            </div>
          </div>
        </div>

        <div className="flex gap-2 p-4 border-t border-panel">
          <button
            onClick={onClose}
            className="flex-1 py-2 rounded text-[12.5px] font-mono font-bold border border-panel text-muted hover:text-primary hover:bg-elevated transition-all cursor-pointer"
          >
            Отмена
          </button>
          <button
            onClick={handleSave}
            className="flex-1 py-2 rounded text-[12.5px] font-mono font-bold border bg-cyan-950 border-cyan-800 text-cyan-300 hover:bg-cyan-900 hover:border-cyan-700 hover:text-white transition-all cursor-pointer"
          >
            Сохранить норматив
          </button>
        </div>
      </div>
    </div>
  );
}
