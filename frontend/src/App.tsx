import { lazy, Suspense, useState, useCallback, useEffect, useMemo, useRef } from "react";
import type { ReactNode } from "react";
import { Routes, Route, Navigate, useNavigate, useParams } from "react-router-dom";

import { LandingPage } from "./pages/LandingPage";
import { HomePage } from "./pages/HomePage";
import { AnalyzingPage } from "./pages/AnalyzingPage";
import { DashboardPage, C4_TABS } from "./pages/DashboardPage";
import { ModelPickerModal } from "./components/ModelPickerModal";
import { ProposalModal } from "./features/proposal";
// Руководство — отдельный чанк: статьи и рендер Markdown грузятся только по запросу.
const GuidePage = lazy(() => import("./features/guide/GuidePage").then((m) => ({ default: m.GuidePage })));
import type { PresetSlot } from "./services/analysisPresetsApi";
import { FrictionPage } from "./pages/FrictionPage";
import { ProviderSelectPage } from "./pages/ProviderSelectPage";
import { ModelTilesPage } from "./pages/ModelTilesPage";
import type { ModelChoice, ModelPick } from "./domain/modelPick";
import { useAIStatus } from "./hooks/useAIStatus";
import { useGoBack } from "./hooks/useGoBack";
import { useNorms } from "./hooks/useNorms";
import { useAnalyze } from "./hooks/useAnalyze";
import { useDerivedData } from "./hooks/useDerivedData";
import { useTheme } from "./context/ThemeContext";
import { UIProvider } from "./context/DashboardContext";
import { DiagramProvider } from "./context/DiagramContext";
import { NormsProvider } from "./context/NormsContext";
import { TechMapping, SectionTab, C4Tab, C4Diagram, AnalysisData } from "./types";
import { reAnalyze as apiReAnalyze, fetchDiagram, renderPuml as renderPumlStrict, streamAnalyze as apiStreamAnalyze, getProject, saveProject, updateProject, cancelJob, waitForJobResult } from "./services/api";

import { ProjectTabs } from "./components/ProjectTabs";
import { MAX_PROJECT_TITLE } from "./components/EditableProjectTitle";
import type { PrdSource } from "./domain/prd";
import { ProjectList } from "./components/ProjectList";
import { FeedbackHost } from "./components/FeedbackHost";
import { OnboardingHost } from "./features/onboarding";
import { AdminFeedbackPage } from "./pages/AdminFeedbackPage";
import { MyFeedbackPage } from "./pages/MyFeedbackPage";

interface OpenProjectEntry {
  id: string;
  projectName: string;
  requirements: string;
  data: AnalysisData;
}

// Ключи диаграмм в saved_projects.result.
const DIAGRAM_RESULT_KEYS: Record<C4Tab, string> = {
  c1: "c1Context", c2: "c2Containers", c3: "_c3", deploy: "_deploy",
  sequence: "_sequence", er: "_er", api: "_api",
};

const C4_TAB_LABELS = Object.fromEntries(C4_TABS.map((t) => [t.id, `${t.label} — ${t.description}`])) as Record<C4Tab, string>;

// Вкладки, которые сервер рисует из модели архитектуры (ADR-041).
const MODEL_TABS: C4Tab[] = ["c1", "c2", "c3", "deploy", "er", "api", "sequence"];

// Заглушки OpenAPI: если в сохранённом проекте поле _api не похоже на OpenAPI (пустое,
// содержит дефолтную заглушку вида «юридический переводчик» и т.п.) — трактуем его
// как отсутствующее, чтобы вкладка генерировалась заново.
function isApiPlaceholder(d: C4Diagram | undefined): boolean {
  if (!d) return true;
  const spec = (d.openapiSpec ?? "").trim();
  if (!spec) return true;
  if (spec.length < 40) return true;
  if (!/^openapi:/im.test(spec)) return true;
  if (/юридическ|переводчик|юрист/i.test(spec)) return true;
  return false;
}

// Извлекает OpenAPI YAML из результата генерации API-диаграммы.
// Нормальный путь — result.openapiSpec; защитный — YAML в pumlCode,
// возможно завёрнутый моделью в ```-фенсы или @startuml/@enduml.
function extractOpenApiSpec(result: C4Diagram): string {
  if (result.openapiSpec && result.openapiSpec.trim()) return result.openapiSpec.trim();
  let code = (result.pumlCode || "").trim();
  code = code.replace(/^```[a-z]*\n?/i, "").replace(/\n?```\s*$/i, "").trim();
  code = code.replace(/^@startuml\s*\n?/i, "").replace(/\n?@enduml\s*$/i, "").trim();
  const first = code.split("\n").map(l => l.trim()).find(l => l && !l.startsWith("#")) || "";
  return /^openapi:/i.test(first) ? code : "";
}

// Нормализация диаграммы из сохранённого проекта: в старых версиях OpenAPI YAML
// попадал в pumlCode (иногда завёрнутым в @startuml) — переносим его в openapiSpec.
function normalizeStoredDiagram(d: C4Diagram): C4Diagram {
  if (d.openapiSpec && d.openapiSpec.trim()) return d;
  const spec = extractOpenApiSpec(d);
  return spec ? { ...d, openapiSpec: spec, pumlCode: "" } : d;
}

// Роут проекта: по прямой ссылке /p/:id (deep link, обновление страницы, шаринг)
// подгружает или переключает проект, затем рендерит дашборд.
function ProjectRoute({ ensure, children }: { ensure: (id: string) => void; children: ReactNode }) {
  const { id } = useParams<{ id: string }>();
  useEffect(() => {
    if (id) ensure(id);
  }, [id, ensure]);
  return <>{children}</>;
}

