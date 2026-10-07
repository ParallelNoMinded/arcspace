// Ручная привязка работы без норматива к нормативу из каталога (вкладка «Риски»).
// Правила те же, что у бэкенда при генерации (backend/internal/api/wbs_estimates.go):
//   полная = baseHours × k, AI = vibecodingHours × k (нет vibecodingHours — baseHours × 0.125);
//   k — один из коэффициентов норматива (или 1), без коэффициентов — 0.25…4 с шагом 0.05.

import type { NormItem } from "../../types";
import type { TaskEstimateDetails } from "./types";

export const VIBECODING_COEFFICIENT = 0.125;
export const MIN_FREE_SCALE = 0.25;
export const MAX_FREE_SCALE = 4;

type NormForLink = Pick<NormItem, "id" | "title" | "category" | "baseHours" | "vibecodingHours" | "scalingCoefficients" | "scaleDescription">;

export function roundHours(h: number): number {
  return Math.round(h * 10) / 10;
}

/** Допустимые коэффициенты норматива: 1 и его собственные (по возрастанию, без дублей). */
export function allowedScales(norm: Pick<NormForLink, "scalingCoefficients">): number[] | null {
  const own = (norm.scalingCoefficients ?? []).map((c) => c.multiplier).filter((m) => m > 0);
  if (own.length === 0) return null;
  return Array.from(new Set([1, ...own])).sort((a, b) => a - b);
}

/** Применяемый коэффициент — как snapNormScale на бэкенде. */
export function snapNormScale(requested: number, norm: Pick<NormForLink, "scalingCoefficients">): number {
  const r = Number.isFinite(requested) && requested > 0 ? requested : 1;
  const allowed = allowedScales(norm);
  if (allowed) {
    let best = 1;
    let bestDiff = Math.abs(r - 1);
    for (const m of allowed) {
      const d = Math.abs(r - m);
      if (d < bestDiff) { best = m; bestDiff = d; }
    }
    return best;
  }
  const clamped = Math.min(Math.max(r, MIN_FREE_SCALE), MAX_FREE_SCALE);
  return Math.round(clamped * 20) / 20;
}

/** Часы задачи по нормативу и коэффициенту. */
export function normHours(norm: Pick<NormForLink, "baseHours" | "vibecodingHours">, k: number): { full: number; ai: number } {
  const vibe = norm.vibecodingHours > 0 ? norm.vibecodingHours : norm.baseHours * VIBECODING_COEFFICIENT;
  return { full: roundHours(norm.baseHours * k), ai: roundHours(vibe * k) };
}

/**
 * Приводит декомпозицию к новым часам (как fitBreakdown на бэкенде): пропорционально,
 * шаг 0.5 ч, не меньше 0.5, остаток — на самую крупную работу. Возвращает копию.
 */
export function fitBreakdown(details: TaskEstimateDetails | null | undefined, total: number): TaskEstimateDetails | null {
  if (!details) return null;
  const items = details.breakdown ?? [];
  const sum = items.reduce((a, it) => a + it.hours, 0);
  if (items.length === 0 || total <= 0 || sum <= 0 || Math.abs(sum - total) < 0.05) return { ...details };
  const k = total / sum;
  const next = items.map((it) => ({ ...it, hours: Math.max(0.5, Math.round(it.hours * k * 2) / 2) }));
  const acc = next.reduce((a, it) => a + it.hours, 0);
  let biggest = 0;
  next.forEach((it, i) => { if (it.hours > next[biggest].hours) biggest = i; });
  const rest = roundHours(next[biggest].hours + total - acc);
  if (rest > 0) next[biggest] = { ...next[biggest], hours: rest };
  return { ...details, breakdown: next, breakdownAdjusted: true };
}

// ─── Подбор похожих нормативов ───────────────────────────────────────────────

const STOP = new Set([
  "для", "или", "что", "как", "при", "без", "под", "над", "это", "его", "она", "они", "все", "всех",
  "the", "and", "for", "with", "from", "into", "api", "задача", "задачи", "реализовать", "разработать",
  "сделать", "настроить", "добавить", "работа", "работы",
]);

/** Грубая основа слова: нижний регистр, ё→е, первые 5 букв (для русских окончаний). */
function stems(text: string): string[] {
  return (text.toLowerCase().replace(/ё/g, "е").match(/[a-zа-я0-9]{3,}/g) ?? [])
    .filter((w) => !STOP.has(w))
    .map((w) => (w.length > 5 ? w.slice(0, 5) : w));
}

export interface NormSuggestion<N extends NormForLink = NormForLink> {
  norm: N;
  score: number;
}

/**
 * Похожие нормативы для задачи: совпадение основ слов из названия/описания задачи
 * и её истории с названием (вес 2), категорией и описанием масштаба (вес 1).
 */
export function suggestNorms<N extends NormForLink>(text: string, norms: N[], limit = 5): NormSuggestion<N>[] {
  const want = new Set(stems(text));
  if (want.size === 0) return [];
  const scored: NormSuggestion<N>[] = [];
  for (const norm of norms) {
    const title = new Set(stems(norm.title));
    const extra = new Set(stems(`${norm.category} ${norm.scaleDescription ?? ""}`));
    let score = 0;
    for (const s of want) {
      if (title.has(s)) score += 2;
      else if (extra.has(s)) score += 1;
    }
    if (score > 0) scored.push({ norm, score });
  }
  return scored.sort((a, b) => b.score - a.score || a.norm.id.localeCompare(b.norm.id)).slice(0, limit);
}

/** Поиск по каталогу: id, название, категория (без учёта регистра). */
export function searchNorms<N extends NormForLink>(query: string, norms: N[], limit = 50): N[] {
  const q = query.trim().toLowerCase().replace(/ё/g, "е");
  if (!q) return norms.slice(0, limit);
  return norms
    .filter((n) => `${n.id} ${n.title} ${n.category}`.toLowerCase().replace(/ё/g, "е").includes(q))
    .slice(0, limit);
}
