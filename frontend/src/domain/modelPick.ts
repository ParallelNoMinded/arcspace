import type { PresetSlot } from "../services/analysisPresetsApi";

/**
 * Выбранная для анализа модель — общая для окон «Подбор модели» и «Мои модели».
 * slot — выбрана плашка (RnD/MVP/Prod), null — карточка из «Моих моделей».
 * model пусто — модель карточки провайдера на момент запуска.
 */
export interface ModelPick {
  provider: string;
  model: string;
  slot: PresetSlot | null;
}
