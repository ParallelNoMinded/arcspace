import { Shield, Zap, Copy, Check, Play, RefreshCw } from "lucide-react";
import { NormItem } from "../types";

interface NormativePanelProps {
  recognizedNorms: NormItem[];
  isDbLoading: boolean;
  selectedNormId: string;
  activeSelectedNorm: NormItem;
  totalTraditional: number;
  totalVibecoding: number;
  savingsPercent: number;
  speedMultiplier: string;
  bddRunning: boolean;
  bddLog: string[];
  copiedRecipe: boolean;
  onSelectNorm: (id: string) => void;
  onRunBdd: () => void;
  onCopyRecipe: (recipe: string[]) => void;
}

export function NormativePanel({
  recognizedNorms,
  isDbLoading,
  selectedNormId,
  activeSelectedNorm,
  totalTraditional,
  totalVibecoding,
  savingsPercent,
  speedMultiplier,
  bddRunning,
  bddLog,
  copiedRecipe,
  onSelectNorm,
  onRunBdd,
  onCopyRecipe,
}: NormativePanelProps) {
  return (
    <section className="xl:col-span-5 bg-page xl:h-full flex flex-col overflow-hidden">
      <div className="h-9 bg-panel border-b border-panel/80 flex items-center justify-between px-4">
        <span className="text-[10px] uppercase tracking-wider text-secondary font-mono font-bold flex items-center gap-2">
          <Shield className="w-4.5 h-4.5 text-cyan-400" /> ИИ-Смета проекта (WBS-Ведомость)
        </span>
        <span className="text-[9px] text-cyan-500 font-mono">
          BACKEND SYNCED: OK
        </span>
      </div>

      <div className="p-4 bg-panel/40 border-b border-panel grid grid-cols-3 gap-2.5">
        <div className="bg-card border border-panel p-2.5 rounded-lg flex flex-col">
          <span className="text-[8.5px] text-muted font-mono uppercase">Traditional</span>
          <span className="text-sm font-semibold text-primary mt-1">{totalTraditional} ч</span>
          <span className="text-[8px] text-muted mt-0.5 font-mono">Оценка человека</span>
        </div>
        <div className="bg-card border border-cyan-950/60 p-2.5 rounded-lg flex flex-col relative overflow-hidden">
          <div className="absolute right-0 top-0 w-12 h-12 bg-cyan-500/5 rounded-full blur-md"></div>
          <span className="text-[8.5px] text-cyan-400 font-mono uppercase">Vibecoding</span>
          <span className="text-sm font-black text-cyan-400 mt-1">{totalVibecoding} ч</span>
          <span className="text-[8px] text-cyan-500 mt-0.5 font-mono">ИИ-Автоматизация</span>
        </div>
        <div className="bg-card border border-emerald-950/60 p-2.5 rounded-lg flex flex-col">
          <span className="text-[8.5px] text-emerald-400 font-mono uppercase">Экономия времени</span>
          <span className="text-sm font-black text-emerald-400 mt-1">-{savingsPercent}%</span>
          <span className="text-[8px] text-emerald-500/80 mt-0.5 font-mono">Сжатие в {speedMultiplier}x</span>
        </div>
      </div>

      <div className="flex-1 overflow-y-auto p-4 flex flex-col gap-4">
        {isDbLoading ? (
          <div className="flex-1 flex flex-col items-center justify-center py-10 font-mono text-xs text-muted gap-3">
            <RefreshCw className="w-5 h-5 text-cyan-400 animate-spin" />
            <span>Загрузка нормативов...</span>
          </div>
        ) : (
          <table className="w-full text-left text-xs border-separate border-spacing-y-1.5">
            <thead className="text-[9px] uppercase tracking-wider text-muted font-mono">
              <tr>
                <th className="px-2 pb-1.5">Показатель</th>
                <th className="px-2 pb-1.5">Стандарт требований</th>
                <th className="px-2 pb-1.5 text-right">Человек</th>
                <th className="px-2 pb-1.5 text-right">ИИ</th>
              </tr>
            </thead>
            <tbody>
              {recognizedNorms.map((norm) => {
                const isSelected = selectedNormId === norm.id;
                const isSec = norm.id.startsWith("SEC-OP");

                return (
                  <tr
                    key={norm.id}
                    onClick={() => onSelectNorm(norm.id)}
                    className={`group transition-all duration-150 rounded-lg cursor-pointer ${
                      isSelected
                        ? "bg-elevated border border-subtle/60 shadow-lg text-heading"
                        : "bg-card/50 border border-panel text-secondary hover:bg-elevated/30 hover:text-primary"
                    }`}
                  >
                    <td className="px-2.5 py-3 rounded-l-lg font-mono">
                      <span
                        className={`px-2 py-0.5 rounded text-[10px] font-bold ${
                          isSec
                            ? isSelected
                              ? "bg-blue-600/20 text-blue-300"
                              : "bg-blue-950/40 text-blue-400"
                            : isSelected
                              ? "bg-emerald-600/20 text-emerald-300"
                              : "bg-emerald-950/40 text-emerald-400"
                        }`}
                      >
                        {norm.id}
                      </span>
                    </td>
                    <td className="px-2 py-3 font-medium">
                      <div className="line-clamp-1">{norm.title}</div>
                      <div className="text-[9px] text-muted italic mt-0.5 line-clamp-1 font-mono">
                        {norm.bdd?.split("\n")[0] ?? "—"}
                      </div>
                    </td>
                    <td className="px-2 py-3 text-right font-mono text-secondary group-hover:text-primary">
                      {norm.baseHours}ч
                    </td>
                    <td className="px-2.5 py-3 rounded-r-lg text-right font-black font-mono text-cyan-400">
                      {norm.vibecodingHours}ч
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}

        <div className="border border-panel/80 bg-[var(--svg-global-bg)] rounded-xl p-4 flex flex-col gap-4 mt-auto">
          <div className="flex justify-between items-center border-b border-panel pb-2.5">
            <div className="flex items-center gap-2">
              <Zap className="w-4 h-4 text-cyan-400 animate-bounce" />
              <h4 className="text-[10px] font-bold tracking-widest text-primary font-mono uppercase">
                ИИ-РЕЦЕПТ СБОРКИ: {activeSelectedNorm.id}
              </h4>
            </div>
            <span className="text-[9px] font-mono px-2 py-0.5 rounded bg-cyan-950 text-cyan-300">
              Class Level: High
            </span>
          </div>

            <p className="text-xs text-primary leading-relaxed font-sans">
            {activeSelectedNorm.dor}
          </p>

          <div className="space-y-2">
            <span className="text-[9px] uppercase tracking-wider text-muted font-mono">
              Шаги по развертыванию решения:
            </span>
            <div className="space-y-1.5 pl-1.5">
              {activeSelectedNorm.recipe?.map((step, idx) => (
                <div
                  key={idx}
                  className="text-[10px] flex items-start gap-2.5 text-secondary select-all leading-normal"
                >
                  <span className="w-1.5 h-1.5 rounded-full bg-cyan-500 mt-1.5 shrink-0"></span>
                  <span>{step}</span>
                </div>
              ))}
            </div>
          </div>

          {(activeSelectedNorm.dorItems?.length > 0 || activeSelectedNorm.dodItems?.length > 0) && (
            <div className="grid grid-cols-2 gap-2">
              {activeSelectedNorm.dorItems?.length > 0 && (
                <div className="p-2.5 bg-panel/60 border border-amber-900/30 rounded-lg">
                  <span className="text-[9px] uppercase tracking-wider text-amber-400 font-mono font-bold">DoR</span>
                  <div className="mt-1.5 space-y-1">
                    {activeSelectedNorm.dorItems.map((item, idx) => (
                      <div key={idx} className="flex items-start gap-1.5 text-[9px] text-secondary">
                        <span className="text-amber-500 mt-0.5 shrink-0">▸</span>
                        <span>{item}</span>
                      </div>
                    ))}
                  </div>
                </div>
              )}
              {activeSelectedNorm.dodItems?.length > 0 && (
                <div className="p-2.5 bg-panel/60 border border-emerald-900/30 rounded-lg">
                  <span className="text-[9px] uppercase tracking-wider text-emerald-400 font-mono font-bold">DoD</span>
                  <div className="mt-1.5 space-y-1">
                    {activeSelectedNorm.dodItems.map((item, idx) => (
                      <div key={idx} className="flex items-start gap-1.5 text-[9px] text-secondary">
                        <span className="text-emerald-500 mt-0.5 shrink-0">✓</span>
                        <span>{item}</span>
                      </div>
                    ))}
                  </div>
                </div>
              )}
            </div>
          )}

          <div className="p-3 bg-panel border border-panel rounded-lg font-mono text-[10px]">
            <div className="text-muted uppercase tracking-widest mb-1.5 flex justify-between items-center">
              <span>Спецификация приемки BDD:</span>
              <span className="text-cyan-400">[AI EVALUATED]</span>
            </div>
            <pre className="text-cyan-300/80 bg-panel p-2 rounded border border-panel overflow-x-auto whitespace-pre-wrap leading-relaxed select-all">
              {activeSelectedNorm.bdd ?? "—"}
            </pre>

            {bddLog.length > 0 && (
              <div className="mt-3 p-2.5 border border-cyan-900/40 bg-panel rounded text-[9.5px] text-secondary flex flex-col gap-1 max-h-36 overflow-y-auto leading-normal">
                {bddLog.map((logLine, idx) => (
                  <div
                    key={idx}
                    className={`${
                      logLine.includes("SUCCESS")
                        ? "text-emerald-400 font-bold"
                        : logLine.includes("INIT")
                          ? "text-secondary"
                          : "text-muted"
                    }`}
                  >
                    {logLine}
                  </div>
                ))}
              </div>
            )}

            <div className="flex gap-2.5 mt-3 pt-2.5 border-t border-panel">
              <button
                onClick={() => onCopyRecipe(activeSelectedNorm.recipe ?? [])}
                className="flex-1 py-2 bg-elevated hover:bg-elevated hover:text-heading rounded border border-panel hover:border-subtle font-medium transition-all cursor-pointer flex items-center justify-center gap-1.5"
              >
                {copiedRecipe ? (
                  <>
                    <Check className="w-3.5 h-3.5 text-green-400" />
                    <span>Скопировано</span>
                  </>
                ) : (
                  <>
                    <Copy className="w-3.5 h-3.5 text-muted" />
                    <span>Скопировать рецепт</span>
                  </>
                )}
              </button>

              <button
                onClick={onRunBdd}
                disabled={bddRunning}
                className={`flex-1 py-2 rounded font-semibold transition-all border cursor-pointer flex items-center justify-center gap-1.5 ${
                  bddRunning
                    ? "bg-elevated border-panel text-muted cursor-not-allowed"
                    : "bg-cyan-950 border-cyan-800/80 text-cyan-300 hover:bg-cyan-900 hover:border-cyan-700 hover:text-white"
                }`}
              >
                <Play
                  className={`w-3.5 h-3.5 ${bddRunning ? "animate-spin text-muted" : "text-cyan-400"}`}
                />
                <span>{bddRunning ? "В работе..." : "Запустить BDD-тест"}</span>
              </button>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
