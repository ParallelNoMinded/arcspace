import { useState, useEffect } from "react";
import { FlaskConical, Package, Rocket, UserCog, Check, ArrowLeft, ArrowRight, ChevronDown } from "lucide-react";
import { useAuth } from "../hooks/useAuth";
import {
  PRESET_SLOTS,
  fetchAnalysisPresets,
  saveAnalysisPreset,
  type AnalysisPreset,
  type PresetSlot,
} from "../services/analysisPresetsApi";
import { fetchFCCProviders, type ProviderInfo } from "../services/api";
import type { ModelPick } from "../domain/modelPick";
import { PickMark } from "../components/PickMark";
import { AdminModelRoutingPage } from "./AdminModelRoutingPage";

// «Подбор модели» (ADR-046): плашки RnD/MVP/Prod ссылаются на карточки
// «Моих моделей». Клик выбирает плашку (галочка), запуск — кнопкой «Анализировать».

interface Props {
  pick: ModelPick | null;
  onPick: (pick: ModelPick) => void;
  /** PRD загружен — анализ можно запускать. */
  canAnalyze: boolean;
  onAnalyze: () => void;
  onMyModels: () => void;
  onBack: () => void;
}

const TILE_ICONS: Record<PresetSlot, typeof FlaskConical> = {
  rnd: FlaskConical,
  mvp: Package,
  prod: Rocket,
};

const findProvider = (list: ProviderInfo[], name: string) =>
  list.find((p) => p.name.toLowerCase() === name.toLowerCase());

