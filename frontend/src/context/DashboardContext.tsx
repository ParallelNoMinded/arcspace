import { createContext, useContext, type ReactNode } from "react";
import type { PrdPatch, SectionTab } from "../types";
import type { PrdSource } from "../domain/prd";

export interface UIState {
  activeSection: SectionTab;
  dashboardTab: "schema" | "wbs" | "risks";
  projectId: string;
  /** Название открытого проекта. */
  projectName: string;
  requirementsInput: string;
  /** Источник PRD открытого проекта (файл, дата загрузки). */
  prdSource: PrdSource | null;
  /** Патч новой версии PRD от базового проекта (если проект — новая версия). */
  prdPatch?: PrdPatch | null;
  isProductView: boolean;
  showHelp: boolean;
  isRegenerating: boolean;
  isSlidesOpen: boolean;
  currentSlideIdx: number;
  copiedRecipe: boolean;
  hasWorkingProvider: boolean;
  activeProvider: string | null;
  activeModel: string | null;
  aiLoading: boolean;
  renderError: string | null;
  swaggerErrors: string | null;
}

export interface UIActions {
  onSetActiveSection: (tab: SectionTab) => void;
  /** «Назад» внутри рабочей области: предыдущий раздел, иначе предыдущая страница. */
  onSectionBack: () => void;
  onSetDashboardTab: (tab: "schema" | "wbs" | "risks") => void;
  onToggleTheme: () => void;
  onSetShowHelp: (v: boolean) => void;
  onSetIsSlidesOpen: (v: boolean) => void;
  onSetCurrentSlideIdx: (idx: number) => void;
  onGoToLanding: () => void;
  onGoToProjects: () => void;
  onSelectSlide: (idx: number) => void;
  onPrevSlide: () => void;
  onNextSlide: () => void;
  onOpenFriction: () => void;
  onSetSwaggerErrors: (e: string | null) => void;
  onSetSwaggerSpec: (yaml: string) => void;
  onSetActiveModel: (m: string | null) => void;
  /** Переименовать открытый проект. */
  onRenameProject: (title: string) => Promise<void>;
}

const StateCtx = createContext<UIState | null>(null);
const ActionsCtx = createContext<UIActions | null>(null);

export function UIProvider({ state, actions, children }: { state: UIState; actions: UIActions; children: ReactNode }) {
  return (
    <StateCtx.Provider value={state}>
      <ActionsCtx.Provider value={actions}>
        {children}
      </ActionsCtx.Provider>
    </StateCtx.Provider>
  );
}

export function useUIState(): UIState {
  const ctx = useContext(StateCtx);
  if (!ctx) throw new Error("useUIState must be used within UIProvider");
  return ctx;
}

export function useUIActions(): UIActions {
  const ctx = useContext(ActionsCtx);
  if (!ctx) throw new Error("useUIActions must be used within UIProvider");
  return ctx;
}
