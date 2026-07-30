import { useState } from "react";
import { Header } from "../components/Header";
import { DiagramEditor } from "../components/DiagramEditor";
import { SVGCanvas } from "../components/SVGCanvas";
import { SwaggerEditorPane } from "../components/SwaggerEditorPane";
import { PresentationModal } from "../components/PresentationModal";
import { Footer } from "../components/Footer";
import { RiskPanel } from "../components/RiskPanel";
import { Layers, Cpu, Calculator, PanelRightClose, PanelRightOpen, FolderOpen, Settings as SettingsIcon, Bot, TestTube, FileText, ExternalLink, Wrench, Link as LinkIcon } from "lucide-react";
import { useUIState, useUIActions } from "../context/DashboardContext";
import { useDiagramState, useDiagramActions } from "../context/DiagramContext";
import { useNormsState, useNormsActions } from "../context/NormsContext";
import type { C4Tab } from "../types";
import { WBSTreeEditor } from "../components/wbs/WBSTreeEditor";
import { GpuCalcPage } from "./GpuCalcPage";
import { AgentPage } from "./AgentPage";
import { NormsPage } from "./NormsPage";
import { SkillsPage } from "./SkillsPage";
import { MCPPage } from "./MCPPage";
import { ProviderSelectPage } from "./ProviderSelectPage";
import { useTheme } from "../context/ThemeContext";

const C4_TABS: { id: C4Tab; label: string; description: string }[] = [
  { id: "c1", label: "C1", description: "System Context" },
  { id: "c2", label: "C2", description: "Containers" },
  { id: "c3", label: "C3", description: "Components" },
  { id: "deploy", label: "Deploy", description: "Deployment" },
  { id: "sequence", label: "Seq", description: "Sequence" },
  { id: "er", label: "ER", description: "Data Model" },
  { id: "api", label: "API", description: "API Map" },
];

const C4_DESC: Record<C4Tab, string> = {
  "c1": "System Context — границы системы, внешние акторы, интеграции",
  "c2": "Containers — приложения, БД, очереди, кэши, порты",
  "c3": "Components — внутренняя структура ключевого контейнера",
  "deploy": "Deploy — топология развертывания, AZ, ноды, поды",
  "sequence": "Sequence — диаграмма последовательности сквозного сценария",
  "er": "ER — реляционная структура таблиц и связей",
  "api": "API Map — дерево эндпоинтов REST/gRPC",
};

interface DashboardPageProps {
  projectName?: string;
}

