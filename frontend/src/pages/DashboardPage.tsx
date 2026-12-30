import { lazy, Suspense, useEffect, useMemo, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";
import { Header } from "../components/Header";
import { DiagramEditor } from "../components/DiagramEditor";
import { SVGCanvas } from "../components/SVGCanvas";
import { SwaggerEditorPane } from "../components/SwaggerEditorPane";
import { PresentationModal } from "../components/PresentationModal";
import { Footer } from "../components/Footer";
import { RiskPanel } from "../components/RiskPanel";
import { NormRiskPanel } from "../components/NormRiskPanel";
import { RegenerateModal } from "../components/RegenerateModal";
import { EditableProjectTitle } from "../components/EditableProjectTitle";
import { Layers, Cpu, Calculator, PanelRightClose, PanelRightOpen, FolderOpen, Settings as SettingsIcon, Bot, FileText, Wrench, Link as LinkIcon, RefreshCw, Activity, Gauge, ShieldCheck, GraduationCap, ListTree, AlertTriangle, Users, SlidersHorizontal, MessageSquarePlus, BookOpen, Sparkles, Waves, Package, Bell, Download } from "lucide-react";
import { useUIState, useUIActions } from "../context/DashboardContext";
import { useDiagramState, useDiagramActions } from "../context/DiagramContext";
import { useNormsState, useNormsActions } from "../context/NormsContext";
import type { C4Tab, SchemaProvenance } from "../types";
import type { Slide } from "../types";
import { WBSEditor } from "../components/wbs/WBSEditor";
import { GpuCalcPage } from "../features/gpuCalc";
import { CalibrationPage } from "./CalibrationPage";
// Контроль архитектуры — отдельный модуль со своим бандлом (cytoscape).
const ArchControlPage = lazy(() => import("../features/archControl").then((m) => ({ default: m.ArchControlPage })));
import { DSRiskPanel } from "../features/mlDelivery/DSRiskPanel";
const MLDeliveryPage = lazy(() => import("../features/mlDelivery").then((m) => ({ default: m.MLDeliveryPage })));
import { AgentDialog } from "../components/AgentDialog";
import { NormsPage } from "./NormsPage";
import { SkillsPage } from "./SkillsPage";
import { MonitoringPage, type MonitorTab } from "./MonitoringPage";
import { AlertsBell } from "../features/monitoring";
import { StaleBanner, staleReason, useStaleness } from "../features/staleness";
import { C3Toolbar } from "../features/c3";
import { MCPPage } from "./MCPPage";
import { ClaudeMdPage } from "./ClaudeMdPage";
import { ProviderSelectPage } from "./ProviderSelectPage";
import { AccessModal } from "../components/AccessModal";
import { PrdModal } from "../components/PrdModal";
import { PrdPatchBadge } from "../components/PrdPatchSummary";
import { NavDropdown } from "../components/NavDropdown";
import { PackageDialog } from "../components/PackageDialog";
import { ProjectDocsPanel } from "../components/ProjectDocsPanel";
import { DOC_PACKAGES, type DocPackage } from "../domain/docPackages";
import { useTheme } from "../context/ThemeContext";
import { useAuth } from "../hooks/useAuth";
import { useSlidesWithDiagrams } from "../hooks/useSlidesWithDiagrams";
import { setDashboardSection } from "../features/onboarding/sectionStore";
import { renderPuml } from "../services/api";

export const C4_TABS: { id: C4Tab; label: string; description: string }[] = [
  { id: "c1", label: "C1", description: "System Context" },
  { id: "c2", label: "C2", description: "Containers" },
  { id: "c3", label: "C3", description: "Components" },
  { id: "deploy", label: "Deploy", description: "Deployment" },
  { id: "sequence", label: "Seq", description: "Sequence" },
  { id: "er", label: "ER", description: "Data Model" },
  { id: "api", label: "API", description: "API Map" },
];

interface DashboardPageProps {
  projectName?: string;
}

const ACTION_LABEL: Record<string, string> = {
  analysis: "анализ", generate: "генерация", feedback: "правка по фидбеку", fresh: "с нуля",
  repair: "перерисовка", batch: "пакет Production", "tech-mapping": "маппинг технологий",
};

/** «Сделано: правка по фидбеку · cloudru · GLM-5 · промпт core-v2 · head@… · 13.10.2026, 12:40». */
function provenanceLine(p: SchemaProvenance): string {
  const parts = [ACTION_LABEL[p.action ?? ""] ?? p.action, p.llm, p.promptVersion && `промпт ${p.promptVersion}`, p.by,
    p.at && new Date(p.at).toLocaleString("ru-RU", { dateStyle: "short", timeStyle: "short" })];
  return "Сделано: " + parts.filter(Boolean).join(" · ");
}

// Ссылка алерта на раздел другого проекта: "<projectId>:<section>".
const PENDING_SECTION_KEY = "arcspace_pending_section";
const deploySvgCache = new Map<string, string>();
const deployViewIDs = new Set(["runtime", "network", "delivery", "operations"]);
function pumlHash(code: string) {
  let hash = 2166136261;
  for (let i = 0; i < code.length; i++) hash = Math.imul(hash ^ code.charCodeAt(i), 16777619);
  return (hash >>> 0).toString(36);
}

export function DashboardPage({ projectName }: DashboardPageProps) {
  const s = { ...useUIState(), ...useDiagramState(), ...useNormsState() };
  const a = { ...useUIActions(), ...useDiagramActions(), ...useNormsActions() };
  const { theme } = useTheme();
  const navigate = useNavigate();
	const [searchParams, setSearchParams] = useSearchParams();
  const { isAdmin, auth } = useAuth();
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
  const [mlDoc, setMlDoc] = useState("");
  const [showRegenerateApi, setShowRegenerateApi] = useState(false);
  const [monitorTab, setMonitorTab] = useState<MonitorTab | null>(null);
  const isProjectMonitorTab = monitorTab === "consistency" || monitorTab === "stability";
  // Тур раздела при первом заходе (ADR-049): какой раздел сейчас открыт.
  const tourSection = (() => {
    switch (s.activeSection) {
      case "architecture": return s.dashboardTab === "schema" ? "schemas" : s.dashboardTab;
      case "providers": return "models";
      case "monitoring": return isProjectMonitorTab ? monitorTab : "monitoring";
      default: return s.activeSection;
    }
  })();
  useEffect(() => {
    setDashboardSection(tourSection);
  }, [tourSection]);
  const [accessOpen, setAccessOpen] = useState(false);
  const [prdModalOpen, setPrdModalOpen] = useState(false);
  const [packageOpen, setPackageOpen] = useState<DocPackage | null>(null);
  const queryDeployView = searchParams.get("deployView");
  const [deployView, setDeployView] = useState<"runtime" | "network" | "delivery" | "operations">(
    queryDeployView && deployViewIDs.has(queryDeployView) ? queryDeployView as "runtime" | "network" | "delivery" | "operations" : "runtime",
  );
  const [deployViewSvg, setDeployViewSvg] = useState<string | null>(null);
  const deployViewTabs = ([
    ["runtime", "Runtime"],
    ["network", "Сеть и доступ"],
    ["delivery", "Поставка"],
    ["operations", "Эксплуатация"],
  ] as const).filter(([id]) => id === "runtime" || Boolean(s.diagrams.deploy?.deployViews?.[id]));
  useEffect(() => {
    if (deployView !== "runtime" && !s.diagrams.deploy?.deployViews?.[deployView]) {
      setDeployView("runtime");
      const next = new URLSearchParams(searchParams);
      next.delete("deployView");
      setSearchParams(next, { replace: true });
    }
  }, [deployView, s.diagrams.deploy?.deployViews, searchParams, setSearchParams]);
  useEffect(() => {
    if (s.activeC4Tab !== "deploy" || deployView === "runtime") { setDeployViewSvg(null); return; }
    const code = s.diagrams.deploy?.deployViews?.[deployView];
    if (!code) { setDeployViewSvg(null); return; }
		const cacheKey = `${theme}:${pumlHash(code)}`;
		const cached = deploySvgCache.get(cacheKey);
		if (cached) { setDeployViewSvg(cached); return; }
    let cancelled = false;
		void renderPuml(code, theme).then((svg) => { if (!cancelled) { if (deploySvgCache.size >= 24) deploySvgCache.delete(deploySvgCache.keys().next().value!); deploySvgCache.set(cacheKey, svg); setDeployViewSvg(svg); } }).catch(() => { if (!cancelled) setDeployViewSvg(null); });
    return () => { cancelled = true; };
  }, [s.activeC4Tab, s.diagrams.deploy?.deployViews, deployView, theme]);
  const agentPage = s.activeSection === "architecture"
    ? s.dashboardTab === "schema" ? `Схема ${s.activeC4Tab.toUpperCase()}` : s.dashboardTab === "risks" ? "Риски" : "WBS"
    : ({ control: "Контроль архитектуры", "ml-delivery": "ML Delivery Pipeline", docs: "Документация", risks: "Риски", norms: "Нормативы", gpucalc: "GPU-калькулятор", monitoring: "Мониторинг", wbs: "WBS" } as Record<string, string>)[s.activeSection] ?? "Рабочая область";
  // Анализ строит C1, C2 и WBS; остальные схемы — по клику на вкладку.
  // Переход по ссылке алерта: "monitoring:<tab>" | "project:<id>:control".
  const openAlertLink = (link: string) => {
    const [kind, id, section] = link.split(":");
    if (kind === "monitoring" && id) {
      setMonitorTab(id as MonitorTab);
      a.onSetActiveSection("monitoring");
    } else if (kind === "project" && id) {
      if (id === s.projectId && section === "control") a.onSetActiveSection("control");
      else {
        // Раздел откроется, когда проект загрузится (эффект ниже).
        try { sessionStorage.setItem(PENDING_SECTION_KEY, `${id}:${section ?? ""}`); } catch { /* без хранилища — просто откроем проект */ }
        navigate(`/p/${encodeURIComponent(id)}`);
      }
    }
  };
  const setSection = a.onSetActiveSection;
  useEffect(() => {
    if (!s.projectId) return;
    let pending: string | null = null;
    try { pending = sessionStorage.getItem(PENDING_SECTION_KEY); } catch { return; }
    if (pending !== `${s.projectId}:control`) return;
    try { sessionStorage.removeItem(PENDING_SECTION_KEY); } catch { /* ignore */ }
    setSection("control");
  }, [s.projectId, setSection]);
  // Устаревшие схемы: изменились паспорт, модель, истории или контракт API.
  const { stale, reload: reloadStale } = useStaleness(s.projectId, s.diagrams);
  const isTabReady = (tab: C4Tab) => !!(s.diagrams[tab]?.pumlCode || s.diagrams[tab]?.openapiSpec);
  const pendingTabs = C4_TABS.filter((t) => !isTabReady(t.id));

  return (
    <div className="flex-1 flex flex-col min-h-0">
      <Header
        projectId={s.projectId}
        onGoToLanding={a.onGoToLanding}
      />

      <div className="flex flex-col border-b border-panel bg-panel/80">
        <div className="flex gap-1 px-4" data-tour="nav">
          <NavDropdown
            label="Архитектура"
            icon={<Layers className="w-3.5 h-3.5" />}
            active={s.activeSection === "architecture" || s.activeSection === "control" || s.activeSection === "ml-delivery"}
            activeClass="border-cyan-400 text-cyan-300 bg-cyan-950/20"
            items={[
              {
                id: "arch-schemas",
                label: "Схемы",
                icon: <Layers className="w-3.5 h-3.5 text-cyan-400" />,
                title: "Редактор схем: C1, C2, C3, Deploy, Seq, ER, API",
                onClick: () => { a.onSetActiveSection("architecture"); a.onSetDashboardTab("schema"); },
                active: s.activeSection === "architecture" && s.dashboardTab === "schema",
              },
              {
                id: "arch-control",
                label: "Контроль архитектуры",
                icon: <ShieldCheck className="w-3.5 h-3.5 text-cyan-400" />,
                title: s.projectId ? "Паспорт PRD, дрейфы, графы и трассировка" : "Откройте проект",
                onClick: () => { if (s.projectId && s.projectId !== "saving...") a.onSetActiveSection("control"); },
                active: s.activeSection === "control",
              },
              {
                id: "arch-ml-delivery",
                label: "ML Delivery Pipeline",
                icon: <Sparkles className="w-3.5 h-3.5 text-cyan-400" />,
                title: s.projectId ? "DS-часть проекта: тред Opportunity и документы ML Delivery" : "Откройте проект",
                onClick: () => { if (s.projectId && s.projectId !== "saving...") a.onSetActiveSection("ml-delivery"); },
                active: s.activeSection === "ml-delivery",
              },
              ...DOC_PACKAGES.map((pkg) => ({
                id: `arch-package-${pkg.id}`,
                label: `Скачать: ${pkg.title.replace("Пакет документов для ", "пакет ")}`,
                icon: <Package className="w-3.5 h-3.5 text-emerald-400" />,
                title: s.projectId ? pkg.title : "Откройте проект, чтобы скачать пакет",
                onClick: () => { if (s.projectId && s.projectId !== "saving...") setPackageOpen(pkg); },
              })),
              {
                id: "arch-export-html",
                label: "Скачать HTML-вьюер",
                icon: <Download className="w-3.5 h-3.5 text-emerald-400" />,
                title: s.projectId && s.projectId !== "saving..."
                  ? "Одна страница со всеми схемами, сводками и проверкой раскладки"
                  : "Откройте проект, чтобы скачать вьюер",
                onClick: () => {
                  if (!s.projectId || s.projectId === "saving...") return;
                  window.location.href = `/api/projects/${s.projectId}/export.html`;
                },
              },
              {
                id: "arch-export-spec",
                label: "Скачать spec.md",
                icon: <Download className="w-3.5 h-3.5 text-emerald-400" />,
                title: s.projectId && s.projectId !== "saving..."
                  ? "Markdown-спецификация архитектуры из модели: контейнеры, связи, данные, API, сценарии"
                  : "Откройте проект, чтобы скачать спецификацию",
                onClick: () => {
                  if (!s.projectId || s.projectId === "saving...") return;
                  window.location.href = `/api/projects/${s.projectId}/spec.md`;
                },
              },
              {
                id: "arch-export-claude",
                label: "Скачать CLAUDE.md",
                icon: <Download className="w-3.5 h-3.5 text-emerald-400" />,
                title: s.projectId && s.projectId !== "saving..."
                  ? "Правила для кодинг-агента: стек, сервисы, взаимодействие, ограничения"
                  : "Откройте проект, чтобы скачать файл",
                onClick: () => {
                  if (!s.projectId || s.projectId === "saving...") return;
                  window.location.href = `/api/projects/${s.projectId}/agent-guides?format=claude`;
                },
              },
              {
                id: "arch-export-agents",
                label: "Скачать AGENTS.md",
                icon: <Download className="w-3.5 h-3.5 text-emerald-400" />,
                title: s.projectId && s.projectId !== "saving..."
                  ? "Правила для кодинг-агента (AGENTS.md)"
                  : "Откройте проект, чтобы скачать файл",
                onClick: () => {
                  if (!s.projectId || s.projectId === "saving...") return;
                  window.location.href = `/api/projects/${s.projectId}/agent-guides?format=agents`;
                },
              },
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
                title: "Редактор структуры работ и оценок проекта",
              },
              {
                id: "calc-risks",
                label: "Риски",
                icon: <AlertTriangle className="w-3.5 h-3.5 text-amber-400" />,
                onClick: () => a.onSetActiveSection("risks"),
                active: s.activeSection === "risks",
              },
              {
                id: "calc-friction",
                label: "Friction",
                icon: <SettingsIcon className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: a.onOpenFriction,
                title: "Enterprise Friction Matrix",
              },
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
            active={s.activeSection === "calibration" || s.activeSection === "docs" || (s.activeSection === "monitoring" && isProjectMonitorTab)}
            activeClass="border-amber-400 text-amber-300 bg-amber-950/20"
            items={[
              {
                id: "projects-list",
                label: "Список проектов",
                icon: <FolderOpen className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: a.onGoToProjects,
                title: "Открыть список проектов",
              },
              ...(isAdmin ? [{
                id: "projects-calibration",
                label: "Калибровка Hermes",
                icon: <GraduationCap className="w-3.5 h-3.5 text-[var(--accent)]" />,
                onClick: () => a.onSetActiveSection("calibration"),
                active: s.activeSection === "calibration",
                title: "Сравнить WBS проекта с оценкой «Доли» и обучить Hermes",
              }] : []),
              {
                id: "projects-docs",
                label: "Документация",
                icon: <BookOpen className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: () => { if (s.projectId && s.projectId !== "saving...") a.onSetActiveSection("docs"); },
                active: s.activeSection === "docs",
                title: "GitLab Docs и синхронизация проектной документации",
              },
              {
                id: "projects-consistency",
                label: "Консистентность",
                icon: <ShieldCheck className="w-3.5 h-3.5 text-amber-400" />,
                onClick: () => { setMonitorTab("consistency"); a.onSetActiveSection("monitoring"); },
                active: s.activeSection === "monitoring" && monitorTab === "consistency",
                title: "Консистентность артефактов и качество Q",
              },
              {
                id: "projects-stability",
                label: "Стабильность",
                icon: <Waves className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: () => { setMonitorTab("stability"); a.onSetActiveSection("monitoring"); },
                active: s.activeSection === "monitoring" && monitorTab === "stability",
                title: "История генераций проекта и дрейф между прогонами",
              },
              {
                id: "projects-prd",
                label: "PRD",
                icon: <BookOpen className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: () => setPrdModalOpen(true),
                title: "Требования проекта в отдельном окне",
              },
              {
                id: "projects-slides",
                label: "Защита (Слайды)",
                icon: <Sparkles className="w-3.5 h-3.5 text-amber-400" />,
                onClick: () => { a.onSetCurrentSlideIdx(0); a.onSetIsSlidesOpen(true); },
                title: "Открыть защиту проекта",
              },
            ]}
          />
          {isAdmin && (
          <NavDropdown
            label="Мониторинг"
            icon={<Activity className="w-3.5 h-3.5" />}
            active={s.activeSection === "monitoring" && !isProjectMonitorTab}
            activeClass="border-cyan-400 text-cyan-300 bg-cyan-950/20"
            items={[
              {
                id: "monitoring-dashboards",
                label: "Дашборды",
                icon: <Gauge className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: () => { setMonitorTab("overview"); a.onSetActiveSection("monitoring"); },
                active: s.activeSection === "monitoring" && (monitorTab ?? "overview") === "overview",
              },
              {
                id: "monitoring-alerts",
                label: "Алерты",
                icon: <Bell className="w-3.5 h-3.5 text-amber-400" />,
                onClick: () => { setMonitorTab("alerts"); a.onSetActiveSection("monitoring"); },
                active: s.activeSection === "monitoring" && monitorTab === "alerts",
              },
              {
                id: "monitoring-llm",
                label: "LLM-вызовы",
                icon: <Bot className="w-3.5 h-3.5 text-purple-400" />,
                onClick: () => { setMonitorTab("llm"); a.onSetActiveSection("monitoring"); },
                active: s.activeSection === "monitoring" && monitorTab === "llm",
              },
              {
                id: "monitoring-jobs",
                label: "AI Jobs",
                icon: <RefreshCw className="w-3.5 h-3.5 text-emerald-400" />,
                onClick: () => { setMonitorTab("jobs"); a.onSetActiveSection("monitoring"); },
                active: s.activeSection === "monitoring" && monitorTab === "jobs",
              },
            ]}
          />
          )}
          {isAdmin && (
          <NavDropdown
            label="Администрирование"
            icon={<ShieldCheck className="w-3.5 h-3.5" />}
            active={["skills", "mcp", "providers"].includes(s.activeSection)}
            activeClass="border-red-400 text-red-300 bg-red-950/20"
            items={[
              {
                id: "admin-skills",
                label: "Skills",
                icon: <Wrench className="w-3.5 h-3.5 text-amber-400" />,
                onClick: () => a.onSetActiveSection("skills"),
                active: s.activeSection === "skills",
              },
              {
                id: "admin-mcp",
                label: "MCP",
                icon: <LinkIcon className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: () => a.onSetActiveSection("mcp"),
                active: s.activeSection === "mcp",
              },
              {
                id: "admin-providers",
                label: "Мои модели",
                icon: <Cpu className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: () => a.onSetActiveSection("providers"),
                active: s.activeSection === "providers",
              },
              {
                id: "admin-access",
                label: "Доступы",
                icon: <Users className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: () => setAccessOpen(true),
                title: "Управление доступами",
              },
              {
                id: "admin-model-presets",
                label: "Подбор модели",
                icon: <SlidersHorizontal className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: () => navigate("/model-presets"),
                title: "Плашки RnD/MVP/Prod и модели для задач",
              },
              {
                id: "admin-feedback",
                label: "Бэклог обращений",
                icon: <MessageSquarePlus className="w-3.5 h-3.5 text-cyan-400" />,
                onClick: () => navigate("/admin/feedback"),
                title: "Обращения из «Обратной связи»: сортировка, приоритет, исполнитель",
              },
            ]}
          />
          )}
          {isAdmin && (
            <div className="ml-auto self-center">
              <AlertsBell onOpen={openAlertLink} onShowAll={() => { setMonitorTab("alerts"); a.onSetActiveSection("monitoring"); }} />
            </div>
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
            {s.prdPatch && <PrdPatchBadge patch={s.prdPatch} onDetails={() => setPrdModalOpen(true)} />}
            {/* Переключение схем: «+» — ещё не сгенерирована, клик откроет выбор модели. */}
            <div role="tablist" aria-label="Схемы" className="flex flex-wrap items-center gap-1.5" data-testid="schema-tabs">
              {C4_TABS.map((t) => {
                const ready = isTabReady(t.id);
                const generating = s.generatingTabs.has(t.id);
                const active = s.dashboardTab === "schema" && s.activeC4Tab === t.id;
                const outdated = ready ? stale[t.id] : undefined;
                return (
                  <button
                    key={t.id}
                    role="tab"
                    aria-selected={active}
                    onClick={() => { a.onSetDashboardTab("schema"); a.onSetActiveC4Tab(t.id); }}
                    title={`${t.label} — ${t.description}${outdated ? ` (устарела: изменились ${staleReason(outdated)})` : ready ? "" : generating ? " (генерируется)" : " (ещё не сгенерирована — клик откроет выбор модели)"}`}
                    className={`px-3 py-1 rounded-md text-[12.5px] font-mono transition-colors cursor-pointer border ${
                      active
                        ? "border-cyan-400 bg-cyan-950/30 text-cyan-300"
                        : ready
                          ? "border-panel text-primary hover:border-cyan-500/60"
                          : "border-dashed border-panel text-muted hover:text-accent hover:border-accent/60"
                    }`}
                  >
                    {generating ? "◌ " : outdated ? "⚠ " : ready ? "" : "+ "}{t.label}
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
            {s.activeC4Tab === "deploy" && s.dashboardTab === "schema" && (
              <div className="flex gap-1 overflow-x-auto" role="tablist" aria-label="Срезы Deploy">
                {deployViewTabs.map(([id, label]) => (
                  <button key={id} type="button" role="tab" aria-selected={deployView === id} onClick={() => { setDeployView(id); const next = new URLSearchParams(searchParams); if (id === "runtime") next.delete("deployView"); else next.set("deployView", id); setSearchParams(next, { replace: true }); }}
                    className={`shrink-0 rounded-md border px-2.5 py-1 text-xs font-mono ${deployView === id ? "border-cyan-400 bg-cyan-950/30 text-cyan-300" : "border-panel text-muted hover:text-primary"}`}>
                    {label}
                  </button>
                ))}
              </div>
            )}
            {s.activeC4Tab === "deploy" && s.dashboardTab === "schema" && deployViewTabs.length === 1 && (
              <p className="text-[12px] text-muted">Сеть, поставка и эксплуатация не показаны: в PRD нет подтверждённых фактов. Откройте «Контроль архитектуры → Схемы контроля», чтобы закрыть пробел решением или уточнением PRD.</p>
            )}
            {s.projectId && s.projectId !== "saving..." && s.activeC4Tab === "c3" && s.dashboardTab === "schema" && (
              <C3Toolbar projectId={s.projectId} version={s.diagrams.c3}
                onGenerate={(opts) => a.onRegenerateTab?.("c3", undefined, false, null, opts)} />
            )}
            {s.projectId && !s.productionPending && (
              <StaleBanner stale={stale} onDone={reloadStale}
                onRegenerate={(tab, feedback) => a.onRegenerateTab?.(tab, feedback)} />
            )}
            {s.projectId && s.productionPending && (
              <div role="status" className="text-[12.5px] font-mono text-warning">
                ◌ Production: остальные схемы ({pendingTabs.map((t) => t.label).join(", ")}) генерируются в фоне
                со связями и комментариями — появятся автоматически.
              </div>
            )}
            {s.projectId && !s.productionPending && pendingTabs.length > 0 && (
              <div className="text-[12.5px] font-mono text-secondary" data-testid="tabs-hint">
                Сгенерировано: {C4_TABS.filter((t) => isTabReady(t.id)).map((t) => t.label).concat("WBS").join(", ")}.
                Схемы со знаком «+» генерируются по клику на название — с выбором модели.
              </div>
            )}
            {s.diagrams[s.activeC4Tab]?.provenance && (
              <div className="text-[11.5px] font-mono text-muted" data-testid="schema-provenance">
                {provenanceLine(s.diagrams[s.activeC4Tab]!.provenance!)}
              </div>
            )}
            {s.generatingTabs.has(s.activeC4Tab) && (
              <div role="status" className="text-[12.5px] font-mono text-warning">
                ◌ Схема генерируется — на большом PRD это может занять до 10–15 минут.
                Результат сохранится в проект, даже если уйти со страницы.
              </div>
            )}
          </div>
        )}
      </div>

      <main className="flex-1 overflow-y-auto min-h-0 bg-page">
        {s.activeSection === "architecture" && s.dashboardTab === "schema" && (
              <div className="h-full flex min-h-0">
            {!isCodeCollapsed && s.activeC4Tab !== "api" && (
              <div className="flex flex-col border-r border-panel/80 min-w-[0] w-2/5 max-w-[50%] overflow-y-auto">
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
                  onRegenerate={(feedback, fresh, choice) => {
                    setShowRegenerateApi(false);
                    a.onRegenerateTab?.("api", feedback, fresh, choice);
                  }}
                  isRegenerating={s.isRegenerating}
                  initialError={s.swaggerErrors}
                />
              </div>
            ) : (
              <SVGCanvas
                // Нельзя показывать Runtime под активной вкладкой среза:
                // при загрузке или ошибке пользователь должен увидеть именно
                // состояние выбранной схемы, а не визуально ложную Runtime.
                backendSvg={s.activeC4Tab === "deploy" && deployView !== "runtime" ? (deployViewSvg ?? "") : s.backendSvg}
                activeC4Tab={s.activeC4Tab}
                renderError={s.renderErrors?.[s.activeC4Tab] ?? s.renderError}
                onRegenerateFeedback={a.onRegenerateFeedback}
                onRegenerateTab={a.onRegenerateTab}
                onRollbackTab={a.onRollbackTab}
                canRollback={!!s.canRollback}
                isRegenerating={s.isRegenerating}
                isRendering={s.isRendering || (s.activeC4Tab === "deploy" && deployView !== "runtime" && !deployViewSvg)}
                projectId={s.projectId}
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
              <DSRiskPanel projectId={s.projectId} />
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
              <DSRiskPanel projectId={s.projectId} />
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
        {packageOpen && s.projectId && (
          <PackageDialog
            pkg={packageOpen}
            projectId={s.projectId}
            projectName={s.projectName || projectName || ""}
            diagrams={s.diagrams}
            generatingTabs={s.generatingTabs}
            onGenerateTabs={a.onGenerateTabs}
            onClose={() => setPackageOpen(null)}
          />
        )}
        {prdModalOpen && <PrdModal onClose={() => setPrdModalOpen(false)} />}

        {isAdmin && s.activeSection === "monitoring" && <MonitoringPage key={monitorTab ?? "default"} initialTab={monitorTab ?? undefined} onOpenLink={openAlertLink} />}

        {s.activeSection === "gpucalc" && <GpuCalcPage />}
        {isAdmin && s.activeSection === "calibration" && <CalibrationPage />}
        {s.activeSection === "docs" && s.projectId && s.projectId !== "saving..." && <ProjectDocsPanel projectId={s.projectId} projectName={s.projectName || projectName || ""} />}
        {s.activeSection === "ml-delivery" && s.projectId && s.projectId !== "saving..." && (
          <Suspense fallback={<div className="flex-1 flex items-center justify-center text-secondary text-[13px]">Загрузка…</div>}>
            <MLDeliveryPage projectId={s.projectId} onFocusDoc={setMlDoc} />
          </Suspense>
        )}
        {s.activeSection === "control" && s.projectId && s.projectId !== "saving..." && (
          <Suspense fallback={<div className="flex-1 flex items-center justify-center text-secondary text-[13px]">Загрузка…</div>}>
            <ArchControlPage projectId={s.projectId} onOpenMLDelivery={() => a.onSetActiveSection("ml-delivery")} onOpenWBS={() => a.onSetActiveSection("wbs")} onFix={(tab, feedback) => {
              // Адресная починка: открыть схему и перегенерировать её с находкой в фидбеке.
              a.onSetActiveSection("architecture");
              a.onSetDashboardTab("schema");
              a.onSetActiveC4Tab(tab);
              a.onRegenerateTab?.(tab, feedback);
            }} />
          </Suspense>
        )}

        {isAdmin && s.activeSection === "skills" && (
          <SkillsPage onBack={a.onSectionBack} />
        )}

        {isAdmin && s.activeSection === "mcp" && (
          <MCPPage onBack={a.onSectionBack} />
        )}


         {isAdmin && s.activeSection === "providers" && (
           <ProviderSelectPage mode="chat" onBack={a.onSectionBack} onStartAnalysis={(_prov, model) => { a.onSetActiveModel(model); a.onSectionBack(); }} />
         )}

        {s.activeSection === "norms" && (
          <NormsPage onBack={a.onSectionBack} />
        )}

        {canEditMd && s.activeSection === "claude-md" && (
          <ClaudeMdPage onBack={a.onSectionBack} />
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
      <AgentDialog
        scope={{ projectId: s.projectId, projectName: s.projectName || projectName || "", page: agentPage, diagramTab: s.activeSection === "architecture" && s.dashboardTab === "schema" && s.activeC4Tab !== "api" ? s.activeC4Tab : undefined, diagramView: s.activeSection === "architecture" && s.dashboardTab === "schema" && s.activeC4Tab === "deploy" ? deployView : undefined, mlDoc: s.activeSection === "ml-delivery" && mlDoc ? mlDoc : undefined }}
        activeProvider={s.activeProvider}
        activeModel={s.activeModel}
        onApplyDiagram={(tab, pumlCode) => {
          const current = s.diagrams[tab];
          a.onSetActiveSection("architecture");
          a.onSetDashboardTab("schema");
          a.onSetActiveC4Tab(tab);
          a.onSetDiagram(tab, { ...current, pumlCode, summary: current?.summary || "" });
        }}
      />
    </div>
  );
}
