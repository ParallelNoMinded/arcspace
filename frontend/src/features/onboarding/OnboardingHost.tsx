import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { OnboardingTour } from "./OnboardingTour";
import { INTRO_TOUR, LANDING_TOUR_ROUTE, PROJECT_TOUR_ROUTE, SECTION_TOURS, routeSection, type Tour, type TourDestination } from "./tours";
import { getDashboardSection, subscribeDashboardSection } from "./sectionStore";
import { completeTour, getTours, type TourMark } from "../../services/onboardingApi";
import { useAuth } from "../../hooks/useAuth";
import type { SectionTab } from "../../types";

// Обучение (ADR-049). Первый вход: общий тур (intro) принудительно на любой
// странице. Дальше при первом заходе в раздел — его короткий тур, тоже
// обязательный. Пройденные туры — в БД (/api/me/tours). Повторить общий тур —
// событие arcspace:open-onboarding (кнопка в руководстве), его можно закрыть.

const isDashboard = (path: string) => path === "/workspace" || path.startsWith("/p/");
const passed = (marks: Record<string, TourMark>, t: Tour) => (marks[t.id]?.version ?? 0) >= t.version;

interface Props {
  /** Внутренние разделы дашборда хранятся в состоянии App, а не в URL. */
  onNavigateSection?: (section: SectionTab) => void;
}

export function OnboardingHost({ onNavigateSection }: Props = {}) {
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const { isAdmin } = useAuth();
  const [marks, setMarks] = useState<Record<string, TourMark> | null>(null);
  const [active, setActive] = useState<{ tour: Tour; forced: boolean; guided?: "landing" | "project" } | null>(null);
  const [dashSection, setDashSection] = useState(getDashboardSection);

  useEffect(() => subscribeDashboardSection(setDashSection), []);

  useEffect(() => {
    let cancelled = false;
    getTours()
      .then((m) => { if (!cancelled) setMarks(m); })
      .catch(() => {}); // нет сессии или API — не блокируем работу
    const replay = () => setActive((a) => a ?? { tour: INTRO_TOUR, forced: false });
    window.addEventListener("arcspace:open-onboarding", replay);
    return () => {
      cancelled = true;
      window.removeEventListener("arcspace:open-onboarding", replay);
    };
  }, []);

  // Какой тур положен сейчас: сначала общий, потом — тур текущего раздела.
  useEffect(() => {
    if (!marks || active) return;
    if (!passed(marks, INTRO_TOUR)) {
      // Общий тур всегда идёт на странице PRD: иначе его целевые элементы не
      // существуют и все окна окажутся по центру.
      navigate("/");
      window.setTimeout(() => window.dispatchEvent(new Event("arcspace:show-start")), 0);
      setActive({ tour: INTRO_TOUR, forced: true });
      return;
    }
    if (pathname.startsWith("/p/")) {
      const next = nextProjectGuided(marks);
      if (next) {
        openGuided(next, "project");
      }
      // Проектный маршрут полностью заменяет общие подсказки разделов на
      // странице проекта, чтобы не показывать их второй раз после обхода.
      return;
    }
    const key = routeSection(pathname) ?? (isDashboard(pathname) ? dashSection : null);
    const tour = key ? SECTION_TOURS[key] : undefined;
    if (tour && !passed(marks, tour)) setActive({ tour, forced: true });
  }, [marks, active, pathname, dashSection, navigate]);

  const nextGuided = (nextMarks: Record<string, TourMark>): TourDestination | undefined =>
    LANDING_TOUR_ROUTE.find((d) => (!d.adminOnly || isAdmin) && !passed(nextMarks, SECTION_TOURS[d.tour]));

  const nextProjectGuided = (nextMarks: Record<string, TourMark>): TourDestination | undefined =>
    PROJECT_TOUR_ROUTE.find((d) => {
      const tour = SECTION_TOURS[d.tour];
      return tour && !passed(nextMarks, tour);
    });

  const openGuided = (destination: TourDestination, guided: "landing" | "project" = "landing") => {
    if ("path" in destination) navigate(destination.path);
    else if (onNavigateSection) onNavigateSection(destination.section as SectionTab);
    else navigate("/workspace");
    const baseTour = SECTION_TOURS[destination.tour];
    if (!baseTour) return;
    setActive({ tour: baseTour, forced: true, guided });
  };

  const returnToPrd = () => {
    navigate("/");
    window.setTimeout(() => window.dispatchEvent(new Event("arcspace:show-start")), 0);
  };

  if (!active) return null;
  const { tour, forced } = active;
  return (
    <OnboardingTour
      key={tour.id + (forced ? ":forced" : ":replay")}
      steps={tour.steps}
      label={tour.id === INTRO_TOUR.id ? "Обучение" : "Раздел"}
      forced={forced}
      onClose={() => setActive(null)}
      onFinish={async () => {
        let nextMarks = marks ?? {};
        if (forced) {
          await completeTour(tour.id, tour.version);
          nextMarks = { ...nextMarks, [tour.id]: { version: tour.version, completedAt: new Date().toISOString() } };
          setMarks(nextMarks);
        }
        if (forced && (active.guided || tour.id === INTRO_TOUR.id)) {
          const next = active.guided === "project"
            ? nextProjectGuided(nextMarks)
            : nextGuided(nextMarks);
          if (next) {
            openGuided(next, active.guided ?? "landing");
            return;
          }
          if (active.guided === "project") {
            setActive(null);
          } else {
            returnToPrd();
          }
          return;
        }
        setActive(null);
      }}
    />
  );
}
