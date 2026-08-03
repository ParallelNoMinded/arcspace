import { useState, useMemo } from "react";
import { Search, Shield, Clock, ArrowLeft, ChevronDown, ChevronRight } from "lucide-react";
import { useNormsState } from "../context/NormsContext";
import type { NormItem } from "../types";

function NormCard({ norm, isExpanded, onToggle }: { norm: NormItem; isExpanded: boolean; onToggle: () => void }) {
  return (
    <div className="border border-panel rounded-lg bg-card/60 overflow-hidden">
      <button
        onClick={onToggle}
        className="w-full flex items-center justify-between px-4 py-3 hover:bg-panel/40 transition-colors cursor-pointer text-left"
      >
        <div className="flex items-center gap-3 min-w-0">
          <div className="w-8 h-8 rounded-lg bg-cyan-950/30 border border-cyan-800/30 flex items-center justify-center shrink-0">
            <Shield className="w-4 h-4 text-cyan-400" />
          </div>
          <div className="min-w-0">
            <div className="flex items-center gap-2">
              <span className="text-xs font-mono font-bold text-cyan-400">{norm.id}</span>
              <span className={`text-[12.5px] font-mono px-1.5 py-0.5 rounded ${
                norm.difficultyLevel === "Easy" ? "bg-emerald-950/30 text-emerald-300" :
                norm.difficultyLevel === "Medium" ? "bg-amber-950/30 text-amber-300" :
                "bg-red-950/30 text-red-300"
              }`}>
                {norm.difficultyLevel}
              </span>
            </div>
            <h3 className="text-sm font-semibold text-primary truncate">{norm.title}</h3>
          </div>
        </div>
        <div className="flex items-center gap-4 shrink-0">
          <div className="text-right">
            <p className="text-[12.5px] text-muted font-mono">Human</p>
            <p className="text-xs font-bold text-primary">{norm.baseHours}ч</p>
          </div>
          <div className="text-right">
            <p className="text-[12.5px] text-muted font-mono">AI</p>
            <p className="text-xs font-bold text-cyan-400">{norm.vibecodingHours}ч</p>
          </div>
          <div className="text-right hidden sm:block">
            <p className="text-[12.5px] text-muted font-mono">Support</p>
            <p className="text-xs font-bold text-secondary">{norm.supportHoursMonthly}ч/мес</p>
          </div>
          {isExpanded ? <ChevronDown className="w-4 h-4 text-muted" /> : <ChevronRight className="w-4 h-4 text-muted" />}
        </div>
      </button>

      {isExpanded && (
        <div className="px-4 pb-4 pt-0 border-t border-panel/50">
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4 mt-3">
            <div>
              <p className="text-[12.5px] font-mono text-muted uppercase tracking-wider mb-1">Definition of Ready</p>
              <ul className="space-y-1">
                {(norm.dorItems?.length ? norm.dorItems : [norm.dor]).map((item, i) => (
                  <li key={i} className="text-[13.75px] text-secondary font-mono flex gap-1.5">
                    <span className="text-emerald-400 shrink-0">✓</span>
                    {item}
                  </li>
                ))}
              </ul>
            </div>
            <div>
              <p className="text-[12.5px] font-mono text-muted uppercase tracking-wider mb-1">Definition of Done</p>
              <ul className="space-y-1">
                {(norm.dodItems?.length ? norm.dodItems : [norm.dod]).map((item, i) => (
                  <li key={i} className="text-[13.75px] text-secondary font-mono flex gap-1.5">
                    <span className="text-cyan-400 shrink-0">◆</span>
                    {item}
                  </li>
                ))}
              </ul>
            </div>
          </div>

          {norm.recipe && norm.recipe.length > 0 && (
            <div className="mt-3">
              <p className="text-[12.5px] font-mono text-muted uppercase tracking-wider mb-1">AI-рецепт сборки</p>
              <ol className="space-y-0.5">
                {norm.recipe.map((step, i) => (
                  <li key={i} className="text-[13.75px] text-secondary font-mono flex gap-1.5">
                    <span className="text-amber-400 shrink-0">{i + 1}.</span>
                    {step}
                  </li>
                ))}
              </ol>
            </div>
          )}

          {norm.bdd && (
            <div className="mt-3">
              <p className="text-[12.5px] font-mono text-muted uppercase tracking-wider mb-1">BDD-сценарий</p>
              <pre className="text-[12.5px] text-cyan-300/80 font-mono p-2 bg-page rounded border border-subtle whitespace-pre-wrap leading-relaxed">
                {norm.bdd}
              </pre>
            </div>
          )}

          <div className="mt-3 flex items-center gap-3 text-[12.5px] font-mono text-muted">
            {norm.category && <span>Категория: <span className="text-secondary">{norm.category}</span></span>}
            {norm.sheetName && <span>Источник: <span className="text-secondary">{norm.sheetName}</span></span>}
            {norm.scaleDescription && <span>Масштаб: <span className="text-secondary">{norm.scaleDescription}</span></span>}
            {norm.risksBlockers && (
              <span className="text-red-400">Риски: {norm.risksBlockers}</span>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

export function NormsPage({ onBack }: { onBack: () => void }) {
  const { allNorms, isDbLoading } = useNormsState();
  const [search, setSearch] = useState("");
  const [categoryFilter, setCategoryFilter] = useState<string>("all");
  const [expandedId, setExpandedId] = useState<string | null>(null);

  const categories = useMemo(() => {
    const cats = new Set<string>();
    allNorms.forEach(n => n.category && cats.add(n.category));
    return Array.from(cats).sort();
  }, [allNorms]);

  const filtered = useMemo(() => {
    return allNorms.filter(n => {
      if (search) {
        const q = search.toLowerCase();
        if (!n.id.toLowerCase().includes(q) && !n.title.toLowerCase().includes(q)) return false;
      }
      if (categoryFilter !== "all" && n.category !== categoryFilter) return false;
      return true;
    });
  }, [allNorms, search, categoryFilter]);

  return (
    <div className="h-full flex flex-col">
      <div className="h-9 bg-panel border-b border-panel/80 flex items-center justify-between px-4">
        <div className="flex items-center gap-3">
          <button
            onClick={onBack}
            className="flex items-center gap-1 text-[12.5px] font-mono text-muted hover:text-accent transition-colors cursor-pointer"
          >
            <ArrowLeft className="w-3 h-3" />
            Назад
          </button>
          <span className="text-[12.5px] uppercase tracking-wider text-secondary font-mono font-bold">
            Каталог нормативов
          </span>
          <span className="text-[11.25px] text-muted font-mono">
            {filtered.length} из {allNorms.length}
          </span>
        </div>
        {isDbLoading && <Clock className="w-3 h-3 text-muted animate-spin" />}
      </div>

      <div className="px-4 py-3 bg-panel/40 border-b border-panel flex items-center gap-3">
        <div className="relative flex-1 max-w-sm">
          <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-muted" />
          <input
            type="text"
            value={search}
            onChange={e => setSearch(e.target.value)}
            placeholder="Поиск по ID или названию..."
            className="w-full bg-input border border-panel/80 rounded-lg pl-8 pr-3 py-1.5 text-xs text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500 font-mono"
          />
        </div>
        <select
          value={categoryFilter}
          onChange={e => setCategoryFilter(e.target.value)}
          className="bg-input border border-panel/80 rounded-lg px-2.5 py-1.5 text-xs text-primary font-mono focus:outline-none focus:border-cyan-500 cursor-pointer"
        >
          <option value="all">Все категории</option>
          {categories.map(cat => (
            <option key={cat} value={cat}>{cat}</option>
          ))}
        </select>
      </div>

      <div className="flex-1 overflow-y-auto p-4">
        <div className="space-y-2 max-w-4xl mx-auto">
          {filtered.map(norm => (
            <NormCard
              key={norm.id}
              norm={norm}
              isExpanded={expandedId === norm.id}
              onToggle={() => setExpandedId(expandedId === norm.id ? null : norm.id)}
            />
          ))}
          {filtered.length === 0 && (
            <div className="text-center py-16">
              <p className="text-muted font-mono text-sm">Нормативы не найдены</p>
              <p className="text-muted text-xs mt-1">Попробуйте изменить параметры поиска</p>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
