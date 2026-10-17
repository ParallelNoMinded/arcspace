// Оглавление руководства: группы и статьи по порядку. Статья — Markdown в
// ./content; новая статья — файл + строка здесь.

import overview from "./content/overview.md?raw";
import quickstart from "./content/quickstart.md?raw";
import onboarding from "./content/onboarding.md?raw";
import roles from "./content/roles.md?raw";
import scenarioNewProject from "./content/scenario-new-project.md?raw";
import scenarioControl from "./content/scenario-control.md?raw";
import scenarioPrdVersion from "./content/scenario-prd-version.md?raw";
import scenarioEstimate from "./content/scenario-estimate.md?raw";
import scenarioCode from "./content/scenario-code.md?raw";
import sectionStart from "./content/section-start.md?raw";
import sectionSchemas from "./content/section-schemas.md?raw";
import sectionControl from "./content/section-control.md?raw";
import sectionPackages from "./content/section-packages.md?raw";
import sectionChat from "./content/section-chat.md?raw";
import sectionCalc from "./content/section-calc.md?raw";
import sectionProjects from "./content/section-projects.md?raw";
import sectionMonitoring from "./content/section-monitoring.md?raw";
import sectionAdmin from "./content/section-admin.md?raw";
import sectionHeader from "./content/section-header.md?raw";
import glossary from "./content/glossary.md?raw";
import backlog from "./content/backlog.md?raw";

export interface Chapter {
  slug: string;
  group: string;
  /** Короткое название в навигации. */
  nav: string;
  md: string;
}

export const CHAPTERS: Chapter[] = [
  { slug: "overview", group: "Начало работы", nav: "Что такое ArcSpace", md: overview },
  { slug: "onboarding", group: "Начало работы", nav: "Первый вход и обучение", md: onboarding },
  { slug: "quickstart", group: "Начало работы", nav: "Быстрый старт", md: quickstart },
  { slug: "roles", group: "Начало работы", nav: "Роли и доступ", md: roles },
  { slug: "scenario-new-project", group: "Сценарии", nav: "Новый проект из PRD", md: scenarioNewProject },
  { slug: "scenario-control", group: "Сценарии", nav: "Довести схемы до доверия", md: scenarioControl },
  { slug: "scenario-prd-version", group: "Сценарии", nav: "Новая версия PRD", md: scenarioPrdVersion },
  { slug: "scenario-estimate", group: "Сценарии", nav: "Оценка: WBS и калибровка", md: scenarioEstimate },
  { slug: "scenario-code", group: "Сценарии", nav: "Сверка дизайна с кодом", md: scenarioCode },
  { slug: "section-start", group: "Разделы", nav: "Стартовый экран", md: sectionStart },
  { slug: "section-schemas", group: "Разделы", nav: "Архитектура → Схемы", md: sectionSchemas },
  { slug: "section-control", group: "Разделы", nav: "Архитектура → Контроль", md: sectionControl },
  { slug: "section-packages", group: "Разделы", nav: "Пакеты документов", md: sectionPackages },
  { slug: "section-chat", group: "Разделы", nav: "Чат, Skills, MCP, Модели", md: sectionChat },
  { slug: "section-calc", group: "Разделы", nav: "Расчёт", md: sectionCalc },
  { slug: "section-projects", group: "Разделы", nav: "Проекты", md: sectionProjects },
  { slug: "section-monitoring", group: "Разделы", nav: "Мониторинг", md: sectionMonitoring },
  { slug: "section-admin", group: "Разделы", nav: "Администрирование", md: sectionAdmin },
  { slug: "section-header", group: "Разделы", nav: "Верхняя панель", md: sectionHeader },
  { slug: "glossary", group: "Справка", nav: "Глоссарий", md: glossary },
  { slug: "backlog", group: "Справка", nav: "Бэклог", md: backlog },
];

export const GROUPS = [...new Set(CHAPTERS.map((c) => c.group))];

// Старые адреса статей, на которые уже могли поделиться ссылкой.
const ALIASES: Record<string, string> = { roadmap: "backlog" };

export function chapterBySlug(slug: string | undefined): Chapter {
  const s = (slug && ALIASES[slug]) || slug;
  return CHAPTERS.find((c) => c.slug === s) ?? CHAPTERS[0];
}
