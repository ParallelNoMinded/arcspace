// Токены задачи Hermes (поле usage run): компактная подпись и подробности.

export interface HermesUsage {
  input_tokens?: number;
  output_tokens?: number;
  total_tokens?: number;
  cache_read_tokens?: number;
  cache_write_tokens?: number;
}

/** 1 234 → «1,2 тыс.», 1 234 567 → «1,2 млн». */
export function formatTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toLocaleString("ru-RU", { maximumFractionDigits: 1 })} млн`;
  if (n >= 1_000) return `${(n / 1_000).toLocaleString("ru-RU", { maximumFractionDigits: 1 })} тыс.`;
  return n.toLocaleString("ru-RU");
}

export function totalTokens(u?: HermesUsage | null): number {
  if (!u) return 0;
  return u.total_tokens || (u.input_tokens ?? 0) + (u.output_tokens ?? 0);
}

/** «1,2 млн токенов» или "" — если Hermes не сообщил расход. */
export function usageLabel(u?: HermesUsage | null): string {
  const total = totalTokens(u);
  return total > 0 ? `${formatTokens(total)} токенов` : "";
}

/** Подробности для подсказки: вход (из них кэш), выход. */
export function usageDetails(u?: HermesUsage | null): string {
  if (!u || totalTokens(u) === 0) return "";
  const parts = [`вход ${formatTokens(u.input_tokens ?? 0)}`];
  if (u.cache_read_tokens) parts[0] += ` (из кэша ${formatTokens(u.cache_read_tokens)})`;
  parts.push(`выход ${formatTokens(u.output_tokens ?? 0)}`);
  return `Токены Hermes: ${parts.join(", ")}`;
}
