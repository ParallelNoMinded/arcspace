import { useEffect, useState } from "react";
import { OnboardingTour } from "./OnboardingTour";
import { TOUR_STEPS } from "./steps";
import { completeOnboarding, getOnboarding } from "../../services/onboardingApi";

// Обучение при первом входе (ADR-049): не пройдено (или пройдена старая
// версия) — тур открывается принудительно на любой странице. Повторный
// проход — событие arcspace:open-onboarding (кнопка в руководстве), его
// можно закрыть.

export function OnboardingHost() {
  const [mode, setMode] = useState<"" | "forced" | "replay">("");
  const [version, setVersion] = useState(0);

  useEffect(() => {
    let cancelled = false;
    getOnboarding()
      .then((st) => {
        if (cancelled || typeof st?.current !== "number") return;
        setVersion(st.current);
        if (!st.completed) {
          // Стартовый экран: пропустить заставку, чтобы шаги подсвечивали меню и загрузку PRD.
          window.dispatchEvent(new Event("arcspace:show-start"));
          setMode("forced");
        }
      })
      .catch(() => {}); // нет сессии или API — не блокируем работу
    const replay = () => setMode((m) => m || "replay");
    window.addEventListener("arcspace:open-onboarding", replay);
    return () => {
      cancelled = true;
      window.removeEventListener("arcspace:open-onboarding", replay);
    };
  }, []);

  if (!mode) return null;
  return (
    <OnboardingTour
      key={mode}
      steps={TOUR_STEPS}
      forced={mode === "forced"}
      onClose={() => setMode("")}
      onFinish={async () => {
        if (mode === "forced") await completeOnboarding(version);
        setMode("");
      }}
    />
  );
}
