import { useEffect } from "react";
import { createPortal } from "react-dom";
import { X, FileText } from "lucide-react";
import { useUIState } from "../context/DashboardContext";
import type { PrdSource } from "../domain/prd";
import type { PrdPatch } from "../types";
import { PrdView } from "./PrdView";
import { PrdPatchDetails } from "./PrdPatchSummary";

export interface PrdModalData {
  requirements: string;
  source: PrdSource | null;
  projectName?: string;
  /** Проект — новая версия PRD: что изменилось от базового. */
  prdPatch?: PrdPatch | null;
}

interface PrdModalProps {
  onClose: () => void;
  /** Явные данные (вне дашборда, напр. лендинг). Если нет — берутся из UI-стейта. */
  data?: PrdModalData;
}

// PrdModal — PRD в отдельном окне (портал в body).
export function PrdModal({ onClose, data }: PrdModalProps) {
  if (data) {
    return <PrdModalView data={data} onClose={onClose} />;
  }
  return <PrdModalFromContext onClose={onClose} />;
}

function PrdModalFromContext({ onClose }: { onClose: () => void }) {
  const s = useUIState();
  return (
    <PrdModalView
      data={{ requirements: s.requirementsInput, source: s.prdSource, projectName: s.projectName, prdPatch: s.prdPatch }}
      onClose={onClose}
    />
  );
}

export function PrdModalView({ data, onClose }: { data: PrdModalData; onClose: () => void }) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return createPortal(
    <div
      className="fixed inset-0 z-50 overflow-y-auto bg-overlay backdrop-blur-sm"
      onClick={onClose}
    >
      <div className="flex min-h-full justify-center p-4">
        <div
          className="m-auto w-full max-w-4xl max-h-[90vh] overflow-y-auto bg-panel border border-panel rounded-xl shadow-2xl"
          onClick={(e) => e.stopPropagation()}
        >
          <div className="flex items-center justify-between p-4 border-b border-panel sticky top-0 bg-panel z-10">
            <h2 className="text-base font-bold text-primary flex items-center gap-2">
              <FileText className="w-4 h-4 text-cyan-400" />
              PRD — требования проекта
            </h2>
            <button
              onClick={onClose}
              className="w-9 h-9 flex items-center justify-center rounded-lg bg-elevated border border-panel text-primary hover:text-red-400 hover:border-red-500/50 transition-colors cursor-pointer"
              title="Закрыть"
              aria-label="Закрыть"
            >
              <X className="w-5 h-5" />
            </button>
          </div>

          <div className="p-4 flex flex-col gap-4">
            {data.prdPatch && <PrdPatchDetails patch={data.prdPatch} />}
            <PrdView requirements={data.requirements} source={data.source} projectName={data.projectName} />
          </div>

          <div className="flex justify-end p-4 border-t border-panel sticky bottom-0 bg-panel">
            <button
              onClick={onClose}
              className="px-5 py-2 bg-elevated border border-panel text-primary text-xs font-mono rounded-lg hover:border-cyan-500/60 transition-colors cursor-pointer"
            >
              Закрыть
            </button>
          </div>
        </div>
      </div>
    </div>,
    document.body
  );
}
