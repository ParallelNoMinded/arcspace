import { useCallback, useRef } from "react";
import type { C4Diagram } from "../types";
import type { PresetSlot } from "../services/analysisPresetsApi";
import { streamAnalyze as apiStreamAnalyze } from "../services/api";

export interface AnalysisTriggerDeps {
  projectName: string;
  architectName: string;
  prdFileName: string | null;
  prdSirinSource: any;
  prdBaseProjectId: string | null;
  setRequireProjectFields: (v: boolean) => void;
  setLoadingError: (v: string | null) => void;
  setProductionJob: (v: { jobId: string; projectId: string } | null) => void;
  setAnalysisActive: (v: boolean) => void;
  setDiagram: (tab: any, diagram?: C4Diagram) => void;
  setState: (updater: (prev: any) => any) => void;
  setActiveThoughtIdx: (v: number | ((old: number) => number)) => void;
  setThoughtProgress: (v: number | ((old: number) => number)) => void;
  navigate: (path: string) => void;
  thoughts: string[];
}

export function useAnalysisTrigger(deps: AnalysisTriggerDeps) {
  const analysisJobIdRef = useRef<string | null>(null);
  const analysisCancelledRef = useRef(false);
  const analysisTimerRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const analysisTempIdRef = useRef<string | null>(null);

  const triggerAnalysis = useCallback(async (inputText: string, provider?: string, model?: string, slot: PresetSlot | null = null) => {
    const production = slot === "prod";
    if (!deps.projectName.trim() || !deps.architectName.trim()) {
      deps.setRequireProjectFields(true);
      deps.navigate("/");
      return;
    }
    const prompt = inputText.trim() || "Быстрый умный бот с JWT авторизацией и вектором pgvector";
    deps.setLoadingError(null);
    deps.setProductionJob(null);
    deps.setAnalysisActive(true);
    analysisCancelledRef.current = false;
    analysisJobIdRef.current = null;
    analysisTempIdRef.current = null;
    deps.navigate("/analyzing");
    deps.setActiveThoughtIdx(0);
    deps.setThoughtProgress(10);

    const progressInterval = setInterval(() => {
      deps.setThoughtProgress((old) => {
        if (old >= 100) {
          deps.setActiveThoughtIdx((idx) => {
            if (idx < deps.thoughts.length - 1) {
              deps.setThoughtProgress(10);
              return idx + 1;
            }
            clearInterval(progressInterval);
            return idx;
          });
          return 100;
        }
        return old + 12;
      });
    }, 180);
    analysisTimerRef.current = progressInterval;

    try {
      let productionJobId: string | null = null;
      for await (const msg of apiStreamAnalyze(prompt, provider, { projectName: deps.projectName, architectName: deps.architectName, prdFileName: deps.prdFileName ?? undefined, prdSource: deps.prdSirinSource ?? undefined, model, baseProjectId: deps.prdBaseProjectId ?? undefined, production, preset: slot })) {
        switch (msg.event) {
          case "c1": {
            const d = msg.data as C4Diagram | null;
            if (d?.pumlCode) deps.setDiagram("c1", d);
            break;
          }
          case "c2": {
            const d = msg.data as C4Diagram | null;
            if (d?.pumlCode) deps.setDiagram("c2", d);
            break;
          }
          case "thought": {
            const d = msg.data as { text?: string; activeThought?: number };
            if (d?.text) {
              deps.setState(prev => ({ ...prev, thoughts: [...(prev.thoughts || []), d.text!] }));
              if (typeof d.activeThought === "number") {
                deps.setActiveThoughtIdx(d.activeThought);
              }
            }
            break;
          }
          case "production": {
            const d = msg.data as { jobId?: string };
            if (d?.jobId) productionJobId = d.jobId;
            break;
          }
        }
      }
      if (productionJobId) {
        deps.setProductionJob({ jobId: productionJobId, projectId: "" });
      }
    } catch (err) {
      if (!analysisCancelledRef.current) {
        deps.setLoadingError(err instanceof Error ? err.message : "Ошибка анализа");
      }
    } finally {
      deps.setAnalysisActive(false);
      if (analysisTimerRef.current) {
        clearInterval(analysisTimerRef.current);
        analysisTimerRef.current = null;
      }
    }
  }, [deps]);

  return {
    triggerAnalysis,
    analysisJobIdRef,
    analysisCancelledRef,
    analysisTimerRef,
    analysisTempIdRef,
  };
}