export default function App() {
  const navigate = useNavigate();
  const [analysisActive, setAnalysisActive] = useState(false);
  const [requirementsInput, setRequirementsInput] = useState("");
  // Имя файла PRD, загруженного на стартовой странице (уходит в анализ).
  const [prdFileName, setPrdFileName] = useState<string | null>(null);
  // PRD выбран из Сирин: документ и ревизия фиксируются в проекте при анализе (ADR-035).
  const [prdSirinSource, setPrdSirinSource] = useState<PrdSource | null>(null);
  // Базовый проект для новой версии PRD: анализ патчит его, а не строит с нуля (ADR-043).
  const [prdBaseProjectId, setPrdBaseProjectId] = useState<string | null>(null);
  // Модель для анализа — общий выбор «Подбора модели» и «Моих моделей».
  const [modelPick, setModelPick] = useState<ModelPick | null>(null);
  const [projectName, setProjectName] = useState(() => localStorage.getItem("arcspace_project_name") ?? "");
  const [architectName, setArchitectName] = useState(() => localStorage.getItem("arcspace_architect_name") ?? "");
  // Анализ запущен без названия/архитектора — стартовая форма подсвечивает поля.
  const [requireProjectFields, setRequireProjectFields] = useState(false);
  // Окно выбора модели перед генерацией схемы по клику.
  // Проект с предложенной ревизией модели (окно принятия изменений).
  const [pendingProposal, setPendingProposal] = useState<string | null>(null);
  const [modelPrompt, setModelPrompt] = useState<{ title: string; description?: string; onConfirm: (choice: ModelChoice) => void } | null>(null);
  // Production: фоновая job досоздаёт остальные схемы проекта.
  const [productionJob, setProductionJob] = useState<{ jobId: string; projectId: string } | null>(null);
  const [openProjects, setOpenProjects] = useState<OpenProjectEntry[]>([]);
  const [activeTabProjectId, setActiveTabProjectId] = useState<string | null>(null);
  // Остановка анализа (кнопка на /analyzing): id job для DELETE /api/jobs,
  // флаг отмены (глушит ошибку оборванного стрима), таймер прогресса,
  // временный id вкладки проекта (убирается из списка без записи в БД).
  const analysisJobIdRef = useRef<string | null>(null);
  const analysisCancelledRef = useRef(false);
  const analysisTimerRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const analysisTempIdRef = useRef<string | null>(null);

  // Требования активного проекта. requirementsInput — поле стартовой страницы:
  // при открытии проекта из списка, по ссылке /p/:id или при переключении
  // вкладок проектов оно пустое или от другого проекта, и генерация C3+
  // уходила без PRD («requirements required») или с чужими требованиями.
  const activeRequirements = useMemo(() => {
    const entry = openProjects.find(p => p.id === activeTabProjectId);
    return (entry?.requirements || requirementsInput).trim();
  }, [openProjects, activeTabProjectId, requirementsInput]);
  // Зеркала для долгих генераций: ответ приходит через минуты, когда
  // пользователь мог переключить проект или вкладку схемы.
  const openProjectsRef = useRef(openProjects);
  openProjectsRef.current = openProjects;
  const activeProjectRef = useRef(activeTabProjectId);
  activeProjectRef.current = activeTabProjectId;

  const storeProjectName = useCallback((name: string) => {
    setProjectName(name);
    localStorage.setItem("arcspace_project_name", name);
  }, []);

  const storeArchitectName = useCallback((name: string) => {
    setArchitectName(name);
    localStorage.setItem("arcspace_architect_name", name);
  }, []);

  const { allNorms, isDbLoading } = useNorms();

  const {
    safe: { pumlCode, presentationSlides, analysisSummary, thoughts, risks, unrecognizedTech, matchedTasks, bddScenario, recipeSteps, loadingError },
    diagrams,
    setState, updateFromAnalysis, renderPuml, extractNormId,
    setLoadingError, setPumlCode, setDiagram,

  } = useAnalyze();
  const [isRegenerating, setIsRegenerating] = useState(false);
  const [swaggerErrors, setSwaggerErrors] = useState<string | null>(null);

  // Зеркало diagrams для чтения актуальных данных из таймеров/колбэков:
  // setDiagram использует асинхронные апдейтеры React 18+, поэтому замыкание
  // может видеть устаревшее состояние.
  const diagramsRef = useRef(diagrams);
  useEffect(() => {
    diagramsRef.current = diagrams;
  }, [diagrams]);
  // Вкладки, исправленные вручную (редактор PlantUML, Swagger) и ещё не
  // сохранённые. Общее сохранение проекта пишет только их: остальные схемы
  // сохраняет сервер (генерация, модель архитектуры), и снимок из браузера
  // затёр бы их устаревшими версиями.
  const dirtyTabsRef = useRef<Set<C4Tab>>(new Set());
  const editDiagram = useCallback((tab: C4Tab, diagram?: C4Diagram) => {
    dirtyTabsRef.current.add(tab);
    setDiagram(tab, diagram);
  }, [setDiagram]);

  // Маркер сборки: по коммиту в консоли всегда видно, какой код реально
  // обслуживает фронт (лечит класс «старый бандл vs сломанный код»).
  useEffect(() => {
    import("./services/api").then(({ fetchVersion }) =>
      fetchVersion()
        .then((v) => console.info(`[arcspace] backend ${v.commit} built at ${v.builtAt}`))
        .catch(() => {})
    );
  }, []);

  const [activeThoughtIdx, setActiveThoughtIdx] = useState(0);
  const [thoughtProgress, setThoughtProgress] = useState(0);

  const { loading: aiLoading, activeProvider } = useAIStatus();
  const [activeModel, setActiveModel] = useState<string | null>(null);

  // Navigation state
  const [activeSection, setActiveSection] = useState<SectionTab>("architecture");
  const [activeC4Tab, setActiveC4Tab] = useState<C4Tab>("c2");
  const activeC4TabRef = useRef(activeC4Tab);
  activeC4TabRef.current = activeC4Tab;
  const [dashboardTab, setDashboardTab] = useState<"schema" | "wbs" | "risks">("schema");
  const { theme, isProductView, toggleTheme } = useTheme();
  const [selectedNormId, setSelectedNormId] = useState<string>("SEC-OP-01");
  const [copiedRecipe, setCopiedRecipe] = useState(false);
  const [showHelp, setShowHelp] = useState(false);
  const [backendSvg, setBackendSvg] = useState<string>("");
  const [isRendering, setIsRendering] = useState(false);

  const [isSlidesOpen, setIsSlidesOpen] = useState(false);
  const [currentSlideIdx, setCurrentSlideIdx] = useState(0);
  const [generatingTabs, setGeneratingTabs] = useState<Set<C4Tab>>(new Set());
  // Repair-режим: per-tab ошибки рендера (вместо одной глобальной),
  // одна предыдущая версия для отката, последний неупавший результат
  // (для ручного «Исправить» нужен именно битый код, а не старый).
  const [renderErrors, setRenderErrors] = useState<Partial<Record<C4Tab, string | null>>>({});
  const [prevDiagrams, setPrevDiagrams] = useState<Partial<Record<C4Tab, C4Diagram>>>({});
  const failedResults = useRef<Partial<Record<C4Tab, C4Diagram>>>({});

  const derived = useDerivedData({
    activeC4Tab, diagrams, pumlCode,
    allNorms, matchedTasks, selectedNormId,
  });
  const { currentPumlCode,
    recognizedNorms, activeSelectedNorm, totalTraditional,
    totalVibecoding, savingsPercent, speedMultiplier,
  } = derived;

  // Debounced auto-backend render on pumlCode changes
  const cancelRef = useRef(false);
  useEffect(() => {
    if (!currentPumlCode) return;
    cancelRef.current = false;
    const timer = setTimeout(async () => {
      setIsRendering(true);
      const svg = await renderPuml(currentPumlCode, theme);
      if (!cancelRef.current) {
        setBackendSvg(svg);
        setIsRendering(false);
      }
    }, 500);
    return () => {
      cancelRef.current = true;
      clearTimeout(timer);
    };
  }, [currentPumlCode, theme, renderPuml, setBackendSvg]);

  const triggerAnalysis = useCallback(async (inputText: string, provider?: string, model?: string, slot: PresetSlot | null = null) => {
    const production = slot === "prod";
    // Название и архитектор обязательны: без них проект сохранялся с названием
    // из первой строки PRD и без автора. Окна выбора модели доступны и в обход
    // стартовой формы — возвращаем на неё с подсветкой полей.
    if (!projectName.trim() || !architectName.trim()) {
      setRequireProjectFields(true);
      navigate("/");
      return;
    }
    const prompt = inputText.trim() || "Быстрый умный бот с JWT авторизацией и вектором pgvector";
    setLoadingError(null);
    setProductionJob(null);
    setAnalysisActive(true);
    analysisCancelledRef.current = false;
    analysisJobIdRef.current = null;
    analysisTempIdRef.current = null;
    navigate("/analyzing");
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
    analysisTimerRef.current = progressInterval;

    try {
      let productionJobId: string | null = null;
      for await (const msg of apiStreamAnalyze(prompt, provider, { projectName, architectName, prdFileName: prdFileName ?? undefined, prdSource: prdSirinSource ?? undefined, model, baseProjectId: prdBaseProjectId ?? undefined, production, preset: slot })) {
        switch (msg.event) {
          case "c1": {
            const d = msg.data as C4Diagram | null;
            if (d?.pumlCode) setDiagram("c1", d);
            break;
          }
          case "c2": {
            const d = msg.data as C4Diagram | null;
            if (d?.pumlCode) setDiagram("c2", d);
            break;
          }
          case "thought": {
            const d = msg.data as { text?: string; activeThought?: number };
            if (d?.text) {
              setState(prev => ({ ...prev, thoughts: [...(prev.thoughts || []), d.text!] }));
              if (typeof d.activeThought === "number") {
                setActiveThoughtIdx(d.activeThought);
              }
            }
            break;
          }
          case "production": {
            // Production: остальные схемы генерирует отдельная job на сервере.
            const d = msg.data as { jobId?: string };
            if (d?.jobId) productionJobId = d.jobId;
            break;
          }
          case "queued": {
            const d = msg.data as { position?: number; jobId?: string };
            if (d?.jobId) analysisJobIdRef.current = d.jobId;
            if (d?.position && d.position > 1) {
              setState(prev => ({ ...prev, thoughts: [...(prev.thoughts || []), `⏳ Очередь: позиция ${d.position}`] }));
            }
            break;
          }
          case "done": {
            const doneData = msg.data as { projectId?: string; result?: AnalysisData };
            const resData = doneData?.result || (msg.data as AnalysisData);
            setState(prev => updateFromAnalysis(resData, prev ?? { pumlCode: "" }));
            if (resData.c1Context) setDiagram("c1", resData.c1Context);
            if (resData.c2Containers) setDiagram("c2", resData.c2Containers);
            // Схемы, нарисованные из модели архитектуры сразу (Deploy, ER), —
            // иначе вкладка показалась бы несгенерированной до открытия проекта.
            for (const tab of ["c3", "deploy", "sequence", "er", "api"] as C4Tab[]) {
              const stored = (resData as unknown as Record<string, unknown>)["_" + tab] as C4Diagram | undefined;
              setDiagram(tab, stored && tab !== "api" ? normalizeStoredDiagram(stored) : undefined);
            }
            setIsRendering(true);
            const svg = resData.pumlCode ? await renderPuml(resData.pumlCode, theme) : "";
            setBackendSvg(svg);
            setIsRendering(false);
            setSelectedNormId(extractNormId(resData.pumlCode || ""));
            setActiveSection("architecture");
setActiveC4Tab("c1");
			clearInterval(progressInterval);
            analysisTimerRef.current = null;
            analysisJobIdRef.current = null;
            const tempId = doneData?.projectId || "saving...";
            analysisTempIdRef.current = tempId;
            setActiveTabProjectId(tempId);
            setOpenProjects(prev => [...prev, { id: tempId, projectName, requirements: prompt, data: resData }]);
            setAnalysisActive(false);
            if (!doneData?.projectId) {
              saveProject(projectName, prompt, resData, architectName).then(r => {
                setOpenProjects(prev => prev.map(p => p.id === tempId ? { ...p, id: r.id } : p));
                setActiveTabProjectId(r.id);
                navigate(`/p/${r.id}`);
              }).catch(e => {
                console.error("auto-save", e);
                setLoadingError("Не удалось сохранить проект");
              });
            } else {
              if (productionJobId) setProductionJob({ jobId: productionJobId, projectId: doneData.projectId });
              setTimeout(() => navigate(`/p/${doneData.projectId}`), 1200);
            }
            break;
          }
          case "failed": {
            const d = msg.data as { error?: string };
            setLoadingError(d?.error || "AI job failed");
            setAnalysisActive(false);
            analysisJobIdRef.current = null;
            clearInterval(progressInterval);
            analysisTimerRef.current = null;
            break;
          }
        }
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      console.error("[triggerAnalysis]", msg);
      // Остановка пользователем — не ошибка: тихо гасим стрим без записи проекта.
      if (!analysisCancelledRef.current) {
        setLoadingError(msg);
      }
      setAnalysisActive(false);
      analysisJobIdRef.current = null;
      clearInterval(progressInterval);
      analysisTimerRef.current = null;
    }
  }, [thoughts, updateFromAnalysis, renderPuml, extractNormId, setState, setLoadingError, setDiagram, navigate, projectName, architectName, prdFileName, prdSirinSource, prdBaseProjectId]);

  // Остановка анализа с /analyzing: отмена job на сервере (прерывает процессор),
  // тишина в журнале (без ошибки), временная вкладка убирается, проект в БД
  // не пишется (сохранение происходит только в ветке done). Назад на лендинг.
  const stopAnalysis = useCallback(() => {
    analysisCancelledRef.current = true;
    if (analysisTimerRef.current) {
      clearInterval(analysisTimerRef.current);
      analysisTimerRef.current = null;
    }
    const id = analysisJobIdRef.current;
    analysisJobIdRef.current = null;
    if (id) {
      cancelJob(id).catch((e) => console.error("[stopAnalysis] cancel", e));
    }
    const tempId = analysisTempIdRef.current;
    analysisTempIdRef.current = null;
    setAnalysisActive(false);
    setLoadingError(null);
    setActiveThoughtIdx(0);
    setThoughtProgress(0);
    if (tempId) {
      setOpenProjects((prev) => prev.filter((p) => p.id !== tempId));
      setActiveTabProjectId((cur) => (cur === tempId ? null : cur));
    }
    navigate("/");
  }, [navigate, setLoadingError]);

  const saveCurrentProjectData = useCallback((overrides?: { apiDiagram?: C4Diagram }) => {
    if (!activeTabProjectId) return;
    if (overrides?.apiDiagram) dirtyTabsRef.current.add("api");
    // Схемы — только исправленные вручную, из ref (замыкание могло устареть).
    const edited: Record<string, C4Diagram | undefined> = {};
    for (const tab of dirtyTabsRef.current) {
      edited[DIAGRAM_RESULT_KEYS[tab]] = tab === "api" && overrides?.apiDiagram ? overrides.apiDiagram : diagramsRef.current[tab];
    }
    dirtyTabsRef.current.clear();
    const data = {
      pumlCode, analysisSummary, thoughts, presentationSlides,
      risks, unrecognizedTech, matchedTasks, bddScenario,
      recipeSteps,
      // WBS не пишем: ею владеет редактор WBS (PUT wbs-flat). Снимок из состояния
      // анализа устаревает после правок/генерации задач и пуст после перегенерации
      // архитектуры — затирал бы WBS проекта.
      ...edited,
    };
    // Запоминаем текущие данные в открытых проектах (обновление через апдейтеры
    // выполняется асинхронно в React 18+, поэтому находим запись здесь, а не внутри setState).
    setOpenProjects(prev =>
      prev.map(p =>
        p.id === activeTabProjectId ? { ...p, data } : p
      )
    );
    const savedEntry = openProjects.find(p => p.id === activeTabProjectId);
    if (savedEntry && savedEntry.id !== "saving...") {
      updateProject(savedEntry.id, savedEntry.projectName, savedEntry.requirements, data).catch(e =>
        console.error("auto-save update", e)
      );
    }
  }, [activeTabProjectId, openProjects, pumlCode, analysisSummary, thoughts, presentationSlides, risks, unrecognizedTech, matchedTasks, recipeSteps, bddScenario]);

  // Ручные правки схем — на сервер до перегенерации: модель архитектуры
  // втягивает их, и синхронизация после генерации их не потеряет.
  const flushEditedTabs = useCallback(async () => {
    const projectId = activeTabProjectId;
    const entry = openProjectsRef.current.find(p => p.id === projectId);
    if (!projectId || projectId === "saving..." || !entry || dirtyTabsRef.current.size === 0) return;
    const edited: Record<string, C4Diagram | undefined> = {};
    for (const tab of dirtyTabsRef.current) edited[DIAGRAM_RESULT_KEYS[tab]] = diagramsRef.current[tab];
    dirtyTabsRef.current.clear();
    await updateProject(projectId, entry.projectName, entry.requirements, edited as unknown as AnalysisData)
      .catch(e => console.error("save edited diagrams", e));
  }, [activeTabProjectId]);

  // Сохраняет одну диаграмму в проект, для которого её генерировали: частичный
  // PUT (сервер сливает result по ключам) + запись в открытых проектах.
  // saveCurrentProjectData() сразу после setDiagram читал старое замыкание
  // diagrams — свежая вкладка не попадала в БД и пропадала после перезагрузки.
  const persistDiagram = useCallback((projectId: string | null, tab: C4Tab, diagram: C4Diagram) => {
    if (!projectId || projectId === "saving...") return;
    const key = DIAGRAM_RESULT_KEYS[tab];
    setOpenProjects(prev => prev.map(p => p.id === projectId ? { ...p, data: { ...p.data, [key]: diagram } as AnalysisData } : p));
    const entry = openProjectsRef.current.find(p => p.id === projectId);
    if (!entry) return;
    updateProject(projectId, entry.projectName, entry.requirements, { [key]: diagram } as unknown as AnalysisData)
      .catch(e => console.error("save diagram", tab, e));
  }, []);

  // Результат генерации: сохраняем в исходный проект; на экран — только если
  // пользователь всё ещё в нём (иначе диаграмма «перескочила» бы в чужой проект).
  const applyGeneratedDiagram = useCallback((projectId: string | null, tab: C4Tab, diagram: C4Diagram, persist = true): boolean => {
    if (persist) persistDiagram(projectId, tab, diagram);
    else if (projectId) {
      const key = DIAGRAM_RESULT_KEYS[tab];
      setOpenProjects(prev => prev.map(p => p.id === projectId ? { ...p, data: { ...p.data, [key]: diagram } as AnalysisData } : p));
    }
    if (activeProjectRef.current !== projectId) return false;
    diagramsRef.current = { ...diagramsRef.current, [tab]: diagram };
    setDiagram(tab, diagram);
    return true;
  }, [persistDiagram, setDiagram]);

  // Схема из модели архитектуры (ADR-041): сервер перерисовал и сохранил все
  // схемы модели — подтягиваем их в состояние, иначе автосохранение проекта
  // записало бы обратно устаревшие вкладки.
  const syncModelTabs = useCallback(async (projectId: string | null, except: C4Tab) => {
    if (!projectId || projectId === "saving...") return;
    const fresh = await getProject(projectId).catch(() => null);
    const res = fresh?.result as Record<string, unknown> | null | undefined;
    if (!res) return;
    for (const tab of MODEL_TABS) {
      if (tab === except) continue;
      const stored = res[DIAGRAM_RESULT_KEYS[tab]] as C4Diagram | null | undefined;
      if (stored?.pumlCode || stored?.openapiSpec) applyGeneratedDiagram(projectId, tab, stored, false);
      // C3 сервер очищает, когда у нового целевого контейнера ещё нет компонентов.
      else if (tab === "c3") applyGeneratedDiagram(projectId, tab, { pumlCode: "", summary: "" }, false);
    }
  }, [applyGeneratedDiagram]);

  // Все схемы проекта — с сервера (после перегенерации архитектуры): сервер
  // уже сохранил свежие версии, браузер их только показывает.
  const syncAllTabs = useCallback(async (projectId: string | null) => {
    if (!projectId || projectId === "saving...") return;
    const fresh = await getProject(projectId).catch(() => null);
    const res = fresh?.result as Record<string, unknown> | null | undefined;
    if (!res) return;
    for (const tab of Object.keys(DIAGRAM_RESULT_KEYS) as C4Tab[]) {
      const stored = res[DIAGRAM_RESULT_KEYS[tab]] as C4Diagram | null | undefined;
      applyGeneratedDiagram(projectId, tab, stored?.pumlCode || stored?.openapiSpec ? stored : { pumlCode: "", summary: "" }, false);
    }
  }, [applyGeneratedDiagram]);

  // Автосохранение правок OpenAPI-спеки из Swagger-редактора (аналогично PUML):
  // дебаунс 800 мс → обновляем diagrams.api.openapiSpec и пишем проект в БД.
  const swaggerSaveTimerRef = useRef<number | null>(null);
  const pendingSwaggerSpecRef = useRef<string | null>(null);
  useEffect(() => () => {
    if (swaggerSaveTimerRef.current !== null) window.clearTimeout(swaggerSaveTimerRef.current);
  }, []);
  const handleSwaggerSpecChange = useCallback((yaml: string) => {
    pendingSwaggerSpecRef.current = yaml;
    if (swaggerSaveTimerRef.current !== null) window.clearTimeout(swaggerSaveTimerRef.current);
    swaggerSaveTimerRef.current = window.setTimeout(() => {
      swaggerSaveTimerRef.current = null;
      const nextSpec = pendingSwaggerSpecRef.current;
      pendingSwaggerSpecRef.current = null;
      if (nextSpec == null) return;
      if (!activeTabProjectId || activeTabProjectId === "saving...") return;
      const curApi = diagramsRef.current.api;
      // SwaggerEditorPane монтируется только при наличии диаграммы api;
      // если её нет (нечего сохранять) — молча выходим.
      if (!curApi) return;
      if ((curApi.openapiSpec ?? "") === nextSpec) return; // уже сохранено
      const nextApi: C4Diagram = { ...curApi, openapiSpec: nextSpec };
      // Синхронно обновляем ref: последующие колбэки (например реген) увидят свежую спеку.
      diagramsRef.current = { ...diagramsRef.current, api: nextApi };
      setDiagram("api", nextApi);
      saveCurrentProjectData({ apiDiagram: nextApi });
    }, 800);
  }, [activeTabProjectId, setDiagram, saveCurrentProjectData]);

  // Собирает промпт перегенерации: требования + фидбек + текущая ошибка схемы.
  // Для API дополнительно передаём текущее содержимое спеки из редактора,
  // чтобы ИИ исправлял именно её (включая ручные правки пользователя).
  const buildRegenPrompt = useCallback((base: string, feedback?: string, pumlError?: string | null, apiError?: string | null, isApi = false, currentSpec?: string) => {
    const err = isApi ? apiError : pumlError;
    const parts = [base];
    if (feedback && feedback.trim()) {
      parts.push(`Фидбек пользователя для исправления схемы:\n${feedback}`);
    }
    if (err && err.trim()) {
      parts.push(
        `=== ОШИБКИ ТЕКУЩЕЙ СХЕМЫ (${isApi ? "валидация OpenAPI" : "рендеринг PlantUML"}) ===\n${err}\n\n` +
        `Исправь ВСЕ ошибки за один проход: проверь весь код целиком, закрой все кавычки/скобки/блоки, ` +
        `${isApi ? "используй корректные $ref-ссылки только на существующие схемы" : "не забудь обязательные @startuml/@enduml"}. ` +
        `Не исправляй по одной ошибке — пришли полностью корректную версию.`
      );
    }
    if (isApi && currentSpec && currentSpec.trim()) {
      parts.push(
        `=== ТЕКУЩАЯ OPENAPI-СПЕЦИФИКАЦИЯ (из редактора, возможны ручные правки пользователя) ===\n${currentSpec}\n\n` +
        `Перегенерируй спецификацию с учётом требований и фидбека выше, сохранив корректные части этой версии. ` +
        `Верни ПОЛНОСТЬЮ готовую исправленную спецификацию в поле openapiSpec (OpenAPI 3.0 YAML).`
      );
    }
    return parts.join("\n\n");
  }, []);

  const handleRegenerateWithFeedback = useCallback(async (feedback: string, fresh = false, choice: ModelChoice = null) => {
    setIsRegenerating(true);
    try {
      await flushEditedTabs();
      const augmentedReq = buildRegenPrompt(activeRequirements, feedback, loadingError, null, false);
      const resData = await apiReAnalyze(augmentedReq, [], activeTabProjectId ?? undefined, fresh, choice);
      if (!resData) {
        setLoadingError("Пустой ответ от сервера");
        setIsRegenerating(false);
        return;
      }
      setState(prev => updateFromAnalysis(resData, prev ?? { pumlCode: "" }));
      // Сервер сохранил модель и все её схемы: показываем их, не сохраняя снимок браузера.
      dirtyTabsRef.current.clear();
      await syncAllTabs(activeTabProjectId);
      setIsRendering(true);
      const svg = resData.pumlCode ? await renderPuml(resData.pumlCode, theme) : "";
      setBackendSvg(svg);
      setIsRendering(false);
      setSelectedNormId(extractNormId(resData.pumlCode || ""));
      setActiveC4Tab("c1");
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      console.error("[handleRegenerateWithFeedback]", msg);
      setLoadingError(msg);
    } finally {
      setIsRegenerating(false);
    }
  }, [activeRequirements, updateFromAnalysis, renderPuml, theme, extractNormId, setState, setLoadingError, setBackendSvg, setSelectedNormId, setActiveC4Tab, loadingError, buildRegenPrompt, syncAllTabs, flushEditedTabs, activeTabProjectId]);

  const handleRegenerate = useCallback(async (techMappings: TechMapping[], feedback?: string, choice: ModelChoice = null) => {
    setIsRegenerating(true);
    try {
      await flushEditedTabs();
      const resData = await apiReAnalyze(buildRegenPrompt(activeRequirements, feedback, loadingError, null, false), techMappings, activeTabProjectId ?? undefined, false, choice);
      if (!resData) {
        setLoadingError("Пустой ответ от сервера");
        setIsRegenerating(false);
        return;
      }
      setState(prev => updateFromAnalysis(resData, prev ?? { pumlCode: "" }));
      dirtyTabsRef.current.clear();
      await syncAllTabs(activeTabProjectId);

      setIsRendering(true);
      const svg = resData.pumlCode ? await renderPuml(resData.pumlCode, theme) : "";
      setBackendSvg(svg);
      setIsRendering(false);
      setSelectedNormId(extractNormId(resData.pumlCode || ""));
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      console.error("[handleRegenerate]", msg);
      setLoadingError(msg);
    } finally {
      setIsRegenerating(false);
    }
  }, [activeRequirements, updateFromAnalysis, renderPuml, theme, extractNormId, setState, setLoadingError, activeTabProjectId, loadingError, buildRegenPrompt, syncAllTabs, flushEditedTabs]);

  // renderOrRepair: пробует отрендерить результат; при ошибке рендера —
  // ОДНА авто-попытка repair (текущий код + текст ошибки), иначе проброс.
  // Возвращает SVG готового результата. Не трогает стейт диаграмм.
  const renderOrRepair = useCallback(async (
    tab: C4Tab,
    result: C4Diagram,
    basePrompt: string,
  ): Promise<{ diagram: C4Diagram; svg: string }> => {
    if (tab === "api") {
      const spec = extractOpenApiSpec(result);
      if (spec) return { diagram: { ...result, openapiSpec: spec, pumlCode: "" }, svg: "" };
      throw new Error("ИИ не вернул OpenAPI-спецификацию (получен PlantUML или пустой ответ) — повторите генерацию");
    }
    if (!result.pumlCode) throw new Error(`Пустой ответ от ИИ при генерации ${tab}`);
    // Строгий рендер: renderPuml из useAnalyze глотает ошибку и возвращает "",
    // из-за чего авто-починка не запускалась, а вкладка оставалась пустой.
    try {
      const svg = await renderPumlStrict(result.pumlCode, theme);
      return { diagram: result, svg };
    } catch (renderErr) {
      const errText = renderErr instanceof Error ? renderErr.message : String(renderErr);
      // Авто-repair: чиним только что полученный код по тексту ошибки.
      const rep = await fetchDiagram(tab, basePrompt, {
        projectId: activeTabProjectId ?? undefined,
        mode: "repair",
        currentCode: result.pumlCode,
        renderError: errText,
      });
      if (!rep.pumlCode) throw new Error(`Перегенерация ${tab} не дала кода: ${errText}`);
      const svg2 = await renderPumlStrict(rep.pumlCode, theme);
      return { diagram: rep, svg: svg2 };
    }
  }, [theme, activeTabProjectId]);

  const handleRollbackTab = useCallback((tab: C4Tab) => {
    const prev = prevDiagrams[tab];
    if (!prev) return;
    applyGeneratedDiagram(activeTabProjectId, tab, prev);
    setRenderErrors(s => ({ ...s, [tab]: null }));
    delete failedResults.current[tab];
    if (tab === "api") {
      setSwaggerErrors(null);
      return;
    }
    setIsRendering(true);
    renderPuml(prev.pumlCode || "", theme)
      .then((svg) => { setBackendSvg(svg); setIsRendering(false); })
      .catch(() => setIsRendering(false));
  }, [prevDiagrams, applyGeneratedDiagram, activeTabProjectId, renderPuml, theme]);

  const handleRegenerateTab = useCallback(async (tab: C4Tab, feedback?: string, fresh = false, choice: ModelChoice = null,
    opts?: { container?: string; rebuildComponents?: boolean }) => {
    const projectId = activeTabProjectId;
    const reqs = activeRequirements;
    if (!reqs) {
      setLoadingError(`Ошибка перегенерации ${tab}: у проекта нет текста требований (PRD)`);
      return;
    }
    // Готовый результат: в БД исходного проекта, на экран — если он ещё открыт.
    const finish = (done: { diagram: C4Diagram; svg: string }) => {
      const prev = diagramsRef.current[tab];
      if (!applyGeneratedDiagram(projectId, tab, done.diagram)) return;
      if (done.diagram.source === "model") void syncModelTabs(projectId, tab);
      setPrevDiagrams(p => ({ ...p, [tab]: prev }));
      delete failedResults.current[tab];
      setRenderErrors(s => ({ ...s, [tab]: null }));
      if (tab === "api") setSwaggerErrors(null);
      else if (activeC4TabRef.current === tab) setBackendSvg(done.svg);
    };
    setIsRegenerating(true);
    setLoadingError(null);
    setBackendSvg("");
    try {
      await flushEditedTabs();
      const context = diagrams.c1?.pumlCode || diagrams.c2?.pumlCode || "";
      // Ручной repair: есть неупавший результат или ошибка рендера —
      // чиним его (плюс фидбек), а не генерируем с нуля.
      const failed = failedResults.current[tab];
      const tabError = renderErrors[tab];
      // «С нуля» не чинит, а генерирует заново.
      if ((failed?.pumlCode || tabError) && tab !== "api" && !fresh) {
        const base = failed?.pumlCode ?? diagrams[tab]?.pumlCode ?? "";
        const parts = [reqs];
        if (feedback && feedback.trim()) parts.push(`Фидбек пользователя:\n${feedback}`);
        const rep = await fetchDiagram(tab, parts.join("\n\n"), {
          projectId: projectId ?? undefined,
          mode: "repair",
          currentCode: base,
          renderError: tabError ?? "ручной запрос исправления",
          choice,
        });
        finish(await renderOrRepair(tab, rep, reqs));
        return;
      }
      if (tab === "api" && (tabError || failed || swaggerErrors) && !fresh) {
        const curSpec = failed?.openapiSpec
          ?? diagramsRef.current.api?.openapiSpec
          ?? "";
        const rep = await fetchDiagram(tab, reqs, {
          projectId: projectId ?? undefined,
          mode: "repair",
          currentSpec: curSpec,
          validationErrors: swaggerErrors ?? tabError ?? "ручной запрос исправления",
          choice,
        });
        const spec = extractOpenApiSpec(rep);
        if (!spec) throw new Error("Починка спеки не дала OpenAPI — повторите");
        finish({ diagram: { ...rep, openapiSpec: spec, pumlCode: "" }, svg: "" });
        return;
      }
      const prompt = buildRegenPrompt(
        reqs, feedback, loadingError, swaggerErrors,
        tab === "api",
        tab === "api" ? diagramsRef.current.api?.openapiSpec : undefined
      );
      const result = await fetchDiagram(tab, prompt, { context, projectId: projectId ?? undefined, fresh, choice, ...opts });
      // База зафиксирована: модель не изменилась, изменения ждут решения в окне.
      if (result.proposal && projectId) {
        setPendingProposal(projectId);
        if (activeC4TabRef.current === tab && result.pumlCode) setBackendSvg(await renderPuml(result.pumlCode, theme));
        return;
      }
      if (tab === "api") {
        // Для API-вкладки контент — это OpenAPI YAML (openapiSpec), а не PlantUML.
        // Защитно извлекаем YAML из pumlCode — модели иногда кладут его туда.
        const spec = extractOpenApiSpec(result);
        if (!spec) {
          setLoadingError("ИИ не вернул OpenAPI-спецификацию (получен PlantUML или пустой ответ) — повторите генерацию");
          return;
        }
        finish({ diagram: { ...result, openapiSpec: spec, pumlCode: "" }, svg: "" });
        return;
      }
      setIsRendering(true);
      try {
        finish(await renderOrRepair(tab, result, prompt));
      } catch (renderErr) {
        if (activeProjectRef.current !== projectId) return;
        const msg = renderErr instanceof Error ? renderErr.message : String(renderErr);
        failedResults.current[tab] = result;
        setRenderErrors(s => ({ ...s, [tab]: msg }));
        setLoadingError(`Ошибка генерации ${tab}: ${msg} (авто-починка не удалась — нажмите «Исправить»)`);
      } finally {
        setIsRendering(false);
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      console.error("[handleRegenerateTab]", tab, msg);
      setLoadingError(`Ошибка перегенерации ${tab}: ${msg}`);
    } finally {
      setIsRegenerating(false);
    }
  }, [diagrams, activeRequirements, activeTabProjectId, setBackendSvg, setLoadingError, setSwaggerErrors, loadingError, swaggerErrors, buildRegenPrompt, renderOrRepair, applyGeneratedDiagram, renderErrors, syncModelTabs, flushEditedTabs, renderPuml, theme]);

  // Генерация несгенерированной схемы выбранной моделью (клик по вкладке,
  // догенерация пакета документов).
  const generateTab = useCallback(async (tab: C4Tab, choice: ModelChoice) => {
    const projectId = activeTabProjectId;
    const reqs = activeRequirements;
    if (!reqs) {
      setLoadingError(`Ошибка генерации ${tab}: у проекта нет текста требований (PRD) — запустите анализ заново`);
      return;
    }
    setGeneratingTabs(prev => new Set(prev).add(tab));
    try {
      // Схему мог уже сохранить сервер: генерация идёт минутами, и начатая
      // раньше могла закончиться, пока пользователь был на другой странице.
      if (projectId && projectId !== "saving...") {
        const fresh = await getProject(projectId).catch(() => null);
        const raw = (fresh?.result as Record<string, unknown> | null | undefined)?.[DIAGRAM_RESULT_KEYS[tab]] as C4Diagram | undefined;
        const stored = raw ? normalizeStoredDiagram(raw) : undefined;
        if (stored && (tab === "api" ? !isApiPlaceholder(stored) : !!stored.pumlCode)) {
          applyGeneratedDiagram(projectId, tab, stored, false);
          return;
        }
      }
      const context = diagramsRef.current.c1?.pumlCode || diagramsRef.current.c2?.pumlCode || "";
      const result = await fetchDiagram(tab, reqs, { context, projectId: projectId ?? undefined, choice });
      try {
        const done = await renderOrRepair(tab, result, reqs);
        if (applyGeneratedDiagram(projectId, tab, done.diagram)) {
          if (done.diagram.source === "model") void syncModelTabs(projectId, tab);
          delete failedResults.current[tab];
          setRenderErrors(s => ({ ...s, [tab]: null }));
          if (tab === "api") setSwaggerErrors(null);
          else if (activeC4TabRef.current === tab) setBackendSvg(done.svg);
        }
      } catch (renderErr) {
        if (activeProjectRef.current !== projectId) return;
        const msg = renderErr instanceof Error ? renderErr.message : String(renderErr);
        failedResults.current[tab] = result;
        setRenderErrors(s => ({ ...s, [tab]: msg }));
        setLoadingError(`Ошибка генерации ${tab}: ${msg} (авто-починка не удалась — нажмите «Исправить»)`);
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      console.error("[generateTab]", tab, msg);
      if (activeProjectRef.current === projectId) setLoadingError(`Ошибка генерации ${tab}: ${msg}`);
    } finally {
      setGeneratingTabs(prev => { const n = new Set(prev); n.delete(tab); return n; });
    }
  }, [activeRequirements, activeTabProjectId, setBackendSvg, setLoadingError, renderOrRepair, applyGeneratedDiagram, syncModelTabs]);

  const handleC4TabChange = useCallback(async (tab: C4Tab) => {
    setActiveC4Tab(tab);
    // Несгенерированная схема — генерация по клику, сначала окно выбора модели.
    // Пустая диаграмма (без pumlCode и openapiSpec) считается несгенерированной —
    // после фидбек-перегенерации вкладка должна сгенерироваться заново. C1/C2 тоже:
    // первый проход анализа мог их не отдать (ошибка или неразборчивый ответ модели).
    const existing = diagrams[tab];
    const hasContent = !!existing && (!!existing.pumlCode || !!existing.openapiSpec);
    if (hasContent || generatingTabs.has(tab)) return;
    // Production-job ещё досоздаёт схемы этого проекта — не дублируем генерацию.
    if (productionJob && productionJob.projectId === activeTabProjectId) return;
    // Схему мог уже сохранить сервер (генерация, начатая раньше) — тогда
    // показываем её без окна выбора модели.
    const projectId = activeTabProjectId;
    if (projectId && projectId !== "saving...") {
      const fresh = await getProject(projectId).catch(() => null);
      const raw = (fresh?.result as Record<string, unknown> | null | undefined)?.[DIAGRAM_RESULT_KEYS[tab]] as C4Diagram | undefined;
      const stored = raw ? normalizeStoredDiagram(raw) : undefined;
      if (stored && (tab === "api" ? !isApiPlaceholder(stored) : !!stored.pumlCode)) {
        applyGeneratedDiagram(projectId, tab, stored, false);
        return;
      }
      if (activeProjectRef.current !== projectId || activeC4TabRef.current !== tab) return;
    }
    setModelPrompt({
      title: `Генерация ${C4_TAB_LABELS[tab]}`,
      description: "Схема ещё не сгенерирована. Выберите модель для генерации.",
      onConfirm: (choice) => void generateTab(tab, choice),
    });
  }, [diagrams, generatingTabs, productionJob, activeTabProjectId, generateTab, applyGeneratedDiagram]);

  // Пакет документов: недостающие схемы по одной (цепочкой: каждая получает
  // реестр уже готовых).
  const handleGenerateTabs = useCallback(async (tabs: C4Tab[], choice: ModelChoice) => {
    for (const tab of tabs) await generateTab(tab, choice);
  }, [generateTab]);

  // Production: ждём фоновую генерацию схем и подхватываем их из проекта
  // (job сама сохраняет схемы, поэтому уход со страницы ничего не теряет).
  useEffect(() => {
    if (!productionJob) return;
    let cancelled = false;
    const { jobId, projectId } = productionJob;
    waitForJobResult(jobId)
      .then(() => getProject(projectId))
      .then((project) => {
        if (cancelled || activeProjectRef.current !== projectId) return;
        const r = (project.result ?? {}) as unknown as Record<string, unknown>;
        for (const tab of ["c1", "c2", "c3", "deploy", "sequence", "er", "api"] as C4Tab[]) {
          const raw = r[DIAGRAM_RESULT_KEYS[tab]] as C4Diagram | undefined;
          const stored = raw ? normalizeStoredDiagram(raw) : undefined;
          if (stored && !(tab === "api" && isApiPlaceholder(stored))) setDiagram(tab, stored);
        }
      })
      .catch((e) => {
        if (!cancelled) setLoadingError(`Production: генерация схем не завершилась (${e instanceof Error ? e.message : String(e)}) — недостающие схемы можно сгенерировать кликом по вкладке`);
      })
      .finally(() => {
        if (!cancelled) setProductionJob(null);
      });
    return () => { cancelled = true; };
  }, [productionJob, setDiagram, setLoadingError]);

  const handleOpenProject = useCallback(async (id: string) => {
    try {
      const project = await getProject(id);
      if (!project.result) return;
      setState(prev => updateFromAnalysis(project.result!, prev ?? { pumlCode: "" }));
      const r = project.result as any;
      // Диаграммы предыдущего проекта не должны «протекать»: если в новом
      // проекте вкладки нет — очищаем её (undefined удаляет ключ).
      if (r.c1Context) setDiagram("c1", r.c1Context); else setDiagram("c1", undefined);
      if (r.c2Containers) setDiagram("c2", r.c2Containers); else setDiagram("c2", undefined);
      for (const tab of ["c3", "deploy", "sequence", "er", "api"] as C4Tab[]) {
        const stored = r["_" + tab] ? normalizeStoredDiagram(r["_" + tab]) : undefined;
        if (tab === "api" && isApiPlaceholder(stored)) {
          setDiagram("api", undefined);
          continue;
        }
        setDiagram(tab, stored);
      }
      const already = openProjects.find(p => p.id === id);
      if (!already) {
        const resultData = project.result;
        if (resultData) {
          setOpenProjects(prev => [...prev, { id, projectName: project.title || project.author, requirements: project.requirements, data: resultData }]);
        }
      }
      setActiveTabProjectId(id);
      setActiveSection("architecture");
      setActiveC4Tab("c1");
      // Новый проект — чужие откаты/ошибки не переносим.
      setPrevDiagrams({});
      setRenderErrors({});
      failedResults.current = {};
      setIsRendering(true);
      if (project.result.pumlCode) {
        const svg = await renderPuml(project.result.pumlCode, theme);
        setBackendSvg(svg);
      }
      setIsRendering(false);
    } catch (e) {
      console.error("open project", e);
    }
  }, [openProjects, updateFromAnalysis, setState, setDiagram, renderPuml, theme, setBackendSvg]);

  const handleSwitchProject = useCallback((id: string) => {
    saveCurrentProjectData();
    const entry = openProjects.find(p => p.id === id);
    if (!entry) return;
    setState(prev => updateFromAnalysis(entry.data, prev ?? { pumlCode: "" }));
    const d = entry.data as any;
    // Очищаем вкладки, которых нет в новом проекте — иначе в Swagger-редакторе
    // останется спека предыдущего проекта («данные старых проектов»).
    if (d.c1Context) setDiagram("c1", d.c1Context); else setDiagram("c1", undefined);
    if (d.c2Containers) setDiagram("c2", d.c2Containers); else setDiagram("c2", undefined);
    for (const tab of ["c3", "deploy", "sequence", "er", "api"] as C4Tab[]) {
      const stored = d["_" + tab] ? normalizeStoredDiagram(d["_" + tab]) : undefined;
      if (tab === "api" && isApiPlaceholder(stored)) {
        setDiagram("api", undefined);
        continue;
      }
      setDiagram(tab, stored);
    }
    setActiveTabProjectId(id);
    setIsRendering(true);
    // Новый проект — чужие откаты/ошибки не переносим.
    setPrevDiagrams({});
    setRenderErrors({});
    failedResults.current = {};
    if (entry.data.pumlCode) {
      renderPuml(entry.data.pumlCode, theme).then(svg => {
        setBackendSvg(svg);
        setIsRendering(false);
      }).catch(() => setIsRendering(false));
    } else {
      setIsRendering(false);
    }
  }, [openProjects, saveCurrentProjectData, updateFromAnalysis, setState, setDiagram, renderPuml, theme, setBackendSvg]);

  // Название открытого проекта (поле стартовой страницы — для нового анализа).
  const activeProjectName = useMemo(
    () => openProjects.find(p => p.id === activeTabProjectId)?.projectName ?? "",
    [openProjects, activeTabProjectId],
  );

  // Переименование: сразу в закладке и шапке, затем PUT (title; requirements
  // передаём текущие — сервер перезаписывает их). Ошибка — откат и проброс.
  const handleRenameProject = useCallback(async (id: string, title: string) => {
    const name = title.trim().slice(0, MAX_PROJECT_TITLE);
    if (!name) throw new Error("название не может быть пустым");
    const entry = openProjectsRef.current.find(p => p.id === id);
    if (!entry || entry.projectName === name) return;
    const prevName = entry.projectName;
    setOpenProjects(prev => prev.map(p => p.id === id ? { ...p, projectName: name } : p));
    if (id === "saving...") return;
    try {
      await updateProject(id, name, entry.requirements);
    } catch (e) {
      setOpenProjects(prev => prev.map(p => p.id === id ? { ...p, projectName: prevName } : p));
      throw e;
    }
  }, []);

  const activePrdSource = useMemo(() => {
    const data = openProjects.find(p => p.id === activeTabProjectId)?.data as { prdSource?: PrdSource } | undefined;
    return data?.prdSource ?? null;
  }, [openProjects, activeTabProjectId]);

  const activePrdPatch = useMemo(() => {
    const data = openProjects.find(p => p.id === activeTabProjectId)?.data as AnalysisData | undefined;
    return data?.prdPatch ?? null;
  }, [openProjects, activeTabProjectId]);

  const handleCloseProject = useCallback((id: string) => {
    saveCurrentProjectData();
    const remaining = openProjects.filter(p => p.id !== id);
    setOpenProjects(remaining);
    if (activeTabProjectId === id) {
      if (remaining.length > 0) {
        navigate(`/p/${remaining[remaining.length - 1].id}`);
      } else {
        setActiveTabProjectId(null);
        navigate("/");
      }
    }
  }, [openProjects, activeTabProjectId, saveCurrentProjectData, navigate]);

  // Единая точка входа в проект по URL /p/:id: активный — пропускаем, открытый —
  // переключаем из кэша, иначе загружаем с сервера. openingRef гасит двойную
  // загрузку при повторных срабатываниях эффекта роута.
  const openingRef = useRef<string | null>(null);
  const ensureProjectActive = useCallback((id: string) => {
    if (activeTabProjectId === id) return;
    if (openingRef.current === id) return;
    openingRef.current = id;
    if (openProjects.some(p => p.id === id)) {
      handleSwitchProject(id);
      openingRef.current = null;
    } else {
      void handleOpenProject(id).finally(() => { openingRef.current = null; });
    }
  }, [activeTabProjectId, openProjects, handleSwitchProject, handleOpenProject]);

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

  // «Назад» — на предыдущую страницу; при прямом заходе — на старт.
  const goBack = useGoBack();

  // Разделы рабочей области не меняют URL: «Назад» внутри неё возвращает в
  // предыдущий открытый раздел, а из первого — на предыдущую страницу.
  const sectionStackRef = useRef<SectionTab[]>([]);
  const activeSectionRef = useRef(activeSection);
  activeSectionRef.current = activeSection;
  const openSection = useCallback((next: SectionTab) => {
    if (next !== activeSectionRef.current) sectionStackRef.current.push(activeSectionRef.current);
    setActiveSection(next);
  }, []);
  const sectionBack = useCallback(() => {
    const prev = sectionStackRef.current.pop();
    if (prev) setActiveSection(prev);
    else goBack();
  }, [goBack]);

  // Переход из меню лендинга в дашборд: секция + опционально таб/подвкладка.
  const handleLandingNavigate = useCallback((section: SectionTab, opts?: { dashboardTab?: "schema" | "wbs" | "risks"; c4Tab?: C4Tab }) => {
    sectionStackRef.current = [];
    setActiveSection(section);
    if (opts?.dashboardTab) setDashboardTab(opts.dashboardTab);
    if (opts?.c4Tab) setActiveC4Tab(opts.c4Tab);
    navigate("/workspace");
  }, [navigate]);

  const dashboard = (
    <DiagramProvider
      state={{
        activeC4Tab, diagrams, pumlCode: currentPumlCode,
        analysisSummary, presentationSlides, backendSvg,
        generatingTabs, isRendering,
        renderErrors,
        canRollback: !!prevDiagrams[activeC4Tab],
        productionPending: !!productionJob && productionJob.projectId === activeTabProjectId,
      }}
      actions={{
        onSetActiveC4Tab: handleC4TabChange,
        onSetBackendSvg: setBackendSvg, onSetPumlCode: setPumlCode,
        onSetDiagram: editDiagram,
        onRegenerateTab: handleRegenerateTab,
        onGenerateTabs: handleGenerateTabs,
        onRollbackTab: handleRollbackTab,
      }}
    >
      <NormsProvider
        state={{
          recognizedNorms, allNorms, isDbLoading, selectedNormId,
          activeSelectedNorm, totalTraditional, totalVibecoding,
          savingsPercent, speedMultiplier, risks, unrecognizedTech,
        }}
        actions={{
          onSetSelectedNormId: setSelectedNormId,
          onRegenerate: handleRegenerate,
          onRegenerateFeedback: handleRegenerateWithFeedback,
          onCopyRecipe: copyRecipeToClipboard,
        }}
      >
        <UIProvider
          state={{
            activeSection, dashboardTab, projectId: activeTabProjectId ?? "", projectName: activeProjectName, requirementsInput: activeRequirements, prdSource: activePrdSource, prdPatch: activePrdPatch,
            isProductView, showHelp, isRegenerating,
            isSlidesOpen, currentSlideIdx,
            copiedRecipe, hasWorkingProvider: !!activeProvider,
            activeProvider, activeModel, aiLoading,
            renderError: loadingError,
            swaggerErrors,
          }}
          actions={{
            onSetActiveSection: openSection,
            onSectionBack: sectionBack,
            onSetDashboardTab: setDashboardTab, onToggleTheme: toggleTheme, onSetShowHelp: setShowHelp,
            onSetIsSlidesOpen: setIsSlidesOpen, onSetCurrentSlideIdx: setCurrentSlideIdx,
            onGoToLanding: () => navigate("/"),
            onGoToProjects: () => navigate("/projects"),
            onSelectSlide: (idx) => setCurrentSlideIdx(idx),
            onPrevSlide: () => setCurrentSlideIdx(idx => Math.max(0, idx - 1)),
            onNextSlide: () => setCurrentSlideIdx(idx => Math.min((presentationSlides?.length ?? 1) - 1, idx + 1)),
            onOpenFriction: () => navigate("/friction"),
            onSetSwaggerErrors: setSwaggerErrors,
            onSetSwaggerSpec: handleSwaggerSpecChange,
            onSetActiveModel: setActiveModel,
            onRenameProject: (title) => activeTabProjectId ? handleRenameProject(activeTabProjectId, title) : Promise.resolve(),
          }}
        >
          <DashboardPage projectName={activeProjectName || projectName} />
          {openProjects.length > 0 && (
            <ProjectTabs
              projects={openProjects.map(p => ({ id: p.id, author: p.projectName, requirements: p.requirements }))}
              activeProjectId={activeTabProjectId ?? ""}
              onSwitch={(id) => navigate(`/p/${id}`)}
              onClose={handleCloseProject}
              onRename={handleRenameProject}
            />
          )}
        </UIProvider>
      </NormsProvider>
    </DiagramProvider>
  );

  return (
    <div id="arcspace_app_root" className="h-screen bg-page text-primary font-sans selection:bg-cyan-500/20 selection:text-cyan-200 relative overflow-hidden flex flex-col">
      <div className="fixed top-0 left-0 w-[500px] h-[500px] bg-gradient-to-br from-cyan-900/10 to-transparent blur-[120px] pointer-events-none -z-10" />
      <div className="fixed bottom-0 right-0 w-[600px] h-[600px] bg-gradient-to-tl from-blue-900/10 to-transparent blur-[150px] pointer-events-none -z-10" />

      <Routes>
        <Route
          path="/"
          element={<HomePage onCreate={() => navigate("/new")} onProjects={() => navigate("/projects")} onOpenProject={(id) => navigate(`/p/${id}`)} />}
        />
        <Route
          path="/new"
          element={
            <LandingPage
              requirementsInput={requirementsInput}
              onRequirementsChange={setRequirementsInput}
              onAnalyze={() => navigate("/model-presets")}
              onFileNameChange={setPrdFileName}
              onPrdSourceChange={setPrdSirinSource}
              prdSource={prdSirinSource}
              baseProjectId={prdBaseProjectId}
              onBaseProjectChange={setPrdBaseProjectId}
              projectName={projectName}
              onProjectNameChange={storeProjectName}
              architectName={architectName}
              onArchitectNameChange={storeArchitectName}
              showRequiredFields={requireProjectFields}
              onFieldsValidated={() => setRequireProjectFields(false)}
              onNavigateSection={handleLandingNavigate}
              onOpenFriction={() => navigate("/friction")}
              onGoToProjects={() => navigate("/projects")}
              onOpenModelPresets={() => navigate("/model-presets")}
              onOpenFeedbackAdmin={() => navigate("/admin/feedback")}
            />
          }
        />

        <Route
          path="/model-presets"
          element={
            <ModelTilesPage
              pick={modelPick}
              onPick={setModelPick}
              canAnalyze={!!requirementsInput.trim()}
              onAnalyze={() => modelPick && triggerAnalysis(requirementsInput, modelPick.provider, modelPick.model, modelPick.slot)}
              onMyModels={() => navigate("/provider-select")}
              onBack={goBack}
            />
          }
        />

        <Route
          path="/provider-select"
          element={
            <ProviderSelectPage
              pick={modelPick}
              onPick={setModelPick}
              canAnalyze={!!requirementsInput.trim()}
              onStartAnalysis={(providerName, model) => triggerAnalysis(requirementsInput, providerName, model, modelPick?.slot ?? null)}
              onBack={goBack}
            />
          }
        />

        <Route
          path="/projects"
          element={
            <div className="h-dvh flex flex-col items-center px-6 pt-20 pb-6 relative overflow-hidden">
              <div className="absolute top-6 left-6 z-10">
                <button
                  onClick={goBack}
                  className="px-4 py-2 bg-elevated border-2 border-panel hover:border-cyan-500/60 text-xs text-primary font-mono rounded-lg transition-colors cursor-pointer"
                >
                  ← Назад
                </button>
              </div>
              <div className="w-full max-w-4xl flex-1 min-h-0 z-10">
                <ProjectList onOpenProject={(id) => navigate(`/p/${id}`)} />
              </div>
            </div>
          }
        />

        <Route
          path="/analyzing"
          element={
            analysisActive || loadingError ? (
              <AnalyzingPage
                thoughts={thoughts}
                activeThoughtIdx={activeThoughtIdx}
                thoughtProgress={thoughtProgress}
                loadingError={loadingError}
                onStop={analysisActive && !loadingError ? stopAnalysis : undefined}
              />
            ) : (
              <Navigate to="/" replace />
            )
          }
        />

        <Route path="/friction" element={<FrictionPage onBack={goBack} />} />
        <Route path="/admin/feedback" element={<AdminFeedbackPage onBack={goBack} />} />
        <Route path="/feedback" element={<MyFeedbackPage />} />
        <Route path="/guide" element={<Suspense fallback={null}><GuidePage /></Suspense>} />
        <Route path="/guide/:slug" element={<Suspense fallback={null}><GuidePage /></Suspense>} />

        <Route path="/workspace" element={dashboard} />

        <Route
          path="/p/:id"
          element={<ProjectRoute ensure={ensureProjectActive}>{dashboard}</ProjectRoute>}
        />

        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
      <FeedbackHost projectTitle={activeProjectName || projectName} />
      <OnboardingHost onNavigateSection={(section) => handleLandingNavigate(section)} />
      {pendingProposal && (
        <ProposalModal projectId={pendingProposal} onClose={() => setPendingProposal(null)}
          onApplied={() => { void syncAllTabs(pendingProposal); }} />
      )}
      {modelPrompt && (
        <ModelPickerModal
          title={modelPrompt.title}
          description={modelPrompt.description}
          onClose={() => setModelPrompt(null)}
          onConfirm={(choice) => {
            const { onConfirm } = modelPrompt;
            setModelPrompt(null);
            onConfirm(choice);
          }}
        />
      )}
    </div>
  );
}