export function ModelTilesPage({ pick, onPick, canAnalyze, onAnalyze, onMyModels, onBack }: Props) {
  const { isAdmin } = useAuth();
  const [presets, setPresets] = useState<AnalysisPreset[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [providers, setProviders] = useState<ProviderInfo[]>([]);
  const [editing, setEditing] = useState<PresetSlot | null>(null);
  const [editProvider, setEditProvider] = useState("");
  const [editModel, setEditModel] = useState("");
  const [saving, setSaving] = useState(false);
  const [showRouting, setShowRouting] = useState(false);

  useEffect(() => {
    load();
    // Карточки — для подписи модели плашки; разработчику без прав список не нужен.
    fetchFCCProviders().then(setProviders).catch(() => setProviders([]));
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

  const startEdit = (slot: PresetSlot) => {
    setEditing(slot);
    const cur = presets.find((p) => p.slot === slot);
    setEditProvider(cur ? findProvider(providers, cur.provider)?.name ?? cur.provider : "");
    setEditModel(cur?.model ?? "");
  };

  const saveEdit = async (slot: PresetSlot) => {
    if (!editProvider.trim()) return;
    setSaving(true);
    try {
      await saveAnalysisPreset(slot, editProvider.trim(), editModel.trim());
      setEditing(null);
      await load();
      // Выбранная плашка сразу берёт новое назначение.
      if (pick?.slot === slot) onPick({ provider: editProvider.trim(), model: editModel.trim(), slot });
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  };

  const presetOf = (slot: PresetSlot) => presets.find((p) => p.slot === slot);
  // Модель плашки: своя, иначе модель карточки (синхронно с «Моими моделями»).
  const cardModel = (provider: string) => {
    const card = findProvider(providers, provider);
    return card?.effectiveModel || card?.model || "";
  };
  const editCardModel = cardModel(editProvider);
  const customPicked = !!pick && !pick.slot;

  const analyzeHint = !pick
    ? "Выберите плашку или модель"
    : !canAnalyze
      ? "Сначала загрузите PRD на стартовой странице"
      : undefined;

  return (
    <div className="h-dvh flex flex-col items-center px-6 py-6 relative overflow-hidden">
      <div className="w-full max-w-4xl z-10 flex flex-col gap-4 min-h-0 flex-1 animate-fade-in">
        <div className="flex flex-col items-center gap-2 shrink-0">
          <h1 className="text-2xl font-bold tracking-tight text-heading font-sans">
            Подбор <span className="text-cyan-400">модели</span>
          </h1>
          <div className="h-px w-24 bg-gradient-to-r from-transparent via-cyan-500/50 to-transparent"></div>
        </div>

        {error && (
          <div className="shrink-0 px-4 py-2 bg-red-950/30 border border-red-800/30 rounded-lg text-[11px] font-mono text-red-300 text-center">
            {error}
          </div>
        )}

        <div className="flex-1 min-h-0 overflow-y-auto flex flex-col gap-4">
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
                const isPicked = pick?.slot === slot.id;
                const model = cur ? cur.model || cardModel(cur.provider) : "";
                return (
                  <div
                    key={slot.id}
                    onClick={() => {
                      if (!isEditing && cur) onPick({ provider: cur.provider, model: cur.model, slot: slot.id });
                    }}
                    className={`relative p-5 rounded-xl border-2 transition-all duration-200 ${
                      isPicked
                        ? "border-cyan-400 bg-cyan-950/20 shadow-[0_0_20px_rgba(6,182,212,0.15)] cursor-pointer"
                        : ready && !isEditing
                          ? "border-panel bg-card/80 hover:border-cyan-400/60 cursor-pointer"
                          : "border-panel bg-card/80"
                    }`}
                  >
                    <div className="flex items-center gap-2 mb-1">
                      <Icon className="w-4 h-4 text-cyan-400 shrink-0" />
                      <span className="text-sm font-mono font-semibold text-primary">{slot.title}</span>
                      <span className="ml-auto" />
                      {isPicked && <PickMark />}
                    </div>
                    <div className="text-[11px] font-mono text-muted mb-3">{slot.description}</div>
                    {isEditing ? (
                      <div className="space-y-2" onClick={(e) => e.stopPropagation()}>
                        <select
                          value={editProvider}
                          onChange={(e) => setEditProvider(e.target.value)}
                          aria-label="Карточка модели"
                          className="w-full bg-input border border-panel/80 rounded px-2 py-1.5 text-[11px] font-mono text-primary focus:outline-none focus:border-cyan-500"
                        >
                          <option value="">Карточка из «Моих моделей»...</option>
                          {providers.map((p) => (
                            <option key={p.name} value={p.name}>
                              {p.name} — {p.effectiveModel || p.model || "без модели"}
                              {p.hasKey ? "" : " (нет ключа)"}
                            </option>
                          ))}
                        </select>
                        <input
                          type="text"
                          value={editModel}
                          onChange={(e) => setEditModel(e.target.value)}
                          placeholder={editCardModel ? `Модель карточки: ${editCardModel}` : "Модель (необязательно)"}
                          title="Пусто — модель карточки: правка карточки в «Моих моделях» сразу меняет плашку"
                          className="w-full bg-input border border-panel/80 rounded px-2 py-1.5 text-[11px] font-mono text-primary placeholder:text-muted focus:outline-none focus:border-cyan-500"
                        />
                        <div className="flex gap-2">
                          <button
                            onClick={() => saveEdit(slot.id)}
                            disabled={saving || !editProvider.trim()}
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
                        <div className="text-[12.5px] font-mono text-primary break-all">
                          {cur ? (
                            <>
                              {cur.provider} · <span className="text-cyan-300">{model || "модель не задана"}</span>
                              {!cur.model && model && <span className="text-muted"> (модель карточки)</span>}
                            </>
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
                onClick={onMyModels}
                className={`relative p-5 rounded-xl border-2 border-dashed transition-all cursor-pointer ${
                  customPicked
                    ? "border-cyan-400 bg-cyan-950/20"
                    : "border-panel bg-card/40 hover:border-cyan-500/40 hover:bg-cyan-950/5"
                }`}
              >
                <div className="flex items-center gap-2 mb-1">
                  <UserCog className="w-4 h-4 text-secondary shrink-0" />
                  <span className="text-sm font-mono font-semibold text-primary">Мои модели</span>
                  <span className="ml-auto" />
                  {customPicked && <PickMark />}
                </div>
                <div className="text-[11px] font-mono text-muted">
                  {customPicked ? (
                    <span className="text-cyan-300 break-all">
                      {pick.provider}
                      {pick.model ? ` · ${pick.model}` : ""}
                    </span>
                  ) : (
                    "Провайдеры, ключи и модели — выбрать свою"
                  )}
                </div>
              </div>
            </div>
          )}

          {isAdmin && (
            <div className="rounded-xl border border-panel bg-card/40 px-1">
              <button
                onClick={() => setShowRouting((s) => !s)}
                className="w-full flex items-center gap-2 px-4 py-3 text-left text-xs font-mono text-secondary hover:text-primary cursor-pointer"
                aria-expanded={showRouting}
              >
                <ChevronDown className={`w-3.5 h-3.5 transition-transform ${showRouting ? "rotate-180" : ""}`} />
                Модели для задач
                <span className="text-muted">— назначение для всех, важнее плашек</span>
              </button>
              {showRouting && (
                <div className="h-[60vh] border-t border-panel">
                  <AdminModelRoutingPage />
                </div>
              )}
            </div>
          )}
        </div>

        <div className="shrink-0 flex items-center justify-between gap-4 pt-3 border-t border-panel/50">
          <button
            onClick={onBack}
            className="px-5 py-2.5 bg-elevated border-2 border-panel hover:border-cyan-500/60 rounded-lg text-xs font-mono text-primary transition-colors flex items-center gap-1.5 cursor-pointer"
          >
            <ArrowLeft className="w-3.5 h-3.5" /> Назад
          </button>
          <div className="flex items-center gap-3 min-w-0">
            {analyzeHint && <span className="text-[11px] font-mono text-muted truncate">{analyzeHint}</span>}
            <button
              onClick={onAnalyze}
              disabled={!!analyzeHint}
              title={analyzeHint}
              className="px-5 py-2.5 bg-accent hover:opacity-80 disabled:opacity-40 disabled:cursor-not-allowed dark:text-white text-heading rounded-lg text-xs font-bold tracking-wider uppercase shadow-lg transition-all flex items-center gap-1.5 group cursor-pointer border border-accent/30 whitespace-nowrap"
            >
              Анализировать
              <ArrowRight className="w-4 h-4 transition-transform group-hover:translate-x-1" />
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
