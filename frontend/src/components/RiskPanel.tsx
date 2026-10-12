import { useState, useEffect } from "react";
import { AlertTriangle, Plus, RefreshCw, Check, Shield } from "lucide-react";
import { RiskItem, TechMapping } from "../types";
import { AddNormModal } from "./AddNormModal";
import { RegenerateModal } from "./RegenerateModal";
import type { ModelChoice } from "../domain/modelPick";

interface RiskPanelProps {
  risks: RiskItem[];
  unrecognizedTech: string[];
  onRegenerate: (mappings: TechMapping[], feedback?: string, choice?: ModelChoice) => void;
  isRegenerating: boolean;
  renderError?: string | null;
}

export function RiskPanel({
  risks,
  unrecognizedTech,
  onRegenerate,
  isRegenerating,
  renderError,
}: RiskPanelProps) {
  const [mappings, setMappings] = useState<TechMapping[]>([]);
  const [showAddNorm, setShowAddNorm] = useState<string | null>(null);
  const [showRegenerate, setShowRegenerate] = useState(false);

  // Initialize mappings from unrecognizedTech
  useEffect(() => {
    setMappings((prev) => {
      if (prev.length > 0) return prev;
      return unrecognizedTech.map((tech) => ({
        tech,
        action: "client_risk" as const,
      }));
    });
  }, [unrecognizedTech]);

  const updateMapping = (tech: string, action: "norm" | "client_risk") => {
    setMappings((prev) => {
      const existing = prev.find((m) => m.tech === tech);
      if (existing) {
        return prev.map((m) =>
          m.tech === tech ? { ...m, action } : m
        );
      }
      return [...prev, { tech, action }];
    });
  };

  const handleAddNorm = (tech: string, norm: TechMapping["newNorm"]) => {
    setMappings((prev) => {
      const existing = prev.find((m) => m.tech === tech);
      if (existing) {
        return prev.map((m) =>
          m.tech === tech ? { ...m, action: "norm", newNorm: norm } : m
        );
      }
      return [...prev, { tech, action: "norm", newNorm: norm }];
    });
    setShowAddNorm(null);
  };

  const getMappingForTech = (tech: string): TechMapping | undefined => {
    return mappings.find((m) => m.tech === tech);
  };

  const hasChanges = () => {
    return mappings.some(
      (m) => m.action === "norm" && m.newNorm
    ) || mappings.length > 0;
  };

  return (
    <>
      <div className="h-full flex flex-col">
        <div className="h-9 bg-panel border-b border-panel/80 flex items-center justify-between px-4">
          <span className="text-[12.5px] uppercase tracking-wider text-secondary font-mono font-bold flex items-center gap-2">
            <AlertTriangle className="w-4 h-4 text-orange-400" /> Риски и непокрытые технологии
          </span>
          <span className="text-[11.25px] text-orange-400 font-mono">
            {risks.length} рисков · {unrecognizedTech.length} технологий
          </span>
        </div>

        <div className="flex-1 overflow-y-auto p-4 space-y-4">
          {unrecognizedTech.length === 0 && risks.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-16 text-muted font-mono text-xs gap-3">
              <Shield className="w-10 h-10 text-emerald-500/40" />
              <span>Все технологии покрыты нормативами. Рисков нет.</span>
            </div>
          ) : (
            <>
              <div className="text-[12.5px] text-muted font-mono leading-relaxed p-3 bg-panel/60 border border-panel rounded-lg">
                Эти технологии из PRD не найдены в таблице нормирования (SEC-OP / RAG-OP).
                Вы можете <span className="text-cyan-400">добавить норматив</span> для каждой
                или <span className="text-orange-400">перевести в риски клиента</span>.
                После настройки нажмите "Перегенерировать".
              </div>

              <div className="space-y-2">
                {unrecognizedTech.map((tech) => {
                  const mapping = getMappingForTech(tech);
                  const existingRisk = risks.find((r) => r.title === tech);
                  const isResolved = existingRisk?.status === "resolved";
                  const isNorm = mapping?.action === "norm";

                  return (
                    <div
                      key={tech}
                      className={`border rounded-lg p-3 transition-colors ${
                        isResolved
                          ? "border-emerald-900/30 bg-emerald-950/10"
                          : isNorm
                            ? "border-cyan-900/30 bg-cyan-950/10"
                            : "border-panel bg-panel/30"
                      }`}
                    >
                      <div className="flex items-start justify-between gap-3">
                        <div className="flex-1 min-w-0">
                          <div className="flex items-center gap-2">
                            <span className="text-xs font-bold text-primary font-mono">
                              {tech}
                            </span>
                            {isResolved && (
                              <span className="text-[11.25px] text-emerald-400 font-mono flex items-center gap-1">
                                <Check className="w-3 h-3" /> Решён
                              </span>
                            )}
                          </div>
                          {existingRisk && (
                            <p className="text-[12.5px] text-muted font-mono mt-1 line-clamp-2">
                              {existingRisk.description}
                            </p>
                          )}
                        </div>

                        <div className="flex items-center gap-1.5 shrink-0">
                          <button
                            onClick={() => {
                              updateMapping(tech, "norm");
                              setShowAddNorm(tech);
                            }}
                            className={`px-2.5 py-1.5 rounded text-[11.25px] font-mono font-bold transition-all border cursor-pointer ${
                              isNorm
                                ? "bg-cyan-950 border-cyan-700 text-cyan-300"
                                : "bg-elevated border-subtle text-muted hover:bg-cyan-950/50 hover:border-cyan-800 hover:text-cyan-300"
                            }`}
                          >
                            <Plus className="w-3 h-3 inline mr-1" />
                            Норматив
                          </button>
                          <button
                            onClick={() => updateMapping(tech, "client_risk")}
                            className={`px-2.5 py-1.5 rounded text-[11.25px] font-mono font-bold transition-all border cursor-pointer ${
                              !isNorm
                                ? "bg-orange-950 border-orange-700 text-orange-300"
                                : "bg-elevated border-subtle text-muted hover:bg-orange-950/50 hover:border-orange-800 hover:text-orange-300"
                            }`}
                          >
                            Риск
                          </button>
                        </div>
                      </div>

                      {existingRisk && existingRisk.resolvedTo && (
                        <div className="mt-2 text-[11.25px] text-muted font-mono">
                          Привязан к нормативу:{" "}
                          <span className="text-cyan-400">{existingRisk.resolvedTo}</span>
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>

              <div className="sticky bottom-0 pt-3 border-t border-panel bg-page">
                <button
                  onClick={() => setShowRegenerate(true)}
                  disabled={isRegenerating || !hasChanges()}
                  className={`w-full py-3 rounded-lg font-bold font-mono text-xs transition-all border flex items-center justify-center gap-2 cursor-pointer ${
                    isRegenerating || !hasChanges()
                      ? "bg-elevated border-panel text-muted cursor-not-allowed"
                      : "bg-cyan-950 border-cyan-700 text-cyan-300 hover:bg-cyan-900 hover:border-cyan-600 hover:text-white"
                  }`}
                >
                  <RefreshCw className={`w-4 h-4 ${isRegenerating ? "animate-spin" : ""}`} />
                  {isRegenerating ? "Регенерация..." : "Перегенерировать схему"}
                </button>
              </div>
            </>
          )}
        </div>
      </div>

      {showAddNorm && (
        <AddNormModal
          techName={showAddNorm}
          onSave={(norm) => handleAddNorm(showAddNorm, norm)}
          onClose={() => setShowAddNorm(null)}
        />
      )}

      <RegenerateModal
        open={showRegenerate}
        onClose={() => setShowRegenerate(false)}
        onRegenerate={(feedback, _fresh, choice) => {
          setShowRegenerate(false);
          onRegenerate(mappings, feedback, choice);
        }}
        isRegenerating={isRegenerating}
        initialError={renderError}
      />
    </>
  );
}
