import { createContext, useContext, type ReactNode } from "react";
import type { NormItem, TechMapping, RiskItem, EpicItem, StoryItem, TaskItem } from "../types";

export interface NormsState {
  recognizedNorms: NormItem[];
  isDbLoading: boolean;
  selectedNormId: string;
  activeSelectedNorm: NormItem;
  totalTraditional: number;
  totalVibecoding: number;
  savingsPercent: number;
  speedMultiplier: string;
  risks: RiskItem[];
  unrecognizedTech: string[];
  epics: EpicItem[];
  stories: StoryItem[];
  tasks: TaskItem[];
}

export interface NormsActions {
  onSetSelectedNormId: (id: string) => void;
  onRegenerate: (mappings: TechMapping[]) => void;
  onRegenerateFeedback?: (feedback: string) => void;
  onRunBdd: () => void;
  onCopyRecipe: (recipe: string[]) => void;
}

const StateCtx = createContext<NormsState | null>(null);
const ActionsCtx = createContext<NormsActions | null>(null);

export function NormsProvider({ state, actions, children }: { state: NormsState; actions: NormsActions; children: ReactNode }) {
  return (
    <StateCtx.Provider value={state}>
      <ActionsCtx.Provider value={actions}>
        {children}
      </ActionsCtx.Provider>
    </StateCtx.Provider>
  );
}

export function useNormsState(): NormsState {
  const ctx = useContext(StateCtx);
  if (!ctx) throw new Error("useNormsState must be used within NormsProvider");
  return ctx;
}

export function useNormsActions(): NormsActions {
  const ctx = useContext(ActionsCtx);
  if (!ctx) throw new Error("useNormsActions must be used within NormsProvider");
  return ctx;
}
