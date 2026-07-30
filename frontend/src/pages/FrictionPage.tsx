import { useState, useEffect, useCallback } from "react";
import { fetchFrictionConfig, saveFrictionConfig } from "../services/api";
import { FrictionConfig, DomainConfig, FrictionParam } from "../types";
import { ChevronDown, ChevronRight, Settings, Save, ArrowLeft } from "lucide-react";

const categories = ["Backend", "Frontend", "DevOps", "Data", "Security", "Integration"];

function calcIcorp(domains: DomainConfig[], category: string): number {
  let sum = 0;
  for (const d of domains) {
    let domainSum = 0;
    for (const p of d.params) {
      if (p.selectedIdx >= 0 && p.selectedIdx < p.options.length) {
        domainSum += p.options[p.selectedIdx].value;
      }
    }
    const relevance = d.relevance[category] ?? 1;
    sum += domainSum * relevance;
  }
  return Math.round((1 + sum) * 100) / 100;
}

export function FrictionPage({ onBack }: { onBack: () => void }) {
  const [config, setConfig] = useState<FrictionConfig | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [expandedDomains, setExpandedDomains] = useState<Set<string>>(new Set(["A"]));

  useEffect(() => {
    fetchFrictionConfig().then((cfg) => {
      setConfig(cfg);
      setLoading(false);
    }).catch((err) => {
      setLoadError(err instanceof Error ? err.message : "Ошибка загрузки");
      setLoading(false);
    });
  }, []);

  const toggleDomain = (code: string) => {
    setExpandedDomains((prev) => {
      const next = new Set(prev);
      if (next.has(code)) next.delete(code);
      else next.add(code);
      return next;
    });
  };

  const handleSelectOption = useCallback((domainIdx: number, paramIdx: number, optionIdx: number) => {
    if (!config) return;
    const updated = { ...config };
    updated.domains = updated.domains.map((d, di) => {
      if (di !== domainIdx) return d;
      return {
        ...d,
        params: d.params.map((p, pi) => {
          if (pi !== paramIdx) return p;
          return { ...p, selectedIdx: optionIdx };
        }),
      };
    });
    setConfig(updated);
    setSaved(false);
  }, [config]);

  const handleRelevanceChange = useCallback((domainIdx: number, category: string, value: number) => {
    if (!config) return;
    const updated = { ...config };
    updated.domains = updated.domains.map((d, di) => {
      if (di !== domainIdx) return d;
      return {
        ...d,
        relevance: { ...d.relevance, [category]: value },
      };
    });
    setConfig(updated);
    setSaved(false);
  }, [config]);

  const handleSave = useCallback(async () => {
    if (!config) return;
    setSaving(true);
    try {
      await saveFrictionConfig(config);
      setSaved(true);
      setTimeout(() => setSaved(false), 2000);
    } catch (e) {
      console.error("save failed", e);
    } finally {
      setSaving(false);
    }
  }, [config]);

  if (loading) {
    return (
      <div className="min-h-screen bg-page flex items-center justify-center">
        <div className="text-muted text-sm">Загрузка конфигурации...</div>
      </div>
    );
  }

  if (loadError) {
    return (
      <div className="min-h-screen bg-page flex items-center justify-center">
        <div className="text-center">
          <div className="text-red-400 text-sm mb-2">Ошибка: {loadError}</div>
          <button onClick={() => { setLoadError(null); setLoading(true); fetchFrictionConfig().then((cfg) => { setConfig(cfg); setLoading(false); }).catch((err) => { setLoadError(err instanceof Error ? err.message : "Ошибка загрузки"); setLoading(false); }); }} className="px-4 py-2 bg-cyan-600 hover:bg-cyan-500 text-white text-xs rounded-lg cursor-pointer">
            Повторить
          </button>
        </div>
      </div>
    );
  }

  const icorpPreview = categories.map((cat) => ({
    category: cat,
    value: config ? calcIcorp(config.domains, cat) : 1,
  }));

  return (
    <div className="min-h-screen bg-page text-primary overflow-y-auto">
      <div className="max-w-4xl mx-auto px-4 py-6">
        {/* Header */}
        <div className="flex items-center justify-between mb-6">
          <div className="flex items-center gap-3">
            <button onClick={onBack} className="text-muted hover:text-primary transition-colors cursor-pointer">
              <ArrowLeft className="w-5 h-5" />
            </button>
            <Settings className="w-5 h-5 text-cyan-400" />
            <h1 className="text-lg font-bold">Enterprise Friction Matrix</h1>
          </div>
          <button
            onClick={handleSave}
            disabled={saving}
            className="flex items-center gap-2 px-4 py-2 bg-cyan-600 hover:bg-cyan-500 dark:text-white text-heading text-xs font-bold rounded-lg transition-colors disabled:opacity-50 cursor-pointer"
          >
            <Save className="w-3.5 h-3.5" />
            {saving ? "Сохранение..." : saved ? "Сохранено" : "Сохранить"}
          </button>
        </div>

        {/* I_corp preview */}
        <div className="bg-panel/40 border border-panel rounded-xl p-4 mb-6">
          <div className="text-[10px] uppercase tracking-wider text-muted font-mono font-bold mb-3">
            I_corp по категориям задач
          </div>
          <div className="grid grid-cols-3 sm:grid-cols-6 gap-3">
            {icorpPreview.map(({ category, value }) => (
              <div key={category} className="bg-elevated/50 rounded-lg p-3 text-center border border-panel">
                <div className="text-[8px] text-muted font-mono uppercase">{category}</div>
                <div className="text-lg font-bold mt-1" style={{ color: value > 2 ? "#f87171" : value > 1.5 ? "#fbbf24" : "#34d399" }}>
                  {value.toFixed(2)}
                </div>
              </div>
            ))}
          </div>
        </div>

        {/* Domains */}
        {(!config || !config.domains || config.domains.length === 0) && !loading && (
          <div className="bg-panel/40 border border-panel rounded-xl p-6 text-center">
            <p className="text-muted text-sm">Конфигурация не загружена. Нажмите «Сохранить» для инициализации.</p>
          </div>
        )}
        <div className="space-y-3">
          {config?.domains.map((domain, di) => {
            const isOpen = expandedDomains.has(domain.domainCode);
            const domainSum = domain.params.reduce((s, p) => s + (p.options[p.selectedIdx]?.value ?? 0), 0);
            const domainMax = domain.params.reduce((s, p) => s + Math.max(...p.options.map((o) => o.value)), 0);

            return (
              <div key={domain.domainCode} className="bg-panel/40 border border-panel rounded-xl overflow-hidden">
                {/* Domain header */}
                <button
                  onClick={() => toggleDomain(domain.domainCode)}
                  className="w-full flex items-center gap-3 px-4 py-3 bg-elevated/30 hover:bg-elevated/50 text-left transition-colors cursor-pointer"
                >
                  {isOpen ? <ChevronDown className="w-4 h-4 text-cyan-400 shrink-0" /> : <ChevronRight className="w-4 h-4 text-muted shrink-0" />}
                  <span className="text-xs font-mono text-cyan-400 font-bold shrink-0">{domain.domainCode}</span>
                  <span className="text-xs text-primary truncate">{domain.domainName}</span>
                  <div className="ml-auto flex items-center gap-2 text-[9px] font-mono">
                    <span className="text-muted">Σ {domainSum.toFixed(2)}</span>
                    <div className="w-20 h-1.5 bg-panel rounded-full overflow-hidden">
                      <div
                        className="h-full rounded-full transition-all"
                        style={{
                          width: `${(domainSum / Math.max(domainMax, 0.01)) * 100}%`,
                          backgroundColor: domainSum > domainMax * 0.6 ? "#f87171" : domainSum > domainMax * 0.3 ? "#fbbf24" : "#34d399",
                        }}
                      />
                    </div>
                  </div>
                </button>

                {/* Domain content */}
                {isOpen && (
                  <div className="px-4 pb-4 space-y-4">
                    {domain.params.map((param, pi) => (
                      <ParamRow
                        key={param.code}
                        param={param}
                        onSelect={(oi) => handleSelectOption(di, pi, oi)}
                      />
                    ))}

                    {/* Relevance sliders */}
                    <div className="border-t border-panel pt-3 mt-2">
                      <div className="text-[9px] uppercase tracking-wider text-muted font-mono font-bold mb-2">
                        Relevance по категориям (0.0 – 1.0)
                      </div>
                      <div className="grid grid-cols-3 sm:grid-cols-6 gap-2">
                        {categories.map((cat) => (
                          <div key={cat} className="flex flex-col items-center gap-0.5">
                            <span className="text-[7px] text-muted font-mono">{cat}</span>
                            <input
                              type="range"
                              min="0"
                              max="1"
                              step="0.05"
                              value={domain.relevance[cat] ?? 0}
                              onChange={(e) => handleRelevanceChange(di, cat, parseFloat(e.target.value))}
                              className="w-full h-1 appearance-none bg-panel rounded-full outline-none cursor-pointer"
                              style={{ accentColor: "#22d3ee" }}
                            />
                            <span className="text-[9px] font-mono font-bold" style={{
                              color: (domain.relevance[cat] ?? 0) > 0.7 ? "#f87171" : (domain.relevance[cat] ?? 0) > 0.3 ? "#fbbf24" : "#34d399",
                            }}>
                              {(domain.relevance[cat] ?? 0).toFixed(2)}
                            </span>
                          </div>
                        ))}
                      </div>
                    </div>
                  </div>
                )}
              </div>
            );
          })}
        </div>

        {/* Save button at bottom */}
        <div className="mt-6 flex justify-center">
          <button
            onClick={handleSave}
            disabled={saving}
            className="flex items-center gap-2 px-6 py-3 bg-cyan-600 hover:bg-cyan-500 dark:text-white text-heading text-sm font-bold rounded-xl transition-colors disabled:opacity-50 cursor-pointer"
          >
            <Save className="w-4 h-4" />
            {saving ? "Сохранение..." : saved ? "✓ Сохранено" : "Сохранить конфигурацию"}
          </button>
        </div>
      </div>
    </div>
  );
}

