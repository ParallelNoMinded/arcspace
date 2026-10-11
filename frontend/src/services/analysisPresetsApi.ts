// Пресеты моделей для запуска анализа (ADR-046):
// GET /api/analysis-presets (все роли), PUT /api/analysis-presets/{slot} (admin).

export type PresetSlot = "rnd" | "mvp" | "prod";

export interface AnalysisPreset {
  slot: PresetSlot;
  provider: string;
  model: string;
  updatedBy?: string;
  updatedAt?: string;
}

export const PRESET_SLOTS: { id: PresetSlot; title: string; description: string }[] = [
  { id: "rnd", title: "Для RnD / POC", description: "Быстрые эксперименты и проверка гипотез" },
  { id: "mvp", title: "Для MVP", description: "Рабочий минимум для демо" },
  { id: "prod", title: "Для Production", description: "Качественная итоговая генерация" },
];

const BASE = "/api/analysis-presets";

async function json<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error((body as { error?: string }).error || `HTTP ${res.status}`);
  }
  return res.json() as Promise<T>;
}

export function fetchAnalysisPresets(): Promise<AnalysisPreset[]> {
  return fetch(BASE)
    .then((r) => json<{ presets: AnalysisPreset[] }>(r))
    .then((d) => d.presets ?? []);
}

export function saveAnalysisPreset(slot: PresetSlot, provider: string, model: string): Promise<AnalysisPreset> {
  return fetch(`${BASE}/${slot}`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ provider, model }),
  }).then((r) => json<AnalysisPreset>(r));
}

export function deleteAnalysisPreset(slot: PresetSlot): Promise<void> {
  return fetch(`${BASE}/${slot}`, { method: "DELETE" }).then((r) => (r.ok ? undefined : json<void>(r)));
}
