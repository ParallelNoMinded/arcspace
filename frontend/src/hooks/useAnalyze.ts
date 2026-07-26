import { useState, useCallback } from "react";
import { renderPuml as apiRenderPuml } from "../services/api";
import { Slide, AnalysisData, RiskItem, NormItem, C4Diagram, C4Tab } from "../types";

interface AnalyzeState {
  pumlCode: string;
  analysisSummary: string;
  presentationSlides: Slide[];
  thoughts: string[];
  risks: RiskItem[];
  unrecognizedTech: string[];
  matchedTasks: NormItem[];
  bddScenario: string;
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

const DEFAULT_PUML_CODE = `direction: right

# Акторы
Client: "Client (Voice User)" { shape: person }
Operator: "Operator (КЦ)" { shape: person }
Employee: "Employee (Examinee)" { shape: person }
Supervisor: "Supervisor (Analyst)" { shape: person }
Admin: "Admin (IT)" { shape: person }

# Внешние системы
Telephony: "Telephony System (Asterisk, Cisco, Avaya)" { shape: cloud }
CRM: "CRM System" { shape: cloud }
ERP: "ERP System" { shape: cloud }
ASR_TTS: "ASR/TTS Provider (Yandex Cloud)" { shape: cloud }

# Хранилища
PostgreSQL: "PostgreSQL Database" { shape: cylinder }
Redis: "Redis Cache" { shape: cylinder }
Qdrant: "Qdrant Vector Database" { shape: cylinder }
S3: "S3-compatible Storage" { shape: cylinder }

# Вложенный контейнер (правильный D2-синтаксис)
enterprise_boundary: "AI Voice & Contact Center (МИОЗ)" {
  VoiceBot: "Voice Bot" { shape: package technology: "SEC-OP-02" }
  AgentAssist: "Agent Assist (Суфлер)" { shape: package technology: "SEC-OP-01" }
}

# Связи
VoiceBot -> PostgreSQL: "SQL"
VoiceBot -> Redis: "Redis"
VoiceBot -> Qdrant: "API"
VoiceBot -> CRM: "REST API"
VoiceBot -> ERP: "REST API"
VoiceBot -> Telephony: "SIPREC"
VoiceBot -> ASR_TTS: "API"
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
    bddScenario: "",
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
      bddScenario: resData.bddScenario || "",
    };
  }, []);

  const setDiagram = useCallback((tab: C4Tab, diagram: C4Diagram) => {
    setDiagrams(prev => ({ ...prev, [tab]: diagram }));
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
    get bddScenario() { return state.bddScenario ?? "" },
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
