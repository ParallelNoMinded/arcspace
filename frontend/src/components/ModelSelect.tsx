import { useEffect, useState } from "react";
import { fetchFCCProviders, fetchMyVaultKeys, fetchVaultShared } from "../services/api";
import { PRESET_SLOTS, fetchAnalysisPresets } from "../services/analysisPresetsApi";
import type { ModelChoice } from "../domain/modelPick";

// Выбор модели для генерации/перегенерации схем и WBS: плашки (RnD/MVP/Prod),
// свои модели (личные ключи) и общие модели других пользователей.

export interface ModelOption {
  group: "preset" | "own" | "shared";
  label: string;
  choice: { provider: string; model: string };
}

const GROUP_TITLE: Record<ModelOption["group"], string> = {
  preset: "Плашки",
  own: "Мои модели",
  shared: "Общие модели",
};

const encode = (c: ModelChoice) => (c ? `${c.provider}\u0000${c.model}` : "");

/** Варианты моделей текущего пользователя (ошибки источников — пустые группы). */
export function useModelOptions(): { options: ModelOption[]; loading: boolean } {
  const [options, setOptions] = useState<ModelOption[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    Promise.all([
      fetchAnalysisPresets().catch(() => []),
      fetchMyVaultKeys().catch(() => []),
      fetchVaultShared().catch(() => []),
      fetchFCCProviders().catch(() => []),
    ]).then(([presets, mine, shared, providers]) => {
      if (cancelled) return;
      // Пустая модель записи — модель карточки провайдера.
      const modelOf = (provider: string, model?: string) =>
        model?.trim() ||
        providers.find((p) => p.name.toLowerCase() === provider.toLowerCase())?.effectiveModel ||
        providers.find((p) => p.name.toLowerCase() === provider.toLowerCase())?.model ||
        "";
      const out: ModelOption[] = [];
      for (const slot of PRESET_SLOTS) {
        const p = presets.find((x) => x.slot === slot.id);
        if (!p) continue;
        const model = modelOf(p.provider, p.model);
        out.push({ group: "preset", label: `${slot.title} — ${p.provider} · ${model}`, choice: { provider: p.provider, model } });
      }
      for (const k of mine) {
        const model = modelOf(k.provider, k.model);
        out.push({ group: "own", label: `${k.provider} · ${model}`, choice: { provider: k.provider, model } });
      }
      for (const k of shared) {
        const model = modelOf(k.provider, k.model);
        if (out.some((o) => o.choice.provider === k.provider && o.choice.model === model)) continue;
        out.push({ group: "shared", label: `${k.provider} · ${model}${k.owner ? ` (${k.owner})` : ""}`, choice: { provider: k.provider, model } });
      }
      setOptions(out.filter((o) => o.choice.model));
      setLoading(false);
    });
    return () => { cancelled = true; };
  }, []);

  return { options, loading };
}

interface ModelSelectProps {
  value: ModelChoice;
  onChange: (choice: ModelChoice) => void;
  disabled?: boolean;
}

export function ModelSelect({ value, onChange, disabled }: ModelSelectProps) {
  const { options, loading } = useModelOptions();
  const groups = (["preset", "own", "shared"] as const).filter((g) => options.some((o) => o.group === g));
  return (
    <select
      value={encode(value)}
      disabled={disabled || loading}
      onChange={(e) => {
        const opt = options.find((o) => encode(o.choice) === e.target.value);
        onChange(opt ? opt.choice : null);
      }}
      aria-label="Модель"
      className="w-full bg-input border border-panel rounded px-3 py-2 text-xs font-mono text-primary focus:outline-none focus:border-cyan-700"
    >
      <option value="">{loading ? "загрузка моделей…" : "По умолчанию (модели для задач / провайдер по умолчанию)"}</option>
      {groups.map((g) => (
        <optgroup key={g} label={GROUP_TITLE[g]}>
          {options.filter((o) => o.group === g).map((o) => (
            <option key={`${g}:${encode(o.choice)}`} value={encode(o.choice)}>
              {o.label}
            </option>
          ))}
        </optgroup>
      ))}
    </select>
  );
}
