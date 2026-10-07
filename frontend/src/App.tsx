import { useState, useCallback, useEffect, useRef } from "react";
import type { ReactNode } from "react";
import { Routes, Route, Navigate, useNavigate, useParams } from "react-router-dom";

import { LandingPage } from "./pages/LandingPage";
import { AnalyzingPage } from "./pages/AnalyzingPage";
import { DashboardPage } from "./pages/DashboardPage";
import { FrictionPage } from "./pages/FrictionPage";
import { ProviderSelectPage } from "./pages/ProviderSelectPage";
import { useAIStatus } from "./hooks/useAIStatus";
import { useNorms } from "./hooks/useNorms";
import { useAnalyze } from "./hooks/useAnalyze";
import { useDerivedData } from "./hooks/useDerivedData";
import { useTheme } from "./context/ThemeContext";
import { UIProvider } from "./context/DashboardContext";
import { DiagramProvider } from "./context/DiagramContext";
import { NormsProvider } from "./context/NormsContext";
import { TechMapping, SectionTab, C4Tab, C4Diagram, AnalysisData } from "./types";
import { reAnalyze as apiReAnalyze, fetchDiagram, streamAnalyze as apiStreamAnalyze, getProject, saveProject, updateProject } from "./services/api";

import { ProjectTabs } from "./components/ProjectTabs";
import { ProjectList } from "./components/ProjectList";

