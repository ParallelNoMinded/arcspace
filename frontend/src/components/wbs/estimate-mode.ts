import { createContext, useContext } from "react";
import type { EstimateMode } from "@/domain/wbs/estimate";

// Выбранная оценка WBS («Полная» / «AI», ADR-027) — личное предпочтение, общее
// для всех проектов, как и вид Дерево/Таблица.
export const WBS_ESTIMATE_MODE_KEY = "wbs-estimate-mode";

export function readEstimateMode(): EstimateMode {
  try {
    return window.localStorage.getItem(WBS_ESTIMATE_MODE_KEY) === "ai" ? "ai" : "full";
  } catch {
    return "full"; // private mode
  }
}

export function writeEstimateMode(mode: EstimateMode) {
  try { window.localStorage.setItem(WBS_ESTIMATE_MODE_KEY, mode); } catch { /* private mode */ }
}

export const EstimateModeContext = createContext<EstimateMode>("full");

export function useEstimateMode(): EstimateMode {
  return useContext(EstimateModeContext);
}

export const ESTIMATE_MODE_LABEL: Record<EstimateMode, string> = { full: "Полная", ai: "AI" };
