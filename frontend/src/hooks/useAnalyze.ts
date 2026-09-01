import { useState, useCallback } from "react";
import { renderPuml as apiRenderPuml } from "../services/api";
import { Slide, AnalysisData, RiskItem, NormItem, C4Diagram, C4Tab, WBSPhase, WBSEpic, WBSStory, WBSTask } from "../types";

interface AnalyzeState {
  pumlCode: string;
  analysisSummary: string;
  presentationSlides: Slide[];
  thoughts: string[];
  risks: RiskItem[];
  unrecognizedTech: string[];
  matchedTasks: NormItem[];
  recipeSteps: string[];
  bddScenario: string;
  wbsPhases: WBSPhase[];
  wbsEpics: WBSEpic[];
  wbsStories: WBSStory[];
  wbsTasks: WBSTask[];
  loadingError: string | null;
}

interface DiagramsMap {
  c1?: C4Diagram;
  c2?: C4Diagram;
  c3?: C4Diagram;
  deploy?: C4Diagram;
  sequence?: C4Diagram;
  er?: C4Diagram;
  api?: C4Diagram;
}

const DEFAULT_PUML_CODE = `@startuml
!include <C4/C4_Container>
LAYOUT_TOP_DOWN()

Person(employee, "Сотрудник", "Пользователь системы")
Person(admin, "Администратор", "Управляет системой")

System_Boundary(platform, "ArcSpace Platform") {
    Container(api_gw, "API Gateway", "Kong", "Маршрутизация запросов, авторизация")
    Container(auth_svc, "Auth Service", "Go / JWT", "Управление сессиями и токенами")
    Container(core, "Core Engine", "Go", "Бизнес-логика и оркестрация")
    Container(rag, "RAG Orchestrator", "Python / LangChain", "Генерация с дополнением контекста")
    ContainerDb(vector_db, "Vector DB", "pgvector / PostgreSQL 16", "Семантический поиск")
}

System_Ext(crm, "CRM System", "Внешняя CRM")
System_Ext(telephony, "Telephony System", "SIP-телефония")

Rel(employee, api_gw, "HTTPS запросы", "HTTPS")
Rel(admin, api_gw, "Управление", "HTTPS")
Rel(api_gw, auth_svc, "Валидация", "gRPC:50051")
Rel(api_gw, core, "Прокси-роутинг", "gRPC:50052")
Rel(core, rag, "Запрос контекста", "gRPC:50053")
Rel(rag, vector_db, "Семантический поиск", "SQL:5432")
Rel(core, crm, "Синхронизация", "REST API")
Rel(core, telephony, "SIPREC запись", "SIP")

SHOW_LEGEND()
@enduml
`;

