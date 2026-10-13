import { createContext, useContext, type ReactNode } from "react";
import type { C4Tab, C4Diagram, Slide } from "../types";
import type { ModelChoice } from "../domain/modelPick";

export interface DiagramState {
  activeC4Tab: C4Tab;
  diagrams: Partial<Record<C4Tab, C4Diagram>>;
  pumlCode: string;
  analysisSummary: string;
  presentationSlides: Slide[];
  backendSvg: string;
  generatingTabs: Set<string>;
  isRendering: boolean;
  renderErrors: Partial<Record<C4Tab, string | null>>;
  canRollback: boolean;
  /** Production: фоновая job ещё досоздаёт схемы активного проекта. */
  productionPending?: boolean;
}

export interface DiagramActions {
  onSetActiveC4Tab: (tab: C4Tab) => void;
  onSetBackendSvg: (v: string) => void;
  onSetPumlCode: (code: string) => void;
  onSetDiagram: (tab: C4Tab, diagram?: C4Diagram) => void;
  onRegenerateTab?: (tab: C4Tab, feedback?: string, fresh?: boolean, choice?: ModelChoice, opts?: { container?: string; rebuildComponents?: boolean }) => Promise<void> | void;
  /** Догенерация недостающих схем (пакеты документов): по одной, выбранной моделью. */
  onGenerateTabs?: (tabs: C4Tab[], choice: ModelChoice) => Promise<void>;
  onRollbackTab?: (tab: C4Tab) => void;
}

const StateCtx = createContext<DiagramState | null>(null);
const ActionsCtx = createContext<DiagramActions | null>(null);

export function DiagramProvider({ state, actions, children }: { state: DiagramState; actions: DiagramActions; children: ReactNode }) {
  return (
    <StateCtx.Provider value={state}>
      <ActionsCtx.Provider value={actions}>
        {children}
      </ActionsCtx.Provider>
    </StateCtx.Provider>
  );
}

export function useDiagramState(): DiagramState {
  const ctx = useContext(StateCtx);
  if (!ctx) throw new Error("useDiagramState must be used within DiagramProvider");
  return ctx;
}

export function useDiagramActions(): DiagramActions {
  const ctx = useContext(ActionsCtx);
  if (!ctx) throw new Error("useDiagramActions must be used within DiagramProvider");
  return ctx;
}
