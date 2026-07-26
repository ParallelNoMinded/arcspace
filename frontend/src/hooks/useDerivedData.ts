import { useMemo } from "react";
import { NormItem, C4Tab, C4Diagram } from "../types";

function extractNormIdsFromPlantUML(code: string): string[] {
  const ids = new Set<string>();
  const re = /(?:Container|Component|System|ContainerDb|ContainerQueue|Person|System_Ext)\(\w+,\s*"([^"]*)",\s*"([^"]*)"(?:\s*,\s*"([^"]*)")?\)/g;
  let m;
  while ((m = re.exec(code)) !== null) {
    const tech = m[3] || m[2];
    if (/^(SEC|RAG)-OP-\d+/.test(tech)) ids.add(tech);
  }
  return Array.from(ids);
}

export interface UseDerivedDataParams {
  activeC4Tab: C4Tab;
  diagrams: Partial<Record<C4Tab, C4Diagram>>;
  pumlCode: string;
  allNorms: NormItem[];
  matchedTasks: NormItem[];
  selectedNormId: string;
}

export interface UseDerivedDataResult {
  currentPumlCode: string;
  recognizedNorms: NormItem[];
  activeSelectedNorm: NormItem;
  totalTraditional: number;
  totalVibecoding: number;
  savingsPercent: number;
  speedMultiplier: string;
}

export function useDerivedData({
  activeC4Tab, diagrams, pumlCode, allNorms, matchedTasks, selectedNormId,
}: UseDerivedDataParams): UseDerivedDataResult {
  const currentPumlCode = useMemo(() => {
    if (activeC4Tab === "c1") return diagrams.c1?.pumlCode || pumlCode;
    if (activeC4Tab === "c2") return diagrams.c2?.pumlCode || pumlCode;
    const d = diagrams[activeC4Tab];
    if (!d) return "";
    if (activeC4Tab === "api" && d.openapiSpec) return d.openapiSpec;
    return d.pumlCode || "";
  }, [activeC4Tab, diagrams, pumlCode]);

  const recognizedNorms = useMemo(() => {
    if (matchedTasks.length > 0) return matchedTasks;
    const ids = extractNormIdsFromPlantUML(currentPumlCode);
    const uniqueIds = Array.from(new Set(ids));
    const matches = allNorms.filter(norm => uniqueIds.includes(norm.id));
    return matches.length === 0 ? allNorms.slice(0, 6) : matches;
  }, [matchedTasks, currentPumlCode, allNorms]);

  const activeSelectedNorm = useMemo(() => {
    const allPool = matchedTasks.length > 0 ? matchedTasks : allNorms;
    return allPool.find(n => n.id === selectedNormId) || allPool[0] || {
      id: "N/A", title: "Норматив не загружен", category: "", difficultyLevel: "",
      baseHours: 0, vibecodingHours: 0, dor: "", dod: "",
      risksBlockers: "", scaleDescription: "", supportHoursMonthly: 0, sheetName: "",
      recipe: ["Ожидание данных..."], bdd: "Scenario: Ожидание", dodItems: ["Ожидание данных..."],
      dorItems: ["Ожидание данных..."],
    } as NormItem;
  }, [matchedTasks, allNorms, selectedNormId]);

  const totalTraditional = useMemo(
    () => recognizedNorms.reduce((sum, n) => sum + n.baseHours, 0),
    [recognizedNorms],
  );

  const totalVibecoding = useMemo(
    () => recognizedNorms.reduce((sum, n) => sum + n.vibecodingHours, 0),
    [recognizedNorms],
  );

  const savingsPercent = totalTraditional > 0
    ? Math.round(((totalTraditional - totalVibecoding) / totalTraditional) * 100)
    : 0;

  const speedMultiplier = totalVibecoding > 0
    ? (totalTraditional / totalVibecoding).toFixed(1)
    : "0";

  return {
    currentPumlCode, recognizedNorms, activeSelectedNorm, totalTraditional, totalVibecoding,
    savingsPercent, speedMultiplier,
  };
}
