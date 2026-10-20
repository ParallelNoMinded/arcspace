import { Bot, MessageSquare, Wrench, Link as LinkIcon, Cpu, Calculator, FileText, FolderOpen, GraduationCap, Activity, Gauge, RefreshCw, ShieldCheck, Users, SlidersHorizontal, MessageSquarePlus } from "lucide-react";
import { Settings as SettingsIcon } from "lucide-react";
import { NavDropdown } from "./NavDropdown";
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
  onOpenFriction: () => void;
  onGoToProjects: () => void;
  /** «Подбор модели» — плашки и модели для задач (админ). */
  onOpenModelPresets?: () => void;
  /** «Бэклог обращений» — обращения из «Обратной связи» (админ). */
  onOpenFeedbackAdmin?: () => void;
}

// LandingNav — меню страницы загрузки PRD. Здесь ещё нет проекта, поэтому только
// разделы, не привязанные к проекту: схемы, WBS, риски, PRD и консистентность —
// в меню дашборда открытого проекта (иначе они показывали чужое/пустое состояние).
export function LandingNav({ onNavigateSection, onOpenAccess, onOpenFriction, onGoToProjects, onOpenModelPresets, onOpenFeedbackAdmin }: LandingNavProps) {
  const { isAdmin } = useAuth();
  const go = (section: SectionTab, opts?: LandingNavTarget) => () => onNavigateSection(section, opts);

  return (
    <div data-tour="nav" className="flex gap-1 justify-start sm:justify-center flex-nowrap overflow-x-auto max-w-full py-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
      <NavDropdown
        label="Расчет"
        large
        icon={<Calculator className="w-3.5 h-3.5" />}
        active={false}
        activeClass="border-emerald-400 text-emerald-300 bg-emerald-950/20"
        items={[
          {
            id: "nav-calc-friction",
            label: "Friction",
            icon: <SettingsIcon className="w-3.5 h-3.5 text-cyan-400" />,
            onClick: onOpenFriction,
            title: "Enterprise Friction Matrix",
          },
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
        label="Чат"
        large
        icon={<Bot className="w-3.5 h-3.5" />}
        active={false}
        activeClass="border-purple-400 text-purple-300 bg-purple-950/20"
        items={[
          {
            id: "agents-chat",
            label: "Чат",
            icon: <MessageSquare className="w-3.5 h-3.5 text-purple-400" />,
            onClick: go("agents"),
          },
          ...(isAdmin ? [{
            id: "agents-skills",
            label: "Skills",
            icon: <Wrench className="w-3.5 h-3.5 text-amber-400" />,
            onClick: go("skills"),
          }, {
            id: "agents-mcp",
            label: "MCP",
            icon: <LinkIcon className="w-3.5 h-3.5 text-cyan-400" />,
            onClick: go("mcp"),
          }, {
            id: "agents-providers",
            label: "Мои модели",
            title: "Провайдеры, ключи и модели",
            icon: <Cpu className="w-3.5 h-3.5 text-cyan-400" />,
            onClick: go("providers"),
          }] : []),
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
          ...(isAdmin ? [{
            id: "nav-projects-calibration",
            label: "Калибровка Hermes",
            icon: <GraduationCap className="w-3.5 h-3.5 text-[var(--accent)]" />,
            onClick: go("calibration"),
            title: "Сравнить WBS проекта с оценкой «Доли» и обучить Hermes",
          }] : []),
        ]}
      />
      {isAdmin && (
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
          ]}
        />
      )}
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
            ...(onOpenModelPresets
              ? [{
                  id: "nav-admin-model-presets",
                  label: "Подбор модели",
                  icon: <SlidersHorizontal className="w-3.5 h-3.5 text-cyan-400" />,
                  onClick: onOpenModelPresets,
                  title: "Плашки RnD/MVP/Prod и модели для задач",
                }]
              : []),
            ...(onOpenFeedbackAdmin
              ? [{
                  id: "nav-admin-feedback",
                  label: "Бэклог обращений",
                  icon: <MessageSquarePlus className="w-3.5 h-3.5 text-cyan-400" />,
                  onClick: onOpenFeedbackAdmin,
                  title: "Обращения из «Обратной связи»: сортировка, приоритет, исполнитель",
                }]
              : []),
          ]}
        />
      )}
    </div>
  );
}
