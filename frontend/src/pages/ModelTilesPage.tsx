import { useState, useEffect } from "react";
import { FlaskConical, Package, Rocket, UserCog, ArrowLeft, ArrowRight } from "lucide-react";
import { useAuth } from "../hooks/useAuth";
import {
  PRESET_SLOTS,
  fetchAnalysisPresets,
  type AnalysisPreset,
  type PresetSlot,
} from "../services/analysisPresetsApi";
import { fetchFCCProviders, type ProviderInfo } from "../services/api";
import type { ModelPick } from "../domain/modelPick";
import { PickMark } from "../components/PickMark";
import { OrbitBackdrop } from "../components/OrbitBackdrop";

// «Подбор модели» (ADR-046): плашки RnD/MVP/Prod — карточки «Моих моделей»,
// назначенные на слот (назначает админ на карточке). Клик выбирает плашку
// (галочка), запуск — кнопкой «Анализировать».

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

  useEffect(() => {
    fetchAnalysisPresets()
      .then((list) => {
        setPresets(list);
        setError(null);
      })
      .catch((e) => setError(e instanceof Error ? e.message : String(e)))
      .finally(() => setLoading(false));
    // Карточки — для подписи модели плашки; без прав список просто пуст.
    fetchFCCProviders().then(setProviders).catch(() => setProviders([]));
  }, []);

  const presetOf = (slot: PresetSlot) => presets.find((p) => p.slot === slot);
  // Модель плашки — модель карточки (синхронно с «Моими моделями»); старая
  // модель пресета — только если карточка недоступна (нет прав на список).
  const cardModel = (provider: string) => {
    const card = findProvider(providers, provider);
    return card?.effectiveModel || card?.model || "";
  };
  const customPick = pick && !pick.slot ? pick : null;

  const analyzeHint = !pick
    ? "Выберите плашку или модель"
    : !canAnalyze
      ? "Сначала загрузите PRD на стартовой странице"
      : undefined;

  return (
    <div className="h-dvh flex flex-col items-center justify-center px-6 py-6 relative overflow-hidden">
      <OrbitBackdrop />
      <div className="w-full max-w-4xl z-10 flex flex-col gap-4 min-h-0 animate-fade-in pt-[6vh]" style={{ maxHeight: "92vh" }}>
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

        <div className="flex-1 min-h-0 overflow-y-auto">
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
                const isPicked = pick?.slot === slot.id;
                const hasCard = !!cur && !!findProvider(providers, cur.provider);
                const model = cur ? (hasCard ? cardModel(cur.provider) : cur.model) : "";
                return (
                  <div
                    key={slot.id}
                    onClick={() => {
                      if (cur) onPick({ provider: cur.provider, model: hasCard ? "" : cur.model, slot: slot.id });
                    }}
                    className={`relative p-5 rounded-xl border-2 backdrop-blur-[2px] transition-all duration-200 ${
                      isPicked
                        ? "border-cyan-400 bg-cyan-950/25 shadow-[0_0_20px_rgba(6,182,212,0.15)] cursor-pointer"
                        : cur
                          ? "border-panel bg-card/30 hover:border-cyan-400/60 cursor-pointer"
                          : "border-panel bg-card/30"
                    }`}
                  >
                    <div className="flex items-center gap-2 mb-1">
                      <Icon className="w-4 h-4 text-cyan-400 shrink-0" />
                      <span className="text-sm font-mono font-semibold text-primary">{slot.title}</span>
                      <span className="ml-auto" />
                      {isPicked && <PickMark />}
                    </div>
                    <div className="text-[11px] font-mono text-muted mb-3">{slot.description}</div>
                    <div className="text-[12.5px] font-mono text-primary break-all">
                      {cur ? (
                        <>
                          {cur.provider} · <span className="text-cyan-300">{model || "модель не задана"}</span>
                        </>
                      ) : (
                        <span className="text-amber-300/80">Модель не назначена</span>
                      )}
                    </div>
                    {isAdmin ? (
                      <button
                        onClick={(e) => { e.stopPropagation(); onMyModels(); }}
                        className="mt-2 text-[11px] font-mono text-secondary hover:text-cyan-300 underline underline-offset-2 cursor-pointer"
                        title="Плашка назначается на карточке модели в «Моих моделях»"
                      >
                        {cur ? "Изменить в «Моих моделях»" : "Назначить в «Моих моделях»"}
                      </button>
                    ) : (
                      !cur && <div className="mt-1 text-[11px] font-mono text-muted">Попросите администратора назначить модель</div>
                    )}
                  </div>
                );
              })}

              <div
                onClick={onMyModels}
                className={`relative p-5 rounded-xl border-2 border-dashed backdrop-blur-[2px] transition-all cursor-pointer ${
                  customPick
                    ? "border-cyan-400 bg-cyan-950/20"
                    : "border-panel bg-card/20 hover:border-cyan-500/40 hover:bg-cyan-950/10"
                }`}
              >
                <div className="flex items-center gap-2 mb-1">
                  <UserCog className="w-4 h-4 text-secondary shrink-0" />
                  <span className="text-sm font-mono font-semibold text-primary">Мои модели</span>
                  <span className="ml-auto" />
                  {customPick && <PickMark />}
                </div>
                <div className="text-[11px] font-mono text-muted">
                  {customPick ? (
                    <span className="text-cyan-300 break-all">
                      {customPick.provider} · {customPick.model || cardModel(customPick.provider) || "модель карточки"}
                    </span>
                  ) : (
                    "Провайдеры, ключи и модели — выбрать свою"
                  )}
                </div>
              </div>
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
            {analyzeHint && <span className="hidden sm:inline text-[11px] font-mono text-muted truncate">{analyzeHint}</span>}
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
