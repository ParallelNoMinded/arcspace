import type { FrictionConfig } from "../types";

export const FRICTION_CATEGORIES = ["Backend", "Frontend", "DevOps", "Data", "Security", "Integration"] as const;

export type FrictionCategory = (typeof FRICTION_CATEGORIES)[number];

export const DEFAULT_FRICTION_CATEGORY: FrictionCategory = "Backend";

export function icorpForCategory(config: FrictionConfig, category: string): number {
  let sum = 0;
  for (const d of config.domains) {
    let domainSum = 0;
    for (const p of d.params) {
      if (p.selectedIdx >= 0 && p.selectedIdx < p.options.length) {
        domainSum += p.options[p.selectedIdx].value;
      }
    }
    const relevance = d.relevance[category] ?? 1;
    sum += domainSum * relevance;
  }
  return Math.round((1 + sum) * 100) / 100;
}
