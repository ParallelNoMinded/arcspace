import { useState } from "react";
import { RefreshCw, X } from "lucide-react";
import { ModelSelect } from "./ModelSelect";
import type { ModelChoice } from "../domain/modelPick";

interface RegenerateModalProps {
  open: boolean;
  onClose: () => void;
  // fresh — «С нуля»: генерация в обход кэша и прежней модели архитектуры (ADR-042).
  // choice — модель из окна (null — по умолчанию).
  onRegenerate: (feedback: string, fresh?: boolean, choice?: ModelChoice) => void;
  isRegenerating: boolean;
  initialError?: string | null;
}

export function RegenerateModal({ open, onClose, onRegenerate, isRegenerating, initialError }: RegenerateModalProps) {
  const [feedback, setFeedback] = useState("");
  const [choice, setChoice] = useState<ModelChoice>(null);

  if (!open) return null;

  const handleSubmit = (fresh = false) => {
    onRegenerate(feedback, fresh, choice);
    setFeedback("");
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-overlay backdrop-blur-sm">
      <div className="bg-panel border border-panel rounded-lg shadow-xl w-full max-w-md mx-4">
        <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
          <span className="text-xs font-mono font-bold text-cyan-400 uppercase tracking-wider flex items-center gap-2">
            <RefreshCw className="w-3.5 h-3.5" />
            Перегенерация схемы
          </span>
          <button onClick={onClose} className="text-muted hover:text-primary transition-colors">
            <X className="w-4 h-4" />
          </button>
        </div>
        <div className="p-4">
          {initialError ? (
            <div className="mb-3">
              <p className="text-[12.5px] font-mono text-red-400 mb-1 uppercase tracking-wider">
                Ошибка текущей схемы (будет передана ИИ)
              </p>
              <pre className="text-[11.25px] font-mono text-red-300/80 bg-red-950/30 border border-red-900/40 rounded p-2 max-h-24 overflow-auto whitespace-pre-wrap break-all leading-relaxed">
                {initialError}
              </pre>
              <p className="text-[11.25px] font-mono text-amber-300/80 mt-1">
                ИИ исправит все ошибки за один проход — править по одной не нужно.
              </p>
            </div>
          ) : null}
          <label className="block text-[12.5px] font-mono text-secondary mb-2 uppercase tracking-wider">
            Что поправить в схеме?
          </label>
          <textarea
            value={feedback}
            onChange={(e) => setFeedback(e.target.value)}
            placeholder="Например: добавь Redis кластер, измени связи на async, убери лишние компоненты..."
            className="w-full h-28 bg-input border border-panel rounded px-3 py-2 text-xs font-mono text-primary placeholder-muted resize-none focus:outline-none focus:border-cyan-700 transition-colors"
          />
          <label className="block text-[12.5px] font-mono text-secondary mt-3 mb-2 uppercase tracking-wider">
            Модель
          </label>
          <ModelSelect value={choice} onChange={setChoice} disabled={isRegenerating} />
        </div>
        <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
          <button
            onClick={onClose}
            disabled={isRegenerating}
            className="px-3 py-1.5 text-[12.5px] font-mono text-secondary hover:text-primary border border-panel rounded transition-colors"
          >
            Отмена
          </button>
          <button
            onClick={() => handleSubmit(true)}
            disabled={isRegenerating}
            title="Заново в модели, в обход кэша: обычная перегенерация без изменений вернёт тот же результат"
            className={`px-3 py-1.5 text-[12.5px] font-mono rounded border transition-colors ${
              isRegenerating ? "border-panel text-muted cursor-not-allowed" : "border-cyan-800 text-cyan-300 hover:bg-cyan-950/40"
            }`}
          >
            С нуля
          </button>
          <button
            onClick={() => handleSubmit()}
            disabled={isRegenerating || !feedback.trim()}
            className={`px-3 py-1.5 text-[12.5px] font-mono rounded transition-colors flex items-center gap-1.5 ${
              isRegenerating || !feedback.trim()
                ? "bg-elevated text-muted cursor-not-allowed"
                : "bg-cyan-800 text-cyan-200 hover:bg-cyan-700 hover:text-white"
            }`}
          >
            {isRegenerating ? (
              <>
                <RefreshCw className="w-3 h-3 animate-spin" />
                Генерация...
              </>
            ) : (
              <>
                <RefreshCw className="w-3 h-3" />
                Перегенерировать
              </>
            )}
          </button>
        </div>
      </div>
    </div>
  );
}
