import { useState, useRef } from "react";
import type { SectionTab, C4Tab, C4Diagram } from "../types";

export interface NavigationState {
  activeSection: SectionTab;
  setActiveSection: (v: SectionTab) => void;
  activeC4Tab: C4Tab;
  setActiveC4Tab: (v: C4Tab) => void;
  activeC4TabRef: React.RefObject<C4Tab>;
  dashboardTab: "schema" | "wbs" | "risks";
  setDashboardTab: (v: "schema" | "wbs" | "risks") => void;
  selectedNormId: string;
  setSelectedNormId: (v: string) => void;
  copiedRecipe: boolean;
  setCopiedRecipe: (v: boolean) => void;
  showHelp: boolean;
  setShowHelp: (v: boolean) => void;
  backendSvg: string;
  setBackendSvg: (v: string) => void;
  isRendering: boolean;
  setIsRendering: (v: boolean) => void;
  isSlidesOpen: boolean;
  setIsSlidesOpen: (v: boolean) => void;
  currentSlideIdx: number;
  setCurrentSlideIdx: (v: number) => void;
  generatingTabs: Set<C4Tab>;
  setGeneratingTabs: (v: Set<C4Tab>) => void;
  renderErrors: Partial<Record<C4Tab, string | null>>;
  setRenderErrors: (v: Partial<Record<C4Tab, string | null>>) => void;
  prevDiagrams: Partial<Record<C4Tab, C4Diagram>>;
  setPrevDiagrams: (v: Partial<Record<C4Tab, C4Diagram>>) => void;
  failedResults: React.RefObject<Partial<Record<C4Tab, C4Diagram>>>;
}

export function useNavigationState() {
  const [activeSection, setActiveSection] = useState<SectionTab>("architecture");
  const [activeC4Tab, setActiveC4Tab] = useState<C4Tab>("c2");
  const activeC4TabRef = useRef(activeC4Tab);
  activeC4TabRef.current = activeC4Tab;
  const [dashboardTab, setDashboardTab] = useState<"schema" | "wbs" | "risks">("schema");
  const [selectedNormId, setSelectedNormId] = useState<string>("SEC-OP-01");
  const [copiedRecipe, setCopiedRecipe] = useState(false);
  const [showHelp, setShowHelp] = useState(false);
  const [backendSvg, setBackendSvg] = useState<string>("");
  const [isRendering, setIsRendering] = useState(false);
  const [isSlidesOpen, setIsSlidesOpen] = useState(false);
  const [currentSlideIdx, setCurrentSlideIdx] = useState(0);
  const [generatingTabs, setGeneratingTabs] = useState<Set<C4Tab>>(new Set());
  const [renderErrors, setRenderErrors] = useState<Partial<Record<C4Tab, string | null>>>({});
  const [prevDiagrams, setPrevDiagrams] = useState<Partial<Record<C4Tab, C4Diagram>>>({});
  const failedResults = useRef<Partial<Record<C4Tab, C4Diagram>>>({});

  return {
    activeSection,
    setActiveSection,
    activeC4Tab,
    setActiveC4Tab,
    activeC4TabRef,
    dashboardTab,
    setDashboardTab,
    selectedNormId,
    setSelectedNormId,
    copiedRecipe,
    setCopiedRecipe,
    showHelp,
    setShowHelp,
    backendSvg,
    setBackendSvg,
    isRendering,
    setIsRendering,
    isSlidesOpen,
    setIsSlidesOpen,
    currentSlideIdx,
    setCurrentSlideIdx,
    generatingTabs,
    setGeneratingTabs,
    renderErrors,
    setRenderErrors,
    prevDiagrams,
    setPrevDiagrams,
    failedResults,
  };
}