interface OpenProjectEntry {
  id: string;
  projectName: string;
  requirements: string;
  data: AnalysisData;
}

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
  const [projectName, setProjectName] = useState(() => localStorage.getItem("arcspace_project_name") ?? "");
  const [architectName, setArchitectName] = useState(() => localStorage.getItem("arcspace_architect_name") ?? "");
  const [openProjects, setOpenProjects] = useState<OpenProjectEntry[]>([]);
  const [activeTabProjectId, setActiveTabProjectId] = useState<string | null>(null);

  const storeProjectName = useCallback((name: string) => {
    setProjectName(name);
    localStorage.setItem("arcspace_project_name", name);
  }, []);

  const storeArchitectName = useCallback((name: string) => {
    setArchitectName(name);
    localStorage.setItem("arcspace_architect_name", name);
  }, []);

  const handleOpenProjects = useCallback(() => {
    navigate("/projects");
  }, [navigate]);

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

  const triggerAnalysis = useCallback(async (inputText: string, provider?: string) => {
    const prompt = inputText.trim() || "Быстрый умный бот с JWT авторизацией и вектором pgvector";
    setLoadingError(null);
    setAnalysisActive(true);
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

    try {
      for await (const msg of apiStreamAnalyze(prompt, provider)) {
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
          case "queued": {
            const d = msg.data as { position?: number };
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
            setIsRendering(true);
            const svg = resData.pumlCode ? await renderPuml(resData.pumlCode, theme) : "";
            setBackendSvg(svg);
            setIsRendering(false);
            setSelectedNormId(extractNormId(resData.pumlCode || ""));
            setActiveSection("architecture");
setActiveC4Tab("c1");
			clearInterval(progressInterval);
            const tempId = doneData?.projectId || "saving...";
            setActiveTabProjectId(tempId);
            setOpenProjects(prev => [...prev, { id: tempId, projectName, requirements: prompt, data: resData }]);
            setAnalysisActive(false);
            if (!doneData?.projectId) {
              saveProject(projectName, prompt, resData).then(r => {
                setOpenProjects(prev => prev.map(p => p.id === tempId ? { ...p, id: r.id } : p));
                setActiveTabProjectId(r.id);
                navigate(`/p/${r.id}`);
              }).catch(e => {
                console.error("auto-save", e);
                setLoadingError("Не удалось сохранить проект");
              });
            } else {
              setTimeout(() => navigate(`/p/${doneData.projectId}`), 1200);
            }
            break;
          }
          case "failed": {
            const d = msg.data as { error?: string };
            setLoadingError(d?.error || "AI job failed");
            setAnalysisActive(false);
            clearInterval(progressInterval);
            break;
          }
        }
      }
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      console.error("[triggerAnalysis]", msg);
      setLoadingError(msg);
      setAnalysisActive(false);
      clearInterval(progressInterval);
    }
  }, [thoughts, updateFromAnalysis, renderPuml, extractNormId, setState, setLoadingError, setDiagram, navigate, projectName]);

  const saveCurrentProjectData = useCallback((overrides?: { apiDiagram?: C4Diagram }) => {
    if (!activeTabProjectId) return;
    const data = {
      pumlCode, analysisSummary, thoughts, presentationSlides,
      risks, unrecognizedTech, matchedTasks, bddScenario,
      recipeSteps,
      // WBS не пишем: ею владеет редактор WBS (PUT wbs-flat). Снимок из состояния
      // анализа устаревает после правок/генерации задач и пуст после перегенерации
      // архитектуры — затирал бы WBS проекта.
      c1Context: diagrams.c1 ?? undefined,
      c2Containers: diagrams.c2 ?? undefined,
      _c3: diagrams.c3,
      _deploy: diagrams.deploy,
      _sequence: diagrams.sequence,
      _er: diagrams.er,
      _api: overrides?.apiDiagram ?? diagrams.api,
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
  }, [activeTabProjectId, openProjects, pumlCode, analysisSummary, thoughts, presentationSlides, risks, unrecognizedTech, matchedTasks, recipeSteps, bddScenario, diagrams]);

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

  const handleRegenerateWithFeedback = useCallback(async (feedback: string) => {
    setIsRegenerating(true);
    try {
      const augmentedReq = buildRegenPrompt(requirementsInput, feedback, loadingError, null, false);
      const resData = await apiReAnalyze(augmentedReq, [], activeTabProjectId ?? undefined);
      if (!resData) {
        setLoadingError("Пустой ответ от сервера");
        setIsRegenerating(false);
        return;
      }
      setState(prev => updateFromAnalysis(resData, prev ?? { pumlCode: "" }));
      if (resData.c1Context) setDiagram("c1", resData.c1Context);
      if (resData.c2Containers) setDiagram("c2", resData.c2Containers);
      const c3Clear: C4Tab[] = ["c3", "deploy", "sequence", "er", "api"];
      for (const t of c3Clear) setDiagram(t, { pumlCode: "", summary: "" });
      setIsRendering(true);
      const svg = resData.pumlCode ? await renderPuml(resData.pumlCode, theme) : "";
      setBackendSvg(svg);
      setIsRendering(false);
      setSelectedNormId(extractNormId(resData.pumlCode || ""));
      setActiveC4Tab("c1");
      saveCurrentProjectData();
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      console.error("[handleRegenerateWithFeedback]", msg);
      setLoadingError(msg);
    } finally {
      setIsRegenerating(false);
    }
  }, [requirementsInput, updateFromAnalysis, renderPuml, theme, extractNormId, setState, setLoadingError, setDiagram, setBackendSvg, setSelectedNormId, setActiveC4Tab, loadingError, buildRegenPrompt, saveCurrentProjectData, activeTabProjectId]);

  const handleRegenerate = useCallback(async (techMappings: TechMapping[], feedback?: string) => {
    setIsRegenerating(true);
    try {
      const resData = await apiReAnalyze(buildRegenPrompt(requirementsInput, feedback, loadingError, null, false), techMappings, activeTabProjectId ?? undefined);
      if (!resData) {
        setLoadingError("Пустой ответ от сервера");
        setIsRegenerating(false);
        return;
      }
      setState(prev => updateFromAnalysis(resData, prev ?? { pumlCode: "" }));

      if (resData.c1Context) setDiagram("c1", resData.c1Context);
      if (resData.c2Containers) setDiagram("c2", resData.c2Containers);

      setIsRendering(true);
      const svg = resData.pumlCode ? await renderPuml(resData.pumlCode, theme) : "";
      setBackendSvg(svg);
      setIsRendering(false);
      setSelectedNormId(extractNormId(resData.pumlCode || ""));
      saveCurrentProjectData();
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      console.error("[handleRegenerate]", msg);
      setLoadingError(msg);
    } finally {
      setIsRegenerating(false);
    }
  }, [requirementsInput, updateFromAnalysis, renderPuml, theme, extractNormId, setState, setLoadingError, setDiagram, activeTabProjectId, loadingError, buildRegenPrompt, saveCurrentProjectData]);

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
    try {
      const svg = await renderPuml(result.pumlCode, theme);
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
      const svg2 = await renderPuml(rep.pumlCode, theme);
      return { diagram: rep, svg: svg2 };
    }
  }, [renderPuml, theme, activeTabProjectId]);

  const handleRollbackTab = useCallback((tab: C4Tab) => {
    const prev = prevDiagrams[tab];
    if (!prev) return;
    setDiagram(tab, prev);
    setRenderErrors(s => ({ ...s, [tab]: null }));
    delete failedResults.current[tab];
    if (tab === "api") {
      setSwaggerErrors(null);
      saveCurrentProjectData({ apiDiagram: prev });
      return;
    }
    setIsRendering(true);
    renderPuml(prev.pumlCode || "", theme)
      .then((svg) => { setBackendSvg(svg); setIsRendering(false); })
      .catch(() => setIsRendering(false));
    saveCurrentProjectData();
  }, [prevDiagrams, setDiagram, renderPuml, theme, saveCurrentProjectData]);

  const handleRegenerateTab = useCallback(async (tab: C4Tab, feedback?: string) => {
    setIsRegenerating(true);
    setLoadingError(null);
    setBackendSvg("");
    try {
      const context = diagrams.c1?.pumlCode || diagrams.c2?.pumlCode || "";
      // Ручной repair: есть неупавший результат или ошибка рендера —
      // чиним его (плюс фидбек), а не генерируем с нуля.
      const failed = failedResults.current[tab];
      const tabError = renderErrors[tab];
      if ((failed?.pumlCode || tabError) && tab !== "api") {
        const base = failed?.pumlCode ?? diagrams[tab]?.pumlCode ?? "";
        const parts = [requirementsInput];
        if (feedback && feedback.trim()) parts.push(`Фидбек пользователя:\n${feedback}`);
        const rep = await fetchDiagram(tab, parts.join("\n\n"), {
          projectId: activeTabProjectId ?? undefined,
          mode: "repair",
          currentCode: base,
          renderError: tabError ?? "ручной запрос исправления",
        });
        const done = await renderOrRepair(tab, rep, requirementsInput);
        setPrevDiagrams(prev => ({ ...prev, [tab]: diagrams[tab] }));
        delete failedResults.current[tab];
        setRenderErrors(s => ({ ...s, [tab]: null }));
        setDiagram(tab, done.diagram);
        setBackendSvg(done.svg);
        saveCurrentProjectData();
        return;
      }
      if (tab === "api" && (tabError || failed || swaggerErrors)) {
        const curSpec = failed?.openapiSpec
          ?? diagramsRef.current.api?.openapiSpec
          ?? "";
        const rep = await fetchDiagram(tab, requirementsInput, {
          projectId: activeTabProjectId ?? undefined,
          mode: "repair",
          currentSpec: curSpec,
          validationErrors: swaggerErrors ?? tabError ?? "ручной запрос исправления",
        });
        const spec = extractOpenApiSpec(rep);
        if (!spec) throw new Error("Починка спеки не дала OpenAPI — повторите");
        const nextApi: C4Diagram = { ...rep, openapiSpec: spec, pumlCode: "" };
        diagramsRef.current = { ...diagramsRef.current, api: nextApi };
        setPrevDiagrams(prev => ({ ...prev, [tab]: diagrams[tab] }));
        delete failedResults.current[tab];
        setRenderErrors(s => ({ ...s, [tab]: null }));
        setDiagram("api", nextApi);
        setSwaggerErrors(null);
        saveCurrentProjectData({ apiDiagram: nextApi });
        return;
      }
      const prompt = buildRegenPrompt(
        requirementsInput, feedback, loadingError, swaggerErrors,
        tab === "api",
        tab === "api" ? diagramsRef.current.api?.openapiSpec : undefined
      );
      const result = await fetchDiagram(tab, prompt, context, activeTabProjectId ?? undefined);
      if (tab === "api") {
        // Для API-вкладки контент — это OpenAPI YAML (openapiSpec), а не PlantUML:
        // renderPuml не вызываем, «Пустой ответ» не показываем, если спека пришла.
        // Защитно извлекаем YAML из pumlCode — модели иногда кладут его туда.
        const spec = extractOpenApiSpec(result);
        if (!spec) {
          setLoadingError("ИИ не вернул OpenAPI-спецификацию (получен PlantUML или пустой ответ) — повторите генерацию");
          return;
        }
        // Синхронно обновляем ref перед сохранением: saveCurrentProjectData читает
        // diagramsRef.current.api, а setState асинхронный — иначе в БД запишется
        // старая спека (заглушка) и вернётся после перезагрузки страницы.
        const nextApi: C4Diagram = { ...result, openapiSpec: spec, pumlCode: "" };
        diagramsRef.current = { ...diagramsRef.current, api: nextApi };
        setDiagram("api", nextApi);
        setSwaggerErrors(null); // ошибки валидации прошлой спеки больше не актуальны
        saveCurrentProjectData({ apiDiagram: nextApi });
        return;
      }
      setIsRendering(true);
      try {
        const done = await renderOrRepair(tab, result, prompt);
        setPrevDiagrams(prev => ({ ...prev, [tab]: diagrams[tab] }));
        delete failedResults.current[tab];
        setRenderErrors(s => ({ ...s, [tab]: null }));
        setDiagram(tab, done.diagram);
        setBackendSvg(done.svg);
        saveCurrentProjectData();
      } catch (renderErr) {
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
  }, [diagrams, requirementsInput, theme, setDiagram, renderPuml, setBackendSvg, setLoadingError, setSwaggerErrors, activeTabProjectId, loadingError, swaggerErrors, buildRegenPrompt, saveCurrentProjectData, renderOrRepair]);

  const handleC4TabChange = useCallback(async (tab: C4Tab) => {
    setActiveC4Tab(tab);

    // If it's C3+ and not yet loaded, generate on-demand.
    // Пустая диаграмма (без pumlCode и openapiSpec) считается несгенерированной —
    // после фидбек-перегенерации вкладка должна сгенерироваться заново.
    const c4OnDemand: C4Tab[] = ["c3", "deploy", "sequence", "er", "api"];
    const existing = diagrams[tab];
    const hasContent = !!existing && (!!existing.pumlCode || !!existing.openapiSpec);
    if (c4OnDemand.includes(tab) && !hasContent && !generatingTabs.has(tab)) {
      setGeneratingTabs(prev => new Set(prev).add(tab));
      try {
        const context = diagrams.c1?.pumlCode || diagrams.c2?.pumlCode || "";
        const result = await fetchDiagram(tab, requirementsInput, context, activeTabProjectId ?? undefined);
        try {
          const done = await renderOrRepair(tab, result, requirementsInput);
          delete failedResults.current[tab];
          setRenderErrors(s => ({ ...s, [tab]: null }));
          if (tab === "api") {
            const nextApi: C4Diagram = { ...done.diagram, openapiSpec: done.diagram.openapiSpec, pumlCode: "" };
            diagramsRef.current = { ...diagramsRef.current, api: nextApi };
            setDiagram(tab, nextApi);
            setSwaggerErrors(null);
            saveCurrentProjectData({ apiDiagram: nextApi });
          } else {
            setDiagram(tab, done.diagram);
            setBackendSvg(done.svg);
            saveCurrentProjectData();
          }
        } catch (renderErr) {
          const msg = renderErr instanceof Error ? renderErr.message : String(renderErr);
          failedResults.current[tab] = result;
          setRenderErrors(s => ({ ...s, [tab]: msg }));
          setLoadingError(`Ошибка генерации ${tab}: ${msg} (авто-починка не удалась — нажмите «Исправить»)`);
        }
      } catch (err: unknown) {
        const msg = err instanceof Error ? err.message : String(err);
        console.error("[handleC4TabChange]", tab, msg);
        setLoadingError(`Ошибка генерации ${tab}: ${msg}`);
      } finally {
        setGeneratingTabs(prev => { const n = new Set(prev); n.delete(tab); return n; });
      }
    }
  }, [diagrams, requirementsInput, setDiagram, setLoadingError, activeTabProjectId, saveCurrentProjectData, generatingTabs, renderOrRepair]);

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

  const handleOpenAgent = useCallback(() => {
    setActiveSection("agents");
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
      }}
      actions={{
        onSetActiveC4Tab: handleC4TabChange,
        onSetBackendSvg: setBackendSvg, onSetPumlCode: setPumlCode,
        onSetDiagram: setDiagram,
        onRegenerateTab: handleRegenerateTab,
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
            activeSection, dashboardTab, projectId: activeTabProjectId ?? "", requirementsInput,
            isProductView, showHelp, isRegenerating,
            isSlidesOpen, currentSlideIdx,
            copiedRecipe, hasWorkingProvider: !!activeProvider,
            activeProvider, activeModel, aiLoading,
            renderError: loadingError,
            swaggerErrors,
          }}
          actions={{
            onSetActiveSection: setActiveSection,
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
          }}
        >
          <DashboardPage projectName={projectName} />
          {openProjects.length > 0 && (
            <ProjectTabs
              projects={openProjects.map(p => ({ id: p.id, author: p.projectName, requirements: p.requirements }))}
              activeProjectId={activeTabProjectId ?? ""}
              onSwitch={(id) => navigate(`/p/${id}`)}
              onClose={handleCloseProject}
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
          element={
            <LandingPage
              requirementsInput={requirementsInput}
              onRequirementsChange={setRequirementsInput}
              onAnalyze={() => navigate("/provider-select")}
              onOpenAgent={handleOpenAgent}
              projectName={projectName}
              onProjectNameChange={storeProjectName}
              onOpenProjects={handleOpenProjects}
              architectName={architectName}
              onArchitectNameChange={storeArchitectName}
            />
          }
        />

        <Route
          path="/provider-select"
          element={
            requirementsInput.trim() ? (
              <ProviderSelectPage
                requirementsInput={requirementsInput}
                onStartAnalysis={(providerName) => triggerAnalysis(requirementsInput, providerName)}
                onBack={() => navigate("/")}
              />
            ) : (
              <Navigate to="/" replace />
            )
          }
        />

        <Route
          path="/projects"
          element={
            <div className="h-dvh flex flex-col items-center px-6 pt-20 pb-6 relative overflow-hidden">
              <div className="absolute top-6 left-6 z-10">
                <button
                  onClick={() => navigate("/")}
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
              />
            ) : (
              <Navigate to="/" replace />
            )
          }
        />

        <Route path="/friction" element={<FrictionPage onBack={() => navigate(-1)} />} />

        <Route path="/workspace" element={dashboard} />

        <Route
          path="/p/:id"
          element={<ProjectRoute ensure={ensureProjectActive}>{dashboard}</ProjectRoute>}
        />

        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </div>
  );
}
