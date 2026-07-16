import { createContext, useContext, type ReactNode } from "react";
import type { ParsedEdge } from "../utils/d2Parser";
import type { PositionedNode } from "../utils/layout";
import type { C4Tab, C4Diagram, Slide } from "../types";

export interface DiagramState {
  activeC4Tab: C4Tab;
  diagrams: Partial<Record<C4Tab, C4Diagram>>;
  d2Code: string;
  analysisSummary: string;
  presentationSlides: Slide[];
  backendSvg: string;
  generatingTabs: Set<string>;
  layoutNodes: PositionedNode[];
  nodesLookup: Record<string, PositionedNode>;
  parsedGraphEdges: ParsedEdge[];
  draggingNodeId: string | null;
  svgContainerRef: React.RefObject<SVGSVGElement | null>;
}

export interface DiagramActions {
  onSetActiveC4Tab: (tab: C4Tab) => void;
  onSetBackendSvg: (v: string) => void;
  onSetD2Code: (code: string) => void;
  onNodeMouseDown: (nodeId: string, e: React.MouseEvent<SVGGElement>, node: { x: number; y: number }) => void;
  onSVGMouseMove: (e: React.MouseEvent<SVGSVGElement>) => void;
  onSVGMouseUpOrLeave: () => void;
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
