import { useCallback, useRef } from "react";
import type { SectionTab, C4Tab } from "../types";

export interface SectionNavigationDeps {
  activeSection: SectionTab;
  setActiveSection: (v: SectionTab) => void;
  setDashboardTab: (v: "schema" | "wbs" | "risks") => void;
  setActiveC4Tab: (v: C4Tab) => void;
  navigate: (path: string) => void;
  goBack: () => void;
}

// Разделы рабочей области не меняют URL: «Назад» внутри неё возвращает в
// предыдущий открытый раздел, а из первого — на предыдущую страницу.
export function useSectionNavigation(deps: SectionNavigationDeps) {
  const { activeSection, setActiveSection, setDashboardTab, setActiveC4Tab, navigate, goBack } = deps;

  const sectionStackRef = useRef<SectionTab[]>([]);
  const activeSectionRef = useRef(activeSection);
  activeSectionRef.current = activeSection;

  const openSection = useCallback((next: SectionTab) => {
    if (next !== activeSectionRef.current) sectionStackRef.current.push(activeSectionRef.current);
    setActiveSection(next);
  }, [setActiveSection]);

  const sectionBack = useCallback(() => {
    const prev = sectionStackRef.current.pop();
    if (prev) setActiveSection(prev);
    else goBack();
  }, [setActiveSection, goBack]);

  // Переход из меню лендинга в дашборд: секция + опционально таб/подвкладка.
  const handleLandingNavigate = useCallback((section: SectionTab, opts?: { dashboardTab?: "schema" | "wbs" | "risks"; c4Tab?: C4Tab }) => {
    sectionStackRef.current = [];
    setActiveSection(section);
    if (opts?.dashboardTab) setDashboardTab(opts.dashboardTab);
    if (opts?.c4Tab) setActiveC4Tab(opts.c4Tab);
    navigate("/workspace");
  }, [navigate, setActiveSection, setDashboardTab, setActiveC4Tab]);

  return { openSection, sectionBack, handleLandingNavigate };
}