export function DashboardPage({ projectName }: DashboardPageProps) {
  const s = { ...useUIState(), ...useDiagramState(), ...useNormsState() };
  const a = { ...useUIActions(), ...useDiagramActions(), ...useNormsActions() };
  const { theme } = useTheme();
  const presentationSlides = s.presentationSlides ?? [];
  const [isCodeCollapsed, setIsCodeCollapsed] = useState(false);

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <Header
        recognizedNorms={s.recognizedNorms}
        isProductView={s.isProductView}
        onOpenSlides={() => {
          a.onSetCurrentSlideIdx(0);
          a.onSetIsSlidesOpen(true);
        }}
        onGoToLanding={a.onGoToLanding}
      />

      <div className="flex flex-col border-b border-panel bg-panel/80">
        <div className="flex gap-1 px-4">
          <button
            onClick={() => a.onSetActiveSection("architecture")}
            className={`px-5 py-3 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 flex items-center gap-1.5 ${
              s.activeSection === "architecture"
                ? "border-cyan-400 text-cyan-300 bg-cyan-950/20"
                : "border-transparent text-secondary hover:text-primary"
            }`}
          >
            <Layers className="w-3.5 h-3.5" />
            Архитектура
          </button>
          <button
            onClick={() => a.onSetActiveSection("agents")}
            className={`px-5 py-3 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 flex items-center gap-1.5 ${
              s.activeSection === "agents"
                ? "border-purple-400 text-purple-300 bg-purple-950/20"
                : "border-transparent text-secondary hover:text-primary"
            }`}
          >
            <Bot className="w-3.5 h-3.5" />
            Агенты
          </button>
          <button
            onClick={() => a.onSetActiveSection("gpucalc")}
            className={`px-5 py-3 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 flex items-center gap-1.5 ${
              s.activeSection === "gpucalc"
                ? "border-emerald-400 text-emerald-300 bg-emerald-950/20"
                : "border-transparent text-secondary hover:text-primary"
            }`}
          >
            <Calculator className="w-3.5 h-3.5" />
            GPU калькулятор
          </button>
          <button
            onClick={() => a.onSetActiveSection("providers")}
            className={`px-5 py-3 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 flex items-center gap-1.5 ${
              s.activeSection === "providers"
                ? "border-cyan-400 text-cyan-300 bg-cyan-950/20"
                : "border-transparent text-secondary hover:text-primary"
            }`}
          >
            <Cpu className="w-3.5 h-3.5" />
            Providers
          </button>
          <button
            onClick={() => a.onSetActiveSection("norms")}
            className={`px-5 py-3 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 flex items-center gap-1.5 ${
              s.activeSection === "norms"
                ? "border-amber-400 text-amber-300 bg-amber-950/20"
                : "border-transparent text-secondary hover:text-primary"
            }`}
          >
            <FileText className="w-3.5 h-3.5" />
            Нормативы
          </button>
          <button
            onClick={() => a.onSetActiveSection("skills")}
            className={`px-5 py-3 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 flex items-center gap-1.5 ${
              s.activeSection === "skills"
                ? "border-amber-400 text-amber-300 bg-amber-950/20"
                : "border-transparent text-secondary hover:text-primary"
            }`}
          >
            <Wrench className="w-3.5 h-3.5" />
            Skills
          </button>
          <button
            onClick={() => a.onSetActiveSection("mcp")}
            className={`px-5 py-3 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 flex items-center gap-1.5 ${
              s.activeSection === "mcp"
                ? "border-cyan-400 text-cyan-300 bg-cyan-950/20"
                : "border-transparent text-secondary hover:text-primary"
            }`}
          >
            <LinkIcon className="w-3.5 h-3.5" />
            MCP
          </button>
          <button
            onClick={() => a.onSetActiveSection("tests")}
            className={`px-5 py-3 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 flex items-center gap-1.5 ${
              s.activeSection === "tests"
                ? "border-emerald-400 text-emerald-300 bg-emerald-950/20"
                : "border-transparent text-secondary hover:text-primary"
            }`}
          >
            <TestTube className="w-3.5 h-3.5" />
            Тесты
          </button>
          <button
            onClick={a.onGoToProjects}
            className="px-5 py-3 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 border-transparent text-secondary hover:text-accent flex items-center gap-1.5"
            title="Открыть список проектов"
          >
            <FolderOpen className="w-3.5 h-3.5" /> Проекты
          </button>
          <button
            onClick={a.onGoToLanding}
            className="px-5 py-3 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 border-transparent text-secondary hover:text-accent flex items-center gap-1.5"
          >
            <ExternalLink className="w-3.5 h-3.5" /> Изменить требования
          </button>
          <button
            onClick={a.onOpenFriction}
            className="px-5 py-3 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 border-transparent text-secondary hover:text-cyan-300 flex items-center gap-1.5"
            title="Enterprise Friction Matrix"
          >
            <SettingsIcon className="w-3.5 h-3.5" />
            Friction
          </button>
        </div>

        {s.activeSection === "architecture" && (
          <div className="flex flex-col gap-1 px-4 pt-1.5 pb-1.5">
            <div className="flex gap-1">
            {C4_TABS.map((tab) => {
              const isLoaded = tab.id === "c1" || tab.id === "c2" || !!s.diagrams[tab.id];
              const isActive = s.activeC4Tab === tab.id;
              return (
                <button
                  key={tab.id}
                  onClick={() => a.onSetActiveC4Tab(tab.id)}
                  title={tab.description}
                  className={`px-3 py-1.5 text-[10px] font-mono rounded transition-colors ${
                    isActive
                      ? "accent-bg text-accent border border-accent/30"
                      : isLoaded
                        ? "text-secondary hover:text-accent border border-transparent hover:border-border-color"
                        : "text-muted border border-dashed border-panel hover:border-border-color hover:text-secondary"
                  }`}
                >
                  {s.generatingTabs.has(tab.id) ? "◌" : tab.label}
                </button>
              );
            })}
            </div>
            <div className="text-[10px] font-mono text-muted">
              {s.activeC4Tab === "c1" && "C1 — System Context: система и её внешние зависимости."}
              {s.activeC4Tab === "c2" && "C2 — Container: высокоуровневые модули/сервисы."}
              {s.activeC4Tab === "deploy" && "Deployment: физическое развёртывание (ноды, окружения)."}
              {s.activeC4Tab === "sequence" && "Sequence: временной поток взаимодействия между компонентами."}
              {s.activeC4Tab === "er" && "ER: сущности и связи между ними."}
              {s.activeC4Tab === "api" && "API: контракты внешних интеграций."}
            </div>
          </div>
        )}
      </div>

      {s.activeSection === "architecture" && (
        <div className="flex gap-0 border-b border-panel bg-panel/40 px-4">
          {(["schema", "wbs", "bdd", "risks"] as const).map((tab) => (
            <button
              key={tab}
              onClick={() => a.onSetDashboardTab(tab)}
              className={`px-5 py-2.5 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 ${
                s.dashboardTab === tab
                  ? "border-cyan-400 text-cyan-300 bg-cyan-950/20"
                  : "border-transparent text-secondary hover:text-primary"
              }`}
            >
              {tab === "schema" ? "Схема" : tab === "wbs" ? "WBS" : tab === "bdd" ? "BDD-тест" : "Риски"}
            </button>
          ))}
          {s.activeC4Tab && (
            <div className="flex items-center px-2 text-[8px] font-mono text-muted">
              <Cpu className="w-2.5 h-2.5 mr-1" />
              {C4_DESC[s.activeC4Tab]}
            </div>
          )}
        </div>
      )}

      <main className="flex-1 overflow-y-auto min-h-0 bg-page">
        {s.activeSection === "architecture" && s.dashboardTab === "schema" && (
              <div className="h-full flex min-h-0">
            {!isCodeCollapsed && (
              <div className="flex flex-col border-r border-panel/80 min-w-[0] w-2/5 max-w-[50%] overflow-y-auto">
                <div className="h-7 bg-panel/90 border-b border-subtle flex items-center px-4 flex-shrink-0">
                  <Layers className="w-3 h-3 text-cyan-400 mr-2" />
                  <span className="text-[9px] font-mono text-secondary uppercase tracking-wider">PUML Editor — {s.activeC4Tab?.toUpperCase()}</span>
                </div>
                <DiagramEditor
                  code={s.pumlCode}
                  onCodeChange={(c) => {
                    const d = s.diagrams[s.activeC4Tab];
                    a.onSetDiagram(s.activeC4Tab, { ...d, pumlCode: c, summary: d?.summary || "" });
                  }}
                />
              </div>
            )}
            <div
              onClick={() => setIsCodeCollapsed(!isCodeCollapsed)}
              className="flex-shrink-0 w-3 bg-panel/80 border-l border-r border-panel/80 cursor-pointer flex items-center justify-center hover:bg-elevated/80 transition-colors"
              title={isCodeCollapsed ? "Показать редактор кода" : "Скрыть редактор кода"}
            >
              <div className="text-muted hover:text-cyan-400 transition-colors">
                {isCodeCollapsed ? <PanelRightOpen className="w-3 h-3" /> : <PanelRightClose className="w-3 h-3" />}
              </div>
            </div>
            {s.activeC4Tab === "api" && s.pumlCode ? (
              <div className="flex-1 min-h-[300px]">
                <SwaggerEditorPane spec={s.pumlCode} theme={theme} />
              </div>
            ) : (
              <SVGCanvas
                backendSvg={s.backendSvg}
                activeC4Tab={s.activeC4Tab}
                renderError={s.renderError}
                onRegenerateFeedback={a.onRegenerateFeedback}
                onRegenerateTab={a.onRegenerateTab}
                isRegenerating={s.isRegenerating}
                isRendering={s.isRendering}
              />
            )}
          </div>
        )}

        {s.activeSection === "architecture" && s.dashboardTab === "wbs" && (
          <div className="h-full">
            <WBSTreeEditor projectId={s.projectId} projectName={projectName} />
          </div>
        )}

        {s.activeSection === "architecture" && s.dashboardTab === "risks" && (
          <div className="h-full">
            <RiskPanel
              risks={s.risks}
              unrecognizedTech={s.unrecognizedTech}
              onRegenerate={a.onRegenerate}
              isRegenerating={s.isRegenerating}
            />
          </div>
        )}

        {s.activeSection === "architecture" && s.dashboardTab === "bdd" && (
          <div className="p-6 w-full">
            <div className="mb-4">
              <h2 className="text-sm font-bold text-primary font-mono">BDD-верификация норматива</h2>
              <p className="text-[10px] text-secondary font-mono mt-1">
                Выбран: {s.activeSelectedNorm.id} — {s.activeSelectedNorm.title}
              </p>
            </div>

            <div className="p-4 bg-panel border border-subtle rounded-lg font-mono text-xs mb-4">
              <span className="text-secondary uppercase tracking-widest text-[9px]">Сценарий:</span>
              <pre className="text-cyan-300/80 mt-2 p-3 bg-page rounded border border-subtle overflow-x-auto whitespace-pre-wrap leading-relaxed select-all">
                {s.activeSelectedNorm.bdd ?? "—"}
              </pre>
            </div>

            {s.bddLog.length > 0 && (
              <div className="p-3 border border-cyan-900/40 bg-panel rounded text-[10px] text-secondary flex flex-col gap-1 max-h-64 overflow-y-auto mb-4 leading-normal font-mono">
                {s.bddLog.map((logLine, idx) => (
                  <div key={idx} className={`${
                    logLine.includes("SUCCESS") ? "text-emerald-400 font-bold" :
                    logLine.includes("RESULT") ? "text-cyan-400" :
                    logLine.includes("INIT") ? "text-secondary" : "text-muted"
                  }`}>
                    {logLine}
                  </div>
                ))}
              </div>
            )}

            <button
              onClick={a.onRunBdd}
              disabled={s.bddRunning}
              className={`px-8 py-4 rounded-lg font-bold transition-all border font-mono text-sm ${
                s.bddRunning
                  ? "bg-elevated border-panel text-muted cursor-not-allowed"
                  : "bg-cyan-950 border-cyan-800/80 text-cyan-300 hover:bg-cyan-900 hover:border-cyan-700 hover:text-white"
              }`}
            >
              {s.bddRunning ? "Тестирование..." : "Запустить BDD-тест"}
            </button>
          </div>
        )}

        {s.activeSection === "gpucalc" && <GpuCalcPage />}

        {s.activeSection === "skills" && (
          <SkillsPage onBack={() => a.onSetActiveSection("agents")} />
        )}

        {s.activeSection === "mcp" && (
          <MCPPage onBack={() => a.onSetActiveSection("agents")} />
        )}

        {s.activeSection === "agents" && (
          <AgentPage
            onGoToArchitecture={() => a.onSetActiveSection("architecture")}
            onGoToLanding={a.onGoToLanding}
          />
        )}

        {s.activeSection === "providers" && (
          <ProviderSelectPage onBack={() => a.onSetActiveSection("agents")} onStartAnalysis={() => a.onSetActiveSection("agents")} />
        )}

        {s.activeSection === "norms" && (
          <NormsPage onBack={() => a.onSetActiveSection("architecture")} />
        )}

        {s.activeSection === "tests" && (
          <div className="flex items-center justify-center h-full text-muted text-xs font-mono">
            Тесты — в разработке
          </div>
        )}
      </main>

      <Footer
        recognizedNorms={s.recognizedNorms}
        analysisSummary={s.analysisSummary}
      />

      <PresentationModal
        isSlidesOpen={s.isSlidesOpen}
        slides={presentationSlides}
        currentSlideIdx={s.currentSlideIdx}
        totalTraditional={s.totalTraditional}
        totalVibecoding={s.totalVibecoding}
        savingsPercent={s.savingsPercent}
        speedMultiplier={s.speedMultiplier}
        onClose={() => a.onSetIsSlidesOpen(false)}
        onPrevSlide={() => a.onSetCurrentSlideIdx(Math.max(0, s.currentSlideIdx - 1))}
        onNextSlide={() => a.onSetCurrentSlideIdx(Math.min(Math.max(presentationSlides.length, 1) - 1, s.currentSlideIdx + 1))}
        onSelectSlide={a.onSelectSlide}
      />
    </div>
  );
}