export const useAnalyze = () => {
  const [state, setState] = useState<AnalyzeState>({
    pumlCode: DEFAULT_PUML_CODE,
    analysisSummary: "Архитектурный шаблон ArcSpace. Сконфигурирован по умолчанию. Отредактируйте требования, чтобы перестроить ИИ-контур.",
    presentationSlides: [
      {
        title: "Архитектура Системы ArcSpace",
        points: [
          "Комплексная защита периметра по стандартам SEC-OP",
          "Интеллектуальный поиск на базе семантического индекса pgvector",
          "Интегрированный роут-контроль и минимальное время отклика"
        ]
      },
      {
        title: "Экономическая эффективность замера часов",
        points: [
          "Традиционный ручной подход требует до 120 человеко-часов разработки",
          "Методика Vibecoding сокращает TTM в среднем на 88%",
          "Итоговое высвобождение ресурсов для проектирования новых фич"
        ]
      }
    ],
    thoughts: [
      "Сканирование структуры проекта и выявление технологических сущностей...",
      "Определение взаимосвязей между узлами и построение ориентированного дерева...",
      "Мэппинг обозреваемого контура на нормативы SEC-OP и RAG-OP...",
      "Инициализация ELK-рендерера и генерация WBS-ведомости..."
    ],
    risks: [],
    unrecognizedTech: [],
    matchedTasks: [],
    recipeSteps: [],
    bddScenario: "",
    wbsPhases: [],
    wbsEpics: [],
    wbsStories: [],
    wbsTasks: [],
    loadingError: null,
  });

  const [diagrams, setDiagrams] = useState<DiagramsMap>({});

  const updateFromAnalysis = useCallback((resData: AnalysisData | null | undefined, prev: AnalyzeState): AnalyzeState => {
    if (!resData) return prev;

    return {
      ...prev,
      pumlCode: resData.pumlCode || prev?.pumlCode || "",
      analysisSummary: resData.analysisSummary || prev?.analysisSummary || "",
      presentationSlides: resData.presentationSlides?.length ? resData.presentationSlides : (prev?.presentationSlides || []),
      thoughts: resData.thoughts?.length ? resData.thoughts : (prev?.thoughts || []),
      risks: resData.risks || [],
      unrecognizedTech: resData.unrecognizedTech || [],
      matchedTasks: resData.matchedTasks as NormItem[] || [],
      recipeSteps: resData.recipeSteps || [],
      bddScenario: resData.bddScenario || "",
      wbsPhases: resData.wbsPhases || [],
      wbsEpics: resData.wbsEpics || [],
      wbsStories: resData.wbsStories || [],
      wbsTasks: resData.wbsTasks || [],
    };
  }, []);

  // diagram === undefined (или пустая диаграмма без контента) — удаляет ключ:
  // вкладка снова считается «несгенерированной» и генерируется on-demand.
  const setDiagram = useCallback((tab: C4Tab, diagram?: C4Diagram) => {
    setDiagrams(prev => {
      const next = { ...prev };
      if (diagram && (diagram.pumlCode || diagram.openapiSpec || diagram.summary)) {
        next[tab] = diagram;
      } else {
        delete next[tab];
      }
      return next;
    });
  }, []);

  const renderPuml = useCallback(async (code: string, theme = 'dark'): Promise<string> => {
    try {
      const svg = await apiRenderPuml(code, theme);
      setState(prev => ({ ...prev, loadingError: null }));
      return svg;
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      console.error("[renderPuml] compilation failed", msg);
      setState(prev => ({ ...prev, loadingError: msg }));
    }
    return "";
  }, [setState]);

  const extractNormId = useCallback((code: string): string => {
    const re = /(?:Container|Component|System|ContainerDb|ContainerQueue|Person|System_Ext)\(\w+,\s*"([^"]*)",\s*"([^"]*)"(?:\s*,\s*"([^"]*)")?\)/g;
    let m;
    const ids: string[] = [];
    while ((m = re.exec(code || DEFAULT_PUML_CODE)) !== null) {
      const tech = m[3] || m[2];
      if (/^(SEC|RAG)-OP-\d+/.test(tech)) ids.push(tech);
    }
    return ids.length > 0 ? ids[0] : "SEC-OP-01";
  }, []);



  const safe = {
    get presentationSlides() { return state.presentationSlides ?? [] },
    get pumlCode() { return state.pumlCode ?? "" },
    get analysisSummary() { return state.analysisSummary ?? "" },
    get thoughts() { return state.thoughts ?? [] },
    get risks() { return state.risks ?? [] },
    get unrecognizedTech() { return state.unrecognizedTech ?? [] },
    get matchedTasks() { return state.matchedTasks ?? [] },
    get recipeSteps() { return state.recipeSteps ?? [] },
    get bddScenario() { return state.bddScenario ?? "" },
    get wbsPhases() { return state.wbsPhases ?? [] },
    get wbsEpics() { return state.wbsEpics ?? [] },
    get wbsStories() { return state.wbsStories ?? [] },
    get wbsTasks() { return state.wbsTasks ?? [] },
    get loadingError() { return state.loadingError ?? null },
  };

  return {
    state,
    safe,
    diagrams,
    setState,
    updateFromAnalysis,
    setDiagram,
    renderPuml,
    extractNormId,
    DEFAULT_PUML_CODE,
    setLoadingError: (msg: string | null) => setState(prev => ({ ...prev, loadingError: msg })),
    setPumlCode: (code: string) => setState(prev => ({ ...prev, pumlCode: code })),
    setThoughts: (thoughts: string[]) => setState(prev => ({ ...prev, thoughts })),
  };
};
