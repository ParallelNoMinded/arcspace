import { useState, useEffect } from "react";
import { FlaskConical, Package, Rocket, UserCog, Check } from "lucide-react";
import { useAuth } from "../hooks/useAuth";
import {
  PRESET_SLOTS,
  fetchAnalysisPresets,
  saveAnalysisPreset,
  type AnalysisPreset,
  type PresetSlot,
} from "../services/analysisPresetsApi";
import { fetchFCCProviders, type ProviderInfo } from "../services/api";

interface Props {
  onSelect: (provider: string, model: string) => void;
  onCustom: () => void;
  onBack: () => void;
}

const TILE_ICONS: Record<PresetSlot, typeof FlaskConical> = {
  rnd: FlaskConical,
  mvp: Package,
  prod: Rocket,
};

export function ModelTilesPage({ onSelect, onCustom, onBack }: Props) {
  const { isAdmin } = useAuth();
  const [presets, setPresets] = useState<AnalysisPreset[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [providers, setProviders] = useState<ProviderInfo[]>([]);
  const [editing, setEditing] = useState<PresetSlot | null>(null);
  const [editProvider, setEditProvider] = useState("");
  const [editModel, setEditModel] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    load();
  }, []);

  const load = async () => {
    try {
      setLoading(true);
      setPresets(await fetchAnalysisPresets());
      setError(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  };

  const startEdit = async (slot: PresetSlot) => {
    setEditing(slot);
    const cur = presets.find((p) => p.slot === slot);
    setEditProvider(cur?.provider ?? "");
    setEditModel(cur?.model ?? "");
    if (providers.length === 0) {
      try {
        setProviders(await fetchFCCProviders());
      } catch {
        setProviders([]);
      }
    }
  };

  const saveEdit = async (slot: PresetSlot) => {
    if (!editProvider.trim() || !editModel.trim()) return;
    setSaving(true);
    try {
      await saveAnalysisPreset(slot, editProvider.trim(), editModel.trim());
      setEditing(null);
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  };

  const presetOf = (slot: PresetSlot) => presets.find((p) => p.slot === slot);

  return (
    <div className="h-dvh flex flex-col items-center justify-center px-6 relative overflow-hidden">
      <div className="w-full max-w-4xl z-10 flex flex-col gap-5 animate-fade-in" style={{ maxHeight: "85vh" }}>
        <div className="flex flex-col items-center gap-2">
          <h1 className="text-2xl font-bold tracking-tight text-heading font-sans">
            На чём <span className="text-cyan-400">запускаем анализ</span>
          </h1>
          <div className="h-px w-24 bg-gradient-to-r from-transparent via-cyan-500/50 to-transparent"></div>
        </div>

        {error && (
          <div className="px-4 py-2 bg-red-950/30 border border-red-800/30 rounded-lg text-[11px] font-mono text-red-300 text-center">
            {error}
          </div>
        )}

        {loading ? (
          <div className="flex items-center justify-center py-20">
            <div className="w-6 h-6 border-2 border-cyan-400 border-t-transparent rounded-full animate-spin"></div>
            <span className="ml-3 text-xs font-mono text-secondary">Загрузка пресетов...</span>
          </div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3 px-1">
            {PRESET_SLOTS.map((slot) => {
              const Icon = TILE_ICONS[slot.id];
              const cur = presetOf(slot.id);
              const ready = !!cur;
              const isEditing = editing === slot.id;
              return (
                <div
                  key={slot.id}
                  onClick={() => {
                    if (!isEditing && ready && cur) onSelect(cur.provider, cur.model);
                  }}
                  className={`relative p-5 rounded-xl border-2 transition-all duration-200 ${
                    ready && !isEditing
                      ? "border-cyan-400/60 bg-cyan-950/10 hover:border-cyan-400 hover:shadow-[0_0_20px_rgba(6,182,212,0.12)] cursor-pointer"
                      : "border-panel bg-card/80"
                  }`}
                >
                  <div className="flex items-center gap-2 mb-1">
                    <Icon className="w-4 h-4 text-cyan-400" />
                    <span className="text-sm font-mono font-semibold text-primary">{slot.title}</span>
                  </div>
                  <div className="text-[11px] font-mono text-muted mb-3">{slot.description}</div>
                  {isEditing ? (
                    <div className="space-y-2" onClick={(e) => e.stopPropagation()}>
                      <select
                        value={editProvider}
                        onChange={(e) => setEditProvider(e.target.value)}
                        className="w-full bg-input border border-panel/80 rounded px-2 py-1.5 text-[11px] font-mono text-primary focus:outline-none focus:border-cyan-500"
                      >
                        <option value="">Провайдер...</option>
                        {providers.map((p) => (
                          <option key={p.name} value={p.name}>{p.name}</option>
                        ))}
                      </select>
                      <input
                        type="text"
                        value={editModel}
                        onChange={(e) => setEditModel(e.target.value)}
                        placeholder="Модель (например: anthropic/claude-haiku-5-5)"
                        className="w-full bg-input border border-panel/80 rounded px-2 py-1.5 text-[11px] font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                      />
                      <div className="flex gap-2">
                        <button
                          onClick={() => saveEdit(slot.id)}
                          disabled={saving || !editProvider.trim() || !editModel.trim()}
                          className="flex-1 px-3 py-1.5 bg-cyan-600 hover:bg-cyan-500 disabled:opacity-40 text-white text-[11px] font-mono rounded-lg cursor-pointer flex items-center justify-center gap-1"
                        >
                          <Check className="w-3 h-3" /> {saving ? "..." : "Сохранить"}
                        </button>
                        <button
                          onClick={() => setEditing(null)}
                          className="px-3 py-1.5 text-[11px] font-mono text-secondary hover:text-primary"
                        >
                          Отмена
                        </button>
                      </div>
                    </div>
                  ) : (
                    <>
                      <div className="text-[12.5px] font-mono text-primary">
                        {cur ? (
                          <>{cur.provider} · <span className="text-cyan-300">{cur.model}</span></>
                        ) : (
                          <span className="text-amber-300/80">Модель не назначена</span>
                        )}
                      </div>
                      {isAdmin && (
                        <button
                          onClick={(e) => { e.stopPropagation(); startEdit(slot.id); }}
                          className="mt-2 text-[11px] font-mono text-secondary hover:text-cyan-300 underline underline-offset-2 cursor-pointer"
                        >
                          {cur ? "Изменить" : "Назначить модель"}
                        </button>
                      )}
                      {!ready && !isAdmin && (
                        <div className="mt-1 text-[11px] font-mono text-muted">Попросите администратора назначить модель</div>
                      )}
                    </>
                  )}
                </div>
              );
            })}

            <div
              onClick={onCustom}
              className="relative p-5 rounded-xl border-2 border-dashed border-panel bg-card/40 hover:border-cyan-500/40 hover:bg-cyan-950/5 transition-all cursor-pointer"
            >
              <div className="flex items-center gap-2 mb-1">
                <UserCog className="w-4 h-4 text-secondary" />
                <span className="text-sm font-mono font-semibold text-primary">Выбери свою модель</span>
              </div>
              <div className="text-[11px] font-mono text-muted">Провайдеры, ключи и модели — как раньше</div>
            </div>
          </div>
        )}

        <div className="flex items-center pt-2 border-t border-panel/50">
          <button
            onClick={onBack}
            className="px-5 py-2.5 bg-elevated border-2 border-panel hover:border-cyan-500/60 rounded-lg text-xs font-mono text-primary transition-colors flex items-center gap-1.5 cursor-pointer"
          >
            ← Назад
          </button>
        </div>
      </div>
    </div>
  );
}
