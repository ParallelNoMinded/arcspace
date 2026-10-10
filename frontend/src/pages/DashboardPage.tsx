import { useMemo, useState } from "react";
import { Header } from "../components/Header";
import { DiagramEditor } from "../components/DiagramEditor";
import { SVGCanvas } from "../components/SVGCanvas";
import { SwaggerEditorPane } from "../components/SwaggerEditorPane";
import { PresentationModal } from "../components/PresentationModal";
import { Footer } from "../components/Footer";
import { RiskPanel } from "../components/RiskPanel";
import { NormRiskPanel, usePendingNormRiskCount } from "../components/NormRiskPanel";
import { RegenerateModal } from "../components/RegenerateModal";
import { EditableProjectTitle } from "../components/EditableProjectTitle";
import { Layers, Cpu, Calculator, PanelRightClose, PanelRightOpen, FolderOpen, Settings as SettingsIcon, Bot, FileText, ExternalLink, Wrench, Link as LinkIcon, MessageSquare, RefreshCw, Activity, Gauge, ShieldCheck, GraduationCap, ListTree, AlertTriangle, Users, KeyRound, BookOpen } from "lucide-react";
import { useUIState, useUIActions } from "../context/DashboardContext";
import { useDiagramState, useDiagramActions } from "../context/DiagramContext";
import { useNormsState, useNormsActions } from "../context/NormsContext";
import type { C4Tab } from "../types";
import type { Slide } from "../types";
import { WBSEditor } from "../components/wbs/WBSEditor";
import { GpuCalcPage } from "./GpuCalcPage";
import { CalibrationPage } from "./CalibrationPage";
import { AgentPage } from "./AgentPage";
import { AgentChatProvider } from "../context/AgentChatContext";
import { NormsPage } from "./NormsPage";
import { SkillsPage } from "./SkillsPage";
import { MonitoringPage, type MonitorTab } from "./MonitoringPage";
import { MCPPage } from "./MCPPage";
import { ClaudeMdPage } from "./ClaudeMdPage";
import { ProviderSelectPage } from "./ProviderSelectPage";
import { AdminVaultPage } from "./AdminVaultPage";
import { AccessModal } from "../components/AccessModal";
import { PrdModal } from "../components/PrdModal";
import { NavDropdown } from "../components/NavDropdown";
import { useTheme } from "../context/ThemeContext";
import { useAuth } from "../hooks/useAuth";
import { useSlidesWithDiagrams } from "../hooks/useSlidesWithDiagrams";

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
  const { isAdmin, auth } = useAuth();
  const pendingNormRisks = usePendingNormRiskCount(s.projectId);
  const canEditMd = auth?.role === "admin" || auth?.role === "developer";
  // Стабильные ссылки: эти значения уходят в useSlidesWithDiagrams, где эффект
  // пересобирает слайды по изменению зависимостей. Без мемоизации costSlide и
  // пустой presentationSlides были бы новыми объектами на каждый рендер, эффект
  // звал бы setSlides бесконечно → React #185 «Maximum update depth exceeded»
  // (воспроизводилось, когда нормативы загружены и totalTraditional > 0).
  const presentationSlides = useMemo(() => s.presentationSlides ?? [], [s.presentationSlides]);
  const costSlide: Slide | null = useMemo(
    () => s.totalTraditional > 0 ? {
      title: "Трудоёмкость внедрения",
      points: [
        `Традиционная разработка: ${s.totalTraditional} ч`,
        `Vibe-конфигураторы: ${s.totalVibecoding} ч`,
        `Экономия трудозатрат: ${s.savingsPercent}%`,
        `Сроки внедрения: в ${s.speedMultiplier} раза быстрее`,
      ],
    } : null,
    [s.totalTraditional, s.totalVibecoding, s.savingsPercent, s.speedMultiplier],
  );
  const { slides: slideDeck, ensureSvg } = useSlidesWithDiagrams(presentationSlides, s.diagrams, theme, costSlide);
  const [isCodeCollapsed, setIsCodeCollapsed] = useState(false);
  const [showRegenerateApi, setShowRegenerateApi] = useState(false);
  const [monitorTab, setMonitorTab] = useState<MonitorTab | null>(null);
  const [accessOpen, setAccessOpen] = useState(false);
  const [prdModalOpen, setPrdModalOpen] = useState(false);

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <Header
        recognizedNorms={s.recognizedNorms}
        projectId={s.projectId}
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
          <NavDropdown
            label="Агенты"
            icon={<Bot className="w-3.5 h-3.5" />}
            active={["agents", "skills", "mcp", "providers"].includes(s.activeSection)}
            activeClass="border-purple-400 text-purple-300 bg-purple-950/20"
            items={[
              {
                id: "agents-chat",
                label: "Чат",
                icon: <MessageSquare className="w-3.5 h-3.5 text-purple-400" />,
                onClick: () => a.onSetActiveSection("agents"),
                active: s.activeSection === "agents",
              },
              ...(isAdmin
                ? [
                    {
                      id: "agents-skills",
                      label: "Skills",
                      icon: <Wrench className="w-3.5 h-3.5 text-amber-400" />,
                      onClick: () => a.onSetActiveSection("skills"),
                      active: s.activeSection === "skills",
                    },
                    {
                      id: "agents-mcp",
                      label: "MCP",
                      icon: <LinkIcon className="w-3.5 h-3.5 text-cyan-400" />,
                      onClick: () => a.onSetActiveSection("mcp"),
                      active: s.activeSection === "mcp",
                    },
                    {
                      id: "agents-providers",
                      label: "Providers",
                      icon: <Cpu className="w-3.5 h-3.5 text-cyan-400" />,
                      onClick: () => a.onSetActiveSection("providers"),
                      active: s.activeSection === "providers",
                    },
                  ]
                : []),
            ]}
          />
          <NavDropdown
            label="Расчет"
            icon={<Calculator className="w-3.5 h-3.5" />}
            active={s.activeSection === "gpucalc" || s.activeSection === "norms" || s.activeSection === "wbs" || s.activeSection === "risks" || ((s.activeSection === "architecture") && (s.dashboardTab === "wbs" || s.dashboardTab === "risks"))}
            activeClass="border-emerald-400 text-emerald-300 bg-emerald-950/20"
            items={[
              {
                id: "calc-wbs",
                label: "WBS",
                icon: <ListTree className="w-3.5 h-3.5 text-emerald-400" />,
                onClick: () => a.onSetActiveSection("wbs"),
                active: s.activeSection === "wbs",
              },
              {
                id: "calc-risks",
                label: "Риски",
                icon: <AlertTriangle className="w-3.5 h-3.5 text-amber-400" />,
                onClick: () => a.onSetActiveSection("risks"),
                active: s.activeSection === "risks",
              },
              ...(isAdmin
                ? [
                    {
                      id: "calc-friction",
                      label: "Friction",
                      icon: <SettingsIcon className="w-3.5 h-3.5 text-cyan-400" />,
                      onClick: a.onOpenFriction,
                      title: "Enterprise Friction Matrix",
                    },
                  ]
                : []),
              {
                id: "calc-norms",
                label: "Нормативы",
                icon: <FileText className="w-3.5 h-3.5 text-amber-400" />,
                onClick: () => a.onSetActiveSection("norms"),
                active: s.activeSection === "norms",
              },
              {
                id: "calc-gpucalc",
                label: "GPU калькулятор",
                icon: <Calculator className="w-3.5 h-3.5 text-emerald-400" />,
                onClick: () => a.onSetActiveSection("gpucalc"),
                active: s.activeSection === "gpucalc",
              },
            ]}
          />
          <NavDropdown
            label="Проекты"
            icon={<FolderOpen className="w-3.5 h-3.5" />}
            active={s.activeSection === "norms" || s.activeSection === "calibration"}
            activeClass="border-amber-400 text-amber-300 bg-amber-950/20"
            items={[
              {
                id: "projects-list",
                label: "Список проектов",
                icon: <FolderOpen className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: a.onGoToProjects,
                title: "Открыть список проектов",
              },
              // Hermes — только для администраторов.
              ...(isAdmin
                ? [
                    {
                      id: "projects-calibration",
                      label: "Калибровка Hermes",
                      icon: <GraduationCap className="w-3.5 h-3.5 text-[var(--accent)]" />,
                      onClick: () => a.onSetActiveSection("calibration"),
                      active: s.activeSection === "calibration",
                      title: "Сравнить WBS проекта с оценкой «Доли» и обучить Hermes",
                    },
                  ]
                : []),
              {
                id: "projects-prd",
                label: "PRD",
                icon: <BookOpen className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: () => setPrdModalOpen(true),
                title: "Требования проекта в отдельном окне",
              },
              {
                id: "projects-landing",
                label: "Изменить требования",
                icon: <ExternalLink className="w-3.5 h-3.5 text-secondary" />,
                onClick: a.onGoToLanding,
              },
            ]}
          />
          <NavDropdown
            label="Мониторинг"
            icon={<Activity className="w-3.5 h-3.5" />}
            active={s.activeSection === "monitoring"}
            activeClass="border-cyan-400 text-cyan-300 bg-cyan-950/20"
            items={[
              {
                id: "monitoring-dashboards",
                label: "Дашборды",
                icon: <Gauge className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: () => { setMonitorTab("overview"); a.onSetActiveSection("monitoring"); },
                active: s.activeSection === "monitoring",
              },
              {
                id: "monitoring-jobs",
                label: "AI Jobs",
                icon: <RefreshCw className="w-3.5 h-3.5 text-emerald-400" />,
                onClick: () => { setMonitorTab("jobs"); a.onSetActiveSection("monitoring"); },
                active: s.activeSection === "monitoring",
              },
              {
                id: "monitoring-consistency",
                label: "Консистентность",
                icon: <ShieldCheck className="w-3.5 h-3.5 text-amber-400" />,
                onClick: () => { setMonitorTab("consistency"); a.onSetActiveSection("monitoring"); },
                active: s.activeSection === "monitoring",
              },
            ]}
          />
          {isAdmin && (
          <NavDropdown
            label="Администрирование"
            icon={<ShieldCheck className="w-3.5 h-3.5" />}
            active={s.activeSection === "admin-vault"}
            activeClass="border-red-400 text-red-300 bg-red-950/20"
            items={[
              {
                id: "admin-access",
                label: "Доступы",
                icon: <Users className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: () => setAccessOpen(true),
                title: "Управление доступами",
              },
              {
                id: "admin-keys",
                label: "Ключи пользователей",
                icon: <KeyRound className="w-3.5 h-3.5 text-amber-400" />,
                onClick: () => a.onSetActiveSection("admin-vault"),
                active: s.activeSection === "admin-vault",
              },
            ]}
          />
          )}
        </div>

        {s.activeSection === "architecture" && (
          <div className="flex flex-col gap-1 px-4 pt-1.5 pb-1.5">
            {s.projectId && (
              <div className="flex items-center gap-2 min-w-0 pb-1" data-testid="project-title">
                <FolderOpen className="w-4 h-4 text-cyan-400 shrink-0" aria-hidden />
                <EditableProjectTitle
                  title={s.projectName}
                  onRename={a.onRenameProject}
                  disabled={s.projectId === "saving..."}
                  disabledHint="Проект ещё сохраняется"
                />
              </div>
            )}
            <div className="flex flex-wrap items-center gap-1">
            {C4_TABS.map((tab) => {
              const isLoaded = tab.id === "c1" || tab.id === "c2" || !!s.diagrams[tab.id];
              const isActive = s.activeC4Tab === tab.id;
              return (
                <button
                  key={tab.id}
                  onClick={() => a.onSetActiveC4Tab(tab.id)}
                  title={tab.description}
                  className={`px-3 py-1.5 text-[12.5px] font-mono rounded transition-colors ${
                    isActive
                      ? "accent-bg text-accent border border-accent/30"
                      : isLoaded
                        ? "text-secondary hover:text-accent border border-transparent hover:border-border-color"
                        : "text-muted border border-dashed border-panel hover:border-border-color hover:text-secondary"
                  }`}
                >
                  {s.generatingTabs.has(tab.id) ? `◌ ${tab.label}` : tab.label}
                </button>
              );
            })}
            </div>
            <div className="text-[12.5px] font-mono text-muted">
              {s.activeC4Tab === "c1" && "C1 — System Context: система и её внешние зависимости."}
              {s.activeC4Tab === "c2" && "C2 — Container: высокоуровневые модули/сервисы."}
              {s.activeC4Tab === "c3" && "C3 — Component: компоненты внутри контейнера."}
              {s.activeC4Tab === "deploy" && "Deployment: физическое развёртывание (ноды, окружения)."}
              {s.activeC4Tab === "sequence" && "Sequence: временной поток взаимодействия между компонентами."}
              {s.activeC4Tab === "er" && "ER: сущности и связи между ними."}
              {s.activeC4Tab === "api" && "API: контракты внешних интеграций."}
            </div>
            {s.generatingTabs.has(s.activeC4Tab) && (
              <div role="status" className="text-[12.5px] font-mono text-warning">
                ◌ Схема генерируется — на большом PRD это может занять до 10–15 минут.
                Результат сохранится в проект, даже если уйти со страницы.
              </div>
            )}
          </div>
        )}
      </div>

      {s.activeSection === "architecture" && (
        <div className="flex gap-0 border-b border-panel bg-panel/40 px-4">
          {(["schema", "wbs", "risks"] as const).map((tab) => (
            <button
              key={tab}
              onClick={() => a.onSetDashboardTab(tab)}
              className={`px-5 py-2.5 text-xs font-mono uppercase tracking-wider transition-colors border-b-2 ${
                s.dashboardTab === tab
                  ? "border-cyan-400 text-cyan-300 bg-cyan-950/20"

                  : "border-transparent text-secondary hover:text-primary"
              }`}
            >
              {tab === "schema" ? "Схема" : tab === "wbs" ? "WBS" : "Риски"}
              {tab === "risks" && pendingNormRisks > 0 && (
                <span
                  className="badge badge-warning ml-1.5 !px-1.5 !py-0 normal-case tracking-normal"
                  title={`Работ без норматива ждут решения: ${pendingNormRisks}`}
                >
                  {pendingNormRisks}
                </span>
              )}
            </button>
          ))}
          {s.activeC4Tab && (
            <div className="flex items-center px-2 text-[12.5px] font-mono text-muted">
              <><Cpu className="w-2.5 h-2.5 mr-1" />{C4_DESC[s.activeC4Tab]}</>
            </div>
          )}
        </div>
      )}

      <main className="flex-1 overflow-y-auto min-h-0 bg-page">
        {s.activeSection === "architecture" && s.dashboardTab === "schema" && (
              <div className="h-full flex min-h-0">
            {!isCodeCollapsed && s.activeC4Tab !== "api" && (
              <div className="flex flex-col border-r border-panel/80 min-w-[0] w-2/5 max-w-[50%] overflow-y-auto">
                <div className="h-7 bg-panel/90 border-b border-subtle flex items-center px-4 flex-shrink-0">
                  <Layers className="w-3 h-3 text-cyan-400 mr-2" />
                  <span className="text-[11.25px] font-mono text-secondary uppercase tracking-wider">PUML Editor — {s.activeC4Tab?.toUpperCase()}</span>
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
            {/* На вкладке API левый PUML-редактор скрыт: Swagger-редактор справа
                показывает ту же спецификацию и занимает всю ширину. */}
            {s.activeC4Tab !== "api" && (
              <div
                onClick={() => setIsCodeCollapsed(!isCodeCollapsed)}
                className="flex-shrink-0 w-3 bg-panel/80 border-l border-r border-panel/80 cursor-pointer flex items-center justify-center hover:bg-elevated/80 transition-colors"
                title={isCodeCollapsed ? "Показать редактор кода" : "Скрыть редактор кода"}
              >
                <div className="text-muted hover:text-cyan-400 transition-colors">
                  {isCodeCollapsed ? <PanelRightOpen className="w-3 h-3" /> : <PanelRightClose className="w-3 h-3" />}
                </div>
              </div>
            )}
            {s.activeC4Tab === "api" && s.pumlCode ? (
              <div className="flex-1 min-w-0 flex flex-col">
                <div className="h-9 bg-panel border-b border-subtle flex items-center gap-2 px-4 flex-shrink-0">
                  <Wrench className="w-3 h-3 text-cyan-400" />
                  <span className="text-[11.25px] font-mono text-secondary uppercase tracking-wider">
                    OpenAPI Editor — {s.pumlCode.length > 100 ? "спецификация загружена" : "редактирование"}
                  </span>
                  {s.swaggerErrors && (
                    <span className="text-[11.25px] font-mono text-orange-400 truncate max-w-[40%]" title={s.swaggerErrors}>
                      ⚠ {s.swaggerErrors.split("\n").length} ошибок валидации
                    </span>
                  )}
                  <button
                    onClick={() => setShowRegenerateApi(true)}
                    disabled={s.isRegenerating}
                    title="Перегенерировать спецификацию"
                    className="ml-auto text-[12.5px] text-muted hover:text-accent font-mono transition-colors px-2 py-1 border border-subtle rounded flex items-center gap-1 disabled:opacity-50 disabled:cursor-not-allowed"
                  >
                    <RefreshCw className={`w-2.5 h-2.5 ${s.isRegenerating ? "animate-spin" : ""}`} />
                    {s.isRegenerating ? "..." : "Regen"}
                  </button>
                </div>
                <div className="flex-1 min-h-[300px]">
                  <SwaggerEditorPane
                    spec={s.pumlCode}
                    theme={theme}
                    onValidateErrors={a.onSetSwaggerErrors}
                    onSpecChange={a.onSetSwaggerSpec}
                  />
                </div>
                <RegenerateModal
                  open={showRegenerateApi}
                  onClose={() => setShowRegenerateApi(false)}
                  onRegenerate={(feedback) => {
                    setShowRegenerateApi(false);
                    a.onRegenerateTab?.("api", feedback);
                  }}
                  isRegenerating={s.isRegenerating}
                  initialError={s.swaggerErrors}
                />
              </div>
            ) : (
              <SVGCanvas
                backendSvg={s.backendSvg}
                activeC4Tab={s.activeC4Tab}
                renderError={s.renderErrors?.[s.activeC4Tab] ?? s.renderError}
                onRegenerateFeedback={a.onRegenerateFeedback}
                onRegenerateTab={a.onRegenerateTab}
                onRollbackTab={a.onRollbackTab}
                canRollback={!!s.canRollback}
                isRegenerating={s.isRegenerating}
                isRendering={s.isRendering}
              />
            )}
          </div>
        )}

        {s.activeSection === "architecture" && s.dashboardTab === "wbs" && (
          <div className="h-full overflow-auto">
            <WBSEditor projectId={s.projectId} projectName={projectName} />
          </div>
        )}

        {s.activeSection === "architecture" && s.dashboardTab === "risks" && (
          <div className="h-full overflow-y-auto flex flex-col">
            <div className="shrink-0">
              <NormRiskPanel projectId={s.projectId} norms={s.allNorms} />
            </div>
            <div className="flex-1 min-h-[320px]">
              <RiskPanel
                risks={s.risks}
                unrecognizedTech={s.unrecognizedTech}
                onRegenerate={a.onRegenerate}
                isRegenerating={s.isRegenerating}
                renderError={s.renderError}
              />
            </div>
          </div>
        )}

        {s.activeSection === "wbs" && (
          <div className="h-full overflow-auto">
            <WBSEditor projectId={s.projectId} projectName={projectName} />
          </div>
        )}

        {s.activeSection === "risks" && (
          <div className="h-full overflow-y-auto flex flex-col">
            <div className="shrink-0">
              <NormRiskPanel projectId={s.projectId} norms={s.allNorms} />
            </div>
            <div className="flex-1 min-h-[320px]">
              <RiskPanel
                risks={s.risks}
                unrecognizedTech={s.unrecognizedTech}
                onRegenerate={a.onRegenerate}
                isRegenerating={s.isRegenerating}
                renderError={s.renderError}
              />
            </div>
          </div>
        )}

        {accessOpen && <AccessModal onClose={() => setAccessOpen(false)} />}
        {prdModalOpen && <PrdModal onClose={() => setPrdModalOpen(false)} />}

        {s.activeSection === "monitoring" && <MonitoringPage key={monitorTab ?? "default"} initialTab={monitorTab ?? undefined} />}

        {s.activeSection === "gpucalc" && <GpuCalcPage />}
        {isAdmin && s.activeSection === "calibration" && <CalibrationPage />}

        {isAdmin && s.activeSection === "skills" && (
          <SkillsPage onBack={() => a.onSetActiveSection("agents")} />
        )}

        {isAdmin && s.activeSection === "mcp" && (
          <MCPPage onBack={() => a.onSetActiveSection("agents")} />
        )}

        {isAdmin && s.activeSection === "admin-vault" && (
          <AdminVaultPage onBack={() => a.onSetActiveSection("architecture")} />
        )}

        {s.activeSection === "agents" && (
          <AgentChatProvider>
            <AgentPage
              onGoToArchitecture={() => a.onSetActiveSection("architecture")}
            />
          </AgentChatProvider>
        )}

         {s.activeSection === "providers" && (
           <ProviderSelectPage onBack={() => a.onSetActiveSection("agents")} onStartAnalysis={(_prov, model) => { a.onSetActiveSection("agents"); a.onSetActiveModel(model); }} />
         )}

        {s.activeSection === "norms" && (
          <NormsPage onBack={() => a.onSetActiveSection("architecture")} />
        )}

        {canEditMd && s.activeSection === "claude-md" && (
          <ClaudeMdPage onBack={() => a.onSetActiveSection("agents")} />
        )}
      </main>

      <Footer
        recognizedNorms={s.recognizedNorms}
        analysisSummary={s.analysisSummary}
      />

      <PresentationModal
        isSlidesOpen={s.isSlidesOpen}
        slides={slideDeck}
        currentSlideIdx={s.currentSlideIdx}
        totalTraditional={s.totalTraditional}
        totalVibecoding={s.totalVibecoding}
        savingsPercent={s.savingsPercent}
        speedMultiplier={s.speedMultiplier}
        onClose={() => a.onSetIsSlidesOpen(false)}
        onPrevSlide={() => a.onSetCurrentSlideIdx(Math.max(0, s.currentSlideIdx - 1))}
        onNextSlide={() => a.onSetCurrentSlideIdx(Math.min(Math.max(slideDeck.length, 1) - 1, s.currentSlideIdx + 1))}
        onSelectSlide={a.onSelectSlide}
        ensureSvg={ensureSvg}
      />
    </div>
  );
}
