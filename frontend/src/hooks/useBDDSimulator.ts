import { useState, useCallback } from "react";
import { NormItem } from "../types";
import { evaluateBDD } from "../services/api";

export const useBDDSimulator = () => {
  const [bddRunning, setBddRunning] = useState(false);
  const [bddLog, setBddLog] = useState<string[]>([]);

  const runBddSimulation = useCallback(async (norm: NormItem | undefined) => {
    if (!norm) return;
    setBddRunning(true);
    setBddLog([]);

    try {
      const resp = await evaluateBDD({
        normId: norm.id,
        bdd: norm.bdd || "",
        normTitle: norm.title,
      });
      setBddLog(resp.logs || []);
    } catch (err) {
      setBddLog([
        `[INIT] Подготовка к тестированию спецификации: ${norm.id}`,
        `[ERROR] BDD evaluation failed: ${err instanceof Error ? err.message : "unknown error"}`,
        `[RESULT] Норматив ${norm.id} не прошёл верификацию (Status: ERROR).`,
      ]);
    } finally {
      setBddRunning(false);
    }
  }, []);

  return { bddRunning, bddLog, runBddSimulation };
};
