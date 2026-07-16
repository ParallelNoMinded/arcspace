import { useMemo } from "react";
import { ParsedNode, ParsedEdge, customParseD2, flattenTree } from "../utils/d2Parser";
import { getLayoutCoordList } from "../utils/layout";
import { NormItem, C4Tab, C4Diagram } from "../types";

export interface UseDerivedDataParams {
  activeC4Tab: C4Tab;
  diagrams: Partial<Record<C4Tab, C4Diagram>>;
  d2Code: string;
  nodePositions: Record<string, { x: number; y: number }>;
  allNorms: NormItem[];
  matchedTasks: NormItem[];
  selectedNormId: string;
}

export interface UseDerivedDataResult {
  currentD2Code: string;
  parsedGraph: { nodes: ParsedNode[]; edges: ParsedEdge[] };
  layoutNodes: (ParsedNode & { x: number; y: number })[];
  nodesLookup: Record<string, ParsedNode & { x: number; y: number }>;
  recognizedNorms: NormItem[];
  activeSelectedNorm: NormItem;
  totalTraditional: number;
  totalVibecoding: number;
  savingsPercent: number;
  speedMultiplier: string;
}

export function useDerivedData({
  activeC4Tab, diagrams, d2Code, nodePositions, allNorms, matchedTasks, selectedNormId,
}: UseDerivedDataParams): UseDerivedDataResult {
  const currentD2Code = useMemo(() => {
    if (activeC4Tab === "c1" && diagrams.c1) return diagrams.c1.d2Code;
    if (activeC4Tab === "c2" && diagrams.c2) return diagrams.c2.d2Code;
    return diagrams[activeC4Tab]?.d2Code || d2Code;
  }, [activeC4Tab, diagrams, d2Code]);

  const parsedGraph = useMemo(() => customParseD2(currentD2Code), [currentD2Code]);

  const layoutNodes = useMemo(
    () => getLayoutCoordList(flattenTree(parsedGraph.nodes), parsedGraph.edges, nodePositions),
    [parsedGraph, nodePositions],
  );

  const nodesLookup = useMemo(() => {
    return layoutNodes.reduce((acc, n) => {
      acc[n.id] = n;
      return acc;
    }, {} as Record<string, ParsedNode & { x: number; y: number }>);
  }, [layoutNodes]);

  const recognizedNorms = useMemo(() => {
    if (matchedTasks.length > 0) return matchedTasks;
    const ids = layoutNodes
      .map(n => n.technology)
      .filter((tech): tech is string => !!tech && typeof tech === "string" && tech !== "RISK" && tech !== "risk");
    const uniqueIds = Array.from(new Set(ids));
    const matches = allNorms.filter(norm => uniqueIds.includes(norm.id));
    return matches.length === 0 ? allNorms.slice(0, 6) : matches;
  }, [matchedTasks, layoutNodes, allNorms]);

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
    currentD2Code, parsedGraph, layoutNodes, nodesLookup,
    recognizedNorms, activeSelectedNorm, totalTraditional, totalVibecoding,
    savingsPercent, speedMultiplier,
  };
}
