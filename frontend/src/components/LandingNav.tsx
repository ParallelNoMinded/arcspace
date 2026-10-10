import { Layers, Bot, MessageSquare, Wrench, Link as LinkIcon, Cpu, Calculator, ListTree, AlertTriangle, FileText, FolderOpen, GraduationCap, Activity, Gauge, RefreshCw, ShieldCheck, Users, KeyRound, BookOpen } from "lucide-react";
import { Settings as SettingsIcon } from "lucide-react";
import { NavDropdown } from "./NavDropdown";
import { C4_TABS } from "../pages/DashboardPage";
import { useAuth } from "../hooks/useAuth";
import type { SectionTab, C4Tab } from "../types";

export interface LandingNavTarget {
  dashboardTab?: "schema" | "wbs" | "risks";
  c4Tab?: C4Tab;
}

interface LandingNavProps {
  /** Переход в дашборд: секция + опционально таб/подвкладка. */
  onNavigateSection: (section: SectionTab, opts?: LandingNavTarget) => void;
  onOpenAccess: () => void;
  onOpenPrd: () => void;
  onOpenFriction: () => void;
  onGoToProjects: () => void;
}

// LandingNav — то же меню, что в ряду вкладок дашборда, для PRD-страницы.
// Активных пунктов нет (мы вне дашборда); пункты ведут в дашборд.
export function LandingNav({ onNavigateSection, onOpenAccess, onOpenPrd, onOpenFriction, onGoToProjects }: LandingNavProps) {
  const { isAdmin } = useAuth();
  const go = (section: SectionTab, opts?: LandingNavTarget) => () => onNavigateSection(section, opts);

  return (
    <div className="flex gap-1 justify-start sm:justify-center flex-nowrap overflow-x-auto max-w-full py-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
      <NavDropdown
        label="Архитектура"
        large
        icon={<Layers className="w-3.5 h-3.5" />}
        active={false}
        activeClass="border-cyan-400 text-cyan-300 bg-cyan-950/20"
        items={C4_TABS.map((tab) => ({
          id: `nav-schema-${tab.id}`,
          label: tab.label,
          title: `${tab.label} — ${tab.description}`,
          onClick: go("architecture", { c4Tab: tab.id, dashboardTab: "schema" }),
        }))}
      />
      <NavDropdown
        label="Помощник"
        large
        icon={<Bot className="w-3.5 h-3.5" />}
        active={false}
        activeClass="border-purple-400 text-purple-300 bg-purple-950/20"
        items={[
          {
            id: "nav-agents-chat",
            label: "Чат",
            icon: <MessageSquare className="w-3.5 h-3.5 text-purple-400" />,
            onClick: go("agents"),
          },
          ...(isAdmin
            ? [
                {
                  id: "nav-agents-skills",
                  label: "Skills",
                  icon: <Wrench className="w-3.5 h-3.5 text-amber-400" />,
                  onClick: go("skills"),
                },
                {
                  id: "nav-agents-mcp",
                  label: "MCP",
                  icon: <LinkIcon className="w-3.5 h-3.5 text-cyan-400" />,
                  onClick: go("mcp"),
                },
                {
                  id: "nav-agents-providers",
                  label: "Providers",
                  icon: <Cpu className="w-3.5 h-3.5 text-cyan-400" />,
                  onClick: go("providers"),
                },
              ]
            : []),
        ]}
      />
      <NavDropdown
        label="Расчет"
        large
        icon={<Calculator className="w-3.5 h-3.5" />}
        active={false}
        activeClass="border-emerald-400 text-emerald-300 bg-emerald-950/20"
        items={[
          {
            id: "nav-calc-wbs",
            label: "WBS",
            icon: <ListTree className="w-3.5 h-3.5 text-emerald-400" />,
            onClick: go("wbs"),
          },
          {
            id: "nav-calc-risks",
            label: "Риски",
            icon: <AlertTriangle className="w-3.5 h-3.5 text-amber-400" />,
            onClick: go("risks"),
          },
          ...(isAdmin
            ? [
                {
                  id: "nav-calc-friction",
                  label: "Friction",
                  icon: <SettingsIcon className="w-3.5 h-3.5 text-cyan-400" />,
                  onClick: onOpenFriction,
                  title: "Enterprise Friction Matrix",
                },
              ]
            : []),
          {
            id: "nav-calc-norms",
            label: "Нормативы",
            icon: <FileText className="w-3.5 h-3.5 text-amber-400" />,
            onClick: go("norms"),
          },
          {
            id: "nav-calc-gpucalc",
            label: "GPU калькулятор",
            icon: <Calculator className="w-3.5 h-3.5 text-emerald-400" />,
            onClick: go("gpucalc"),
          },
        ]}
      />
      <NavDropdown
        label="Проекты"
        large
        icon={<FolderOpen className="w-3.5 h-3.5" />}
        active={false}
        activeClass="border-amber-400 text-amber-300 bg-amber-950/20"
        items={[
          {
            id: "nav-projects-list",
            label: "Список проектов",
            icon: <FolderOpen className="w-3.5 h-3.5 text-cyan-400" />,
            onClick: onGoToProjects,
            title: "Открыть список проектов",
          },
          ...(isAdmin
            ? [
                {
                  id: "nav-projects-calibration",
                  label: "Калибровка Hermes",
                  icon: <GraduationCap className="w-3.5 h-3.5 text-[var(--accent)]" />,
                  onClick: go("calibration"),
                  title: "Сравнить WBS проекта с оценкой «Доли» и обучить Hermes",
                },
              ]
            : []),
          {
            id: "nav-projects-prd",
            label: "PRD",
            icon: <BookOpen className="w-3.5 h-3.5 text-cyan-400" />,
            onClick: onOpenPrd,
            title: "Требования проекта в отдельном окне",
          },
        ]}
      />
      <NavDropdown
        label="Мониторинг"
        large
        icon={<Activity className="w-3.5 h-3.5" />}
        active={false}
        activeClass="border-cyan-400 text-cyan-300 bg-cyan-950/20"
        items={[
          {
            id: "nav-monitoring-dashboards",
            label: "Дашборды",
            icon: <Gauge className="w-3.5 h-3.5 text-cyan-400" />,
            onClick: go("monitoring"),
          },
          {
            id: "nav-monitoring-jobs",
            label: "AI Jobs",
            icon: <RefreshCw className="w-3.5 h-3.5 text-emerald-400" />,
            onClick: go("monitoring"),
          },
          {
            id: "nav-monitoring-consistency",
            label: "Консистентность",
            icon: <ShieldCheck className="w-3.5 h-3.5 text-amber-400" />,
            onClick: go("monitoring"),
          },
        ]}
      />
      {isAdmin && (
        <NavDropdown
          label="Администрирование"
        large
          icon={<ShieldCheck className="w-3.5 h-3.5" />}
          active={false}
          activeClass="border-red-400 text-red-300 bg-red-950/20"
          items={[
            {
              id: "nav-admin-access",
              label: "Доступы",
              icon: <Users className="w-3.5 h-3.5 text-cyan-400" />,
              onClick: onOpenAccess,
              title: "Управление доступами",
            },
            {
              id: "nav-admin-keys",
              label: "Ключи пользователей",
              icon: <KeyRound className="w-3.5 h-3.5 text-amber-400" />,
              onClick: go("admin-vault"),
            },
            {
              id: "nav-admin-models",
              label: "Модели для задач",
              icon: <Cpu className="w-3.5 h-3.5 text-cyan-400" />,
              onClick: go("admin-models"),
              title: "Ключ и модель для генерации схем, анализа, WBS, Hermes и чата",
            },
          ]}
        />
      )}
    </div>
  );
}
