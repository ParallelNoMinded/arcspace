import { useState, useCallback, useEffect, useRef } from "react";
import { BrowserRouter } from "react-router-dom";

import { LandingPage } from "./pages/LandingPage";
import { AnalyzingPage } from "./pages/AnalyzingPage";
import { DashboardPage } from "./pages/DashboardPage";
import { AgentPage } from "./pages/AgentPage";
import { useAIStatus } from "./hooks/useAIStatus";
import { useNorms } from "./hooks/useNorms";
import { useBDDSimulator } from "./hooks/useBDDSimulator";
import { useDragDrop } from "./hooks/useDragDrop";
import { useAnalyze } from "./hooks/useAnalyze";
import { useDerivedData } from "./hooks/useDerivedData";
import { useTheme } from "./context/ThemeContext";
import { UIProvider } from "./context/DashboardContext";
import { DiagramProvider } from "./context/DiagramContext";
import { NormsProvider } from "./context/NormsContext";
import { TechMapping, SectionTab, C4Tab } from "./types";
import { analyze as apiAnalyze, reAnalyze as apiReAnalyze, fetchDiagram } from "./services/api";

export default function App() {
  const [transitionState, setTransitionState] = useState<"landing" | "analyzing" | "dashboard">("landing");
  const [requirementsInput, setRequirementsInput] = useState("");

  const { allNorms, isDbLoading } = useNorms();

  const {
    safe: { d2Code, presentationSlides, analysisSummary, thoughts, risks, unrecognizedTech, matchedTasks, bddScenario, epics, stories, tasks, loadingError },
    diagrams,
    setState, updateFromAnalysis, renderD2, extractNormId,
    setLoadingError, setD2Code, setDiagram,
  } = useAnalyze();
  const [isRegenerating, setIsRegenerating] = useState(false);

  const [activeThoughtIdx, setActiveThoughtIdx] = useState(0);
  const [thoughtProgress, setThoughtProgress] = useState(0);

  const { loading: aiLoading, activeProvider } = useAIStatus();

  // Navigation state
  const [activeSection, setActiveSection] = useState<SectionTab>("architecture");
  const [activeC4Tab, setActiveC4Tab] = useState<C4Tab>("c2");
  const [dashboardTab, setDashboardTab] = useState<"schema" | "wbs" | "bdd" | "risks">("schema");
  const { isProductView, toggleTheme } = useTheme();
  const [selectedNormId, setSelectedNormId] = useState<string>("SEC-OP-01");
  const { bddRunning, bddLog, runBddSimulation } = useBDDSimulator();
  const [copiedRecipe, setCopiedRecipe] = useState(false);
  const [showHelp, setShowHelp] = useState(false);
  const [backendSvg, setBackendSvg] = useState<string>("");

  const [isSlidesOpen, setIsSlidesOpen] = useState(false);
  const [currentSlideIdx, setCurrentSlideIdx] = useState(0);
  const [generatingTabs, setGeneratingTabs] = useState<Set<C4Tab>>(new Set());

  const {
    nodePositions, setNodePositions, draggingNodeId, svgContainerRef,
    handleNodeMouseDown: dragHandleNodeMouseDown,
    handleSVGMouseMove, handleSVGMouseUpOrLeave,
  } = useDragDrop();

  const derived = useDerivedData({
    activeC4Tab, diagrams, d2Code, nodePositions,
    allNorms, matchedTasks, selectedNormId,
  });
  const { currentD2Code, parsedGraph, layoutNodes, nodesLookup,
    recognizedNorms, activeSelectedNorm, totalTraditional,
    totalVibecoding, savingsPercent, speedMultiplier,
  } = derived;

  // Debounced auto-backend render on D2 code changes
  const cancelRef = useRef(false);
  useEffect(() => {
    if (!currentD2Code) return;
    cancelRef.current = false;
    const timer = setTimeout(async () => {
      const svg = await renderD2(currentD2Code);
      if (!cancelRef.current) {
        setBackendSvg(svg);
      }
    }, 500);
    return () => {
      cancelRef.current = true;
      clearTimeout(timer);
    };
  }, [currentD2Code, renderD2, setBackendSvg]);

  const triggerAnalysis = useCallback(async (inputText: string) => {
    const prompt = inputText.trim() || "Быстрый умный бот с JWT авторизацией и вектором pgvector";
    setLoadingError(null);
    setTransitionState("analyzing");
    setActiveThoughtIdx(0);
    setThoughtProgress(10);

    const progressInterval = setInterval(() => {
      setThoughtProgress((old) => {
        if (old >= 100) {
          setActiveThoughtIdx((idx) => {
            if (idx < thoughts.length - 1) {
              setThoughtProgress(10);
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

    try {
      const resData = await apiAnalyze(prompt);
      if (!resData) {
        setLoadingError("Пустой ответ от сервера");
        clearInterval(progressInterval);
        return;
      }
      setState(prev => updateFromAnalysis(resData, prev ?? { d2Code: "" }));

      // Store C4 diagrams
      if (resData.c1Context) setDiagram("c1", resData.c1Context);
      if (resData.c2Containers) setDiagram("c2", resData.c2Containers);

      const svg = resData.d2Code ? await renderD2(resData.d2Code) : "";
      setBackendSvg(svg);
      setNodePositions({});
      setSelectedNormId(extractNormId(resData.d2Code || ""));
      setActiveSection("architecture");
      setActiveC4Tab("c2");

      setTimeout(() => {
        clearInterval(progressInterval);
        setTransitionState("dashboard");
      }, 1200);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      console.error("[triggerAnalysis]", msg);
      setLoadingError(msg);
      clearInterval(progressInterval);
    }
  }, [thoughts, updateFromAnalysis, renderD2, extractNormId, setState, setLoadingError, setNodePositions, setDiagram]);

  const handleRegenerateWithFeedback = useCallback(async (feedback: string) => {
    setIsRegenerating(true);
    try {
      const augmentedReq = feedback
        ? `${requirementsInput}\n\nФидбек пользователя для исправления схемы:\n${feedback}`
        : requirementsInput;
      const resData = await apiReAnalyze(augmentedReq, []);
      if (!resData) {
        setLoadingError("Пустой ответ от сервера");
        setIsRegenerating(false);
        return;
      }
      setState(prev => updateFromAnalysis(resData, prev ?? { d2Code: "" }));
      if (resData.c1Context) setDiagram("c1", resData.c1Context);
      if (resData.c2Containers) setDiagram("c2", resData.c2Containers);
      const svg = resData.d2Code ? await renderD2(resData.d2Code) : "";
      setBackendSvg(svg);
      setNodePositions({});
      setSelectedNormId(extractNormId(resData.d2Code || ""));
      setActiveC4Tab("c2");
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      console.error("[handleRegenerateWithFeedback]", msg);
      setLoadingError(msg);
    } finally {
      setIsRegenerating(false);
    }
  }, [requirementsInput, updateFromAnalysis, renderD2, extractNormId, setState, setLoadingError, setNodePositions, setDiagram, setBackendSvg, setSelectedNormId, setActiveC4Tab]);

  const handleRegenerate = useCallback(async (techMappings: TechMapping[]) => {
    setIsRegenerating(true);
    try {
      const resData = await apiReAnalyze(requirementsInput, techMappings);
      if (!resData) {
        setLoadingError("Пустой ответ от сервера");
        setIsRegenerating(false);
        return;
      }
      setState(prev => updateFromAnalysis(resData, prev ?? { d2Code: "" }));

      if (resData.c1Context) setDiagram("c1", resData.c1Context);
      if (resData.c2Containers) setDiagram("c2", resData.c2Containers);

      const svg = resData.d2Code ? await renderD2(resData.d2Code) : "";
      setBackendSvg(svg);
      setNodePositions({});
      setSelectedNormId(extractNormId(resData.d2Code || ""));
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      console.error("[handleRegenerate]", msg);
      setLoadingError(msg);
    } finally {
      setIsRegenerating(false);
    }
  }, [requirementsInput, updateFromAnalysis, renderD2, extractNormId, setState, setLoadingError, setNodePositions, setDiagram]);

  const handleC4TabChange = useCallback(async (tab: C4Tab) => {
    setActiveC4Tab(tab);

    // If it's C3+ and not yet loaded, generate on-demand
    const c4OnDemand: C4Tab[] = ["c3", "deploy", "sequence", "er", "api"];
    if (c4OnDemand.includes(tab) && !diagrams[tab]) {
      setGeneratingTabs(prev => new Set(prev).add(tab));
      try {
        const context = diagrams.c2?.d2Code || diagrams.c1?.d2Code || "";
        const result = await fetchDiagram(tab, requirementsInput, context);
        setDiagram(tab, result);
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : String(err);
        console.error("[handleC4TabChange]", tab, msg);
        setLoadingError(`Ошибка генерации ${tab}: ${msg}`);
      } finally {
        setGeneratingTabs(prev => { const n = new Set(prev); n.delete(tab); return n; });
      }
    }
  }, [diagrams, requirementsInput, setDiagram, setLoadingError]);

  const handleRunBdd = useCallback(() => {
    const norm = activeSelectedNorm?.bdd
      ? activeSelectedNorm
      : { ...activeSelectedNorm, bdd: bddScenario };
    runBddSimulation(norm);
  }, [activeSelectedNorm, bddScenario, runBddSimulation]);

  const copyRecipeToClipboard = useCallback((recipeLines: string[]) => {
    const textToCopy = recipeLines.map((line, idx) => `${idx + 1}. ${line}`).join("\n");
    navigator.clipboard.writeText(textToCopy).catch(() => {
      const ta = document.createElement("textarea");
      ta.value = textToCopy;
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      document.execCommand("copy");
      document.body.removeChild(ta);
    });
    setCopiedRecipe(true);
    setTimeout(() => setCopiedRecipe(false), 2000);
  }, []);

  const handleOpenAgent = useCallback(() => {
    if (transitionState === "landing") {
      setTransitionState("dashboard");
    }
    setActiveSection("agents");
  }, [transitionState]);

  return (
    <BrowserRouter>
      <div id="arcspace_app_root" className="min-h-screen bg-page text-primary font-sans selection:bg-cyan-500/20 selection:text-cyan-200 relative overflow-x-hidden flex flex-col justify-between">
        <div className="fixed top-0 left-0 w-[500px] h-[500px] bg-gradient-to-br from-cyan-900/10 to-transparent blur-[120px] pointer-events-none -z-10" />
        <div className="fixed bottom-0 right-0 w-[600px] h-[600px] bg-gradient-to-tl from-blue-900/10 to-transparent blur-[150px] pointer-events-none -z-10" />

        {transitionState === "landing" && (
          <LandingPage
            requirementsInput={requirementsInput}
            onRequirementsChange={setRequirementsInput}
            onAnalyze={triggerAnalysis}
            onOpenAgent={handleOpenAgent}
          />
        )}

        {transitionState === "analyzing" && (
          <AnalyzingPage
            thoughts={thoughts}
            activeThoughtIdx={activeThoughtIdx}
            thoughtProgress={thoughtProgress}
            loadingError={loadingError}
          />
        )}

        {transitionState === "dashboard" && activeSection === "agents" && (
          <AgentPage
            onGoToArchitecture={() => setActiveSection("architecture")}
            onGoToLanding={() => setTransitionState("landing")}
          />
        )}

        {transitionState === "dashboard" && activeSection !== "agents" && (
          <DiagramProvider
            state={{
              activeC4Tab, diagrams, d2Code: currentD2Code,
              analysisSummary, presentationSlides, backendSvg,
              generatingTabs, layoutNodes, nodesLookup,
              parsedGraphEdges: parsedGraph.edges,
              draggingNodeId, svgContainerRef,
            }}
            actions={{
              onSetActiveC4Tab: handleC4TabChange,
              onSetBackendSvg: setBackendSvg, onSetD2Code: setD2Code,
              onNodeMouseDown: dragHandleNodeMouseDown,
              onSVGMouseMove: handleSVGMouseMove,
              onSVGMouseUpOrLeave: handleSVGMouseUpOrLeave,
            }}
          >
            <NormsProvider
              state={{
                recognizedNorms, isDbLoading, selectedNormId,
                activeSelectedNorm, totalTraditional, totalVibecoding,
                savingsPercent, speedMultiplier, risks, unrecognizedTech,
                epics, stories, tasks,
              }}
              actions={{
                onSetSelectedNormId: setSelectedNormId,
                onRegenerate: handleRegenerate,
                onRegenerateFeedback: handleRegenerateWithFeedback,
                onRunBdd: handleRunBdd,
                onCopyRecipe: copyRecipeToClipboard,
              }}
            >
              <UIProvider
                state={{
                  activeSection, dashboardTab, requirementsInput,
                  isProductView, showHelp, isRegenerating,
                  isSlidesOpen, currentSlideIdx, bddRunning, bddLog,
                  copiedRecipe, hasWorkingProvider: !!activeProvider,
                  activeProvider, aiLoading,
                }}
                actions={{
                  onSetActiveSection: setActiveSection,
                  onSetDashboardTab: setDashboardTab, onToggleTheme: toggleTheme, onSetShowHelp: setShowHelp,
                  onSetIsSlidesOpen: setIsSlidesOpen, onSetCurrentSlideIdx: setCurrentSlideIdx,
                  onGoToLanding: () => setTransitionState("landing"),
                  onSelectSlide: (idx) => setCurrentSlideIdx(idx),
                  onPrevSlide: () => setCurrentSlideIdx(idx => Math.max(0, idx - 1)),
                  onNextSlide: () => setCurrentSlideIdx(idx => Math.min((presentationSlides?.length ?? 1) - 1, idx + 1)),
                }}
              >
                <DashboardPage />
              </UIProvider>
            </NormsProvider>
          </DiagramProvider>
        )}
      </div>
    </BrowserRouter>
  );
}