// --- ParamRow component ---

function ParamRow({ param, onSelect }: { param: FrictionParam; onSelect: (optionIdx: number) => void }) {
  const currentOpt = param.options[param.selectedIdx];

  return (
    <div className="border border-panel rounded-lg p-3">
      <div className="flex items-center gap-2 mb-2">
        <span className="text-[9px] font-mono text-cyan-500 font-bold">{param.code}</span>
        <span className="text-[11px] text-primary font-medium">{param.name}</span>
        <span className="ml-auto text-[9px] font-mono" style={{ color: (currentOpt?.value ?? 0) > 0.3 ? "#f87171" : (currentOpt?.value ?? 0) > 0.1 ? "#fbbf24" : "#34d399" }}>
          F = +{currentOpt?.value.toFixed(2) ?? "0.00"}
        </span>
      </div>
      <div className="space-y-1.5">
        {param.options.map((opt, oi) => (
          <label
            key={oi}
            className={`flex items-start gap-3 px-3 py-2 rounded-lg cursor-pointer transition-colors ${
              param.selectedIdx === oi
                ? "bg-cyan-950/40 border border-cyan-700/50"
                : "bg-panel/30 border border-transparent hover:bg-elevated/40"
            }`}
          >
            <input
              type="radio"
              name={param.code}
              checked={param.selectedIdx === oi}
              onChange={() => onSelect(oi)}
              className="mt-0.5 shrink-0 accent-cyan-500"
            />
            <div className="flex-1 min-w-0">
              <div className="flex items-center gap-2">
                <span className="text-[10px] text-primary">{opt.label}</span>
                <span className={`text-[9px] font-mono font-bold ${
                  opt.value === 0 ? "text-emerald-400" : opt.value > 0.3 ? "text-red-400" : "text-amber-400"
                }`}>
                  +{opt.value.toFixed(2)}
                </span>
              </div>
              <div className="text-[8px] text-muted mt-0.5 leading-relaxed">{opt.impact}</div>
            </div>
          </label>
        ))}
      </div>
    </div>
  );
}
