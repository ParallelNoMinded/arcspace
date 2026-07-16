import { useState } from "react";
import { Header } from "../components/Header";
import { D2Editor } from "../components/D2Editor";
import { SVGCanvas } from "../components/SVGCanvas";
import { NormativePanel } from "../components/NormativePanel";
import { WBSTreeView } from "../components/WBSTreeView";
import { PresentationModal } from "../components/PresentationModal";
import { Footer } from "../components/Footer";
import { RiskPanel } from "../components/RiskPanel";
import { Layers, Cpu, TestTube, PanelRightClose, PanelRightOpen } from "lucide-react";
import { useUIState, useUIActions } from "../context/DashboardContext";
import { useDiagramState, useDiagramActions } from "../context/DiagramContext";
import { useNormsState, useNormsActions } from "../context/NormsContext";
import type { C4Tab } from "../types";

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

export function DashboardPage() {
  const s = { ...useUIState(), ...useDiagramState(), ...useNormsState() };
  const a = { ...useUIActions(), ...useDiagramActions(), ...useNormsActions() };
  const presentationSlides = s.presentationSlides ?? [];
  const [isCodeCollapsed, setIsCodeCollapsed] = useState(false);

  return (
    <div className="flex-1 flex flex-col">
      <Header
        recognizedNorms={s.recognizedNorms}
        isProductView={s.isProductView}
        activeSection={s.activeSection}
        onExportCsv={() => {
          import("../utils/csvExport").then(m => m.exportCsvFile(s.recognizedNorms));
        }}
        onOpenSlides={() => {
          a.onSetCurrentSlideIdx(0);
          a.onSetIsSlidesOpen(true);
        }}
        onGoToLanding={a.onGoToLanding}
        onSetActiveSection={a.onSetActiveSection}
        aiStatus={{
          hasWorkingProvider: s.hasWorkingProvider,
          activeProvider: s.activeProvider ?? undefined,
          loading: s.aiLoading,
        }}
      />

      <div className="flex flex-col border-b border-panel bg-panel/80">
        <div className="flex gap-0 px-4">
          <button
            onClick={() => a.onSetActiveSection("architecture")}
            className={`px-4 py-2 text-[10px] font-mono uppercase tracking-wider transition-colors border-b-2 flex items-center gap-1.5 ${
              s.activeSection === "architecture"
                ? "border-cyan-400 text-cyan-300 bg-cyan-950/20"
                : "border-transparent text-secondary hover:text-primary"
            }`}
          >
            <Layers className="w-3 h-3" />
            Архитектура
          </button>
          <button
            onClick={() => a.onSetActiveSection("tests")}
            className={`px-4 py-2 text-[10px] font-mono uppercase tracking-wider transition-colors border-b-2 flex items-center gap-1.5 ${
              s.activeSection === "tests"
                ? "border-emerald-400 text-emerald-300 bg-emerald-950/20"
                : "border-transparent text-secondary hover:text-primary"
            }`}
          >
            <TestTube className="w-3 h-3" />
            Тесты
          </button>
          <div className="flex-1" />
          <button
            onClick={a.onGoToLanding}
            className="px-3 py-2 text-[10px] font-mono text-muted hover:text-accent transition-colors"
          >
            ← Изменить требования
          </button>
        </div>

        {s.activeSection === "architecture" && (
          <div className="flex flex-col gap-1 px-4 pb-1.5">
            <div className="flex gap-1">
            {C4_TABS.map((tab) => {
              const isLoaded = tab.id === "c1" || tab.id === "c2" || !!s.diagrams[tab.id];
              const isActive = s.activeC4Tab === tab.id;
              return (
                <button
                  key={tab.id}
                  onClick={() => a.onSetActiveC4Tab(tab.id)}
                  title={tab.description}
                  className={`px-2.5 py-1 text-[9px] font-mono rounded transition-colors ${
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
              {s.activeC4Tab === "c3" && "C3 — Component: внутренняя структура каждого контейнера."}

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
              className={`px-4 py-2 text-[10px] font-mono uppercase tracking-wider transition-colors border-b-2 ${
                s.dashboardTab === tab
                  ? "border-cyan-400 text-cyan-300 bg-cyan-950/20"
                  : "border-transparent text-secondary hover:text-primary"
              }`}
            >
              {tab === "schema" ? "Схема" : tab === "wbs" ? "WBS" : tab === "bdd" ? "BDD-тест" : "Риски"}
            </button>
          ))}
          <div className="flex-1" />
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
          <div className="h-full flex overflow-auto">
            {!isCodeCollapsed && (
              <div className="flex flex-col border-r border-panel/80 min-w-[320px] w-2/5 max-w-[50%]">
                <div className="h-7 bg-panel/90 border-b border-subtle flex items-center px-4">
                  <Layers className="w-3 h-3 text-cyan-400 mr-2" />
                  <span className="text-[9px] font-mono text-secondary uppercase tracking-wider">D2 Editor — {s.activeC4Tab?.toUpperCase()}</span>
                </div>
                <D2Editor
                  d2Code={s.d2Code}
                  onCodeChange={(c) => a.onSetD2Code(c)}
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
            <SVGCanvas
              layoutNodes={s.layoutNodes}
              nodesLookup={s.nodesLookup}
              parsedGraphEdges={s.parsedGraphEdges}
              isProductView={s.isProductView}
              draggingNodeId={s.draggingNodeId}
              selectedNormId={s.selectedNormId}
              activeSelectedNorm={s.activeSelectedNorm}
              showHelp={s.showHelp}
              svgContainerRef={s.svgContainerRef}
              onNodeMouseDown={a.onNodeMouseDown}
              onSVGMouseMove={a.onSVGMouseMove}
              onSVGMouseUpOrLeave={a.onSVGMouseUpOrLeave}
              onSelectNode={(tech) => a.onSetSelectedNormId(tech)}
              onToggleHelp={() => a.onSetShowHelp(!s.showHelp)}
              onCloseHelp={() => a.onSetShowHelp(false)}
              backendSvg={s.backendSvg}
              onRegenerateFeedback={a.onRegenerateFeedback}
              isRegenerating={s.isRegenerating}
            />
          </div>
        )}

        {s.activeSection === "architecture" && s.dashboardTab === "wbs" && (
          <>
          <div className="xl:col-span-5 bg-page overflow-y-auto p-4">
            <WBSTreeView epics={s.epics} stories={s.stories} tasks={s.tasks} />
          </div>
          <NormativePanel
            recognizedNorms={s.recognizedNorms}
            isDbLoading={s.isDbLoading}
            selectedNormId={s.selectedNormId}
            activeSelectedNorm={s.activeSelectedNorm}
            totalTraditional={s.totalTraditional}
            totalVibecoding={s.totalVibecoding}
            savingsPercent={s.savingsPercent}
            speedMultiplier={s.speedMultiplier}
            bddRunning={s.bddRunning}
            bddLog={s.bddLog}
            copiedRecipe={s.copiedRecipe}
            onSelectNorm={(id) => a.onSetSelectedNormId(id)}
            onRunBdd={a.onRunBdd}
            onCopyRecipe={a.onCopyRecipe}
          />
          </>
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
                {s.activeSelectedNorm.bdd}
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
              className={`px-6 py-3 rounded-lg font-semibold transition-all border font-mono text-xs ${
                s.bddRunning
                  ? "bg-elevated border-panel text-muted cursor-not-allowed"
                  : "bg-cyan-950 border-cyan-800/80 text-cyan-300 hover:bg-cyan-900 hover:border-cyan-700 hover:text-white"
              }`}
            >
              {s.bddRunning ? "Тестирование..." : "Запустить BDD-тест"}
            </button>
          </div>
        )}

        {s.activeSection === "tests" && (
          <div className="p-6 w-full">
            <h2 className="text-sm font-bold text-primary font-mono mb-4">Тестирование</h2>
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div className="p-4 bg-panel border border-subtle rounded-lg">
                <h3 className="text-xs font-mono text-secondary mb-2">BDD-тестирование нормативов</h3>
                <p className="text-[10px] text-muted font-mono mb-3">
                  Проверка соответствия архитектуры нормативным требованиям через BDD-сценарии.
                  Перейдите на вкладку "Архитектура → BDD-тест" для запуска.
                </p>
                <button
                  onClick={() => { a.onSetActiveSection("architecture"); a.onSetDashboardTab("bdd"); }}
                  className="px-3 py-1.5 text-[10px] font-mono text-cyan-400 border border-cyan-800/40 rounded hover:bg-cyan-950/30 transition-colors"
                >
                  Перейти к BDD
                </button>
              </div>
              <div className="p-4 bg-panel border border-subtle rounded-lg">
                <h3 className="text-xs font-mono text-secondary mb-2">Performance & Load Testing</h3>
                <p className="text-[10px] text-muted font-mono">
                  Нагрузочное тестирование API через Locust. (Планируется)
                </p>
              </div>
            </div>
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
