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

/**
 * Модель для генерации/перегенерации схем и WBS (окно выбора модели).
 * null — модель по умолчанию (назначения задач и провайдер по умолчанию).
 */
export type ModelChoice = { provider: string; model: string } | null;
