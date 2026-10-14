import { BookOpen } from "lucide-react";
import { useInRouterContext, useNavigate } from "react-router-dom";

const TITLE = "Руководство: сценарии и разделы ArcSpace — как сейчас и как будет";

function cls(compact: boolean) {
  return `${compact ? "w-9 h-9 justify-center" : "h-8 px-2.5"} flex-shrink-0 flex items-center gap-1.5 text-xs rounded-lg border border-panel bg-elevated text-primary hover:border-cyan-500/60 transition-all cursor-pointer`;
}

function Content({ compact }: { compact: boolean }) {
  return (
    <>
      <BookOpen className="w-4 h-4 text-cyan-400" />
      {!compact && <span className="hidden lg:inline">Руководство</span>}
    </>
  );
}

function RoutedGuideButton({ compact }: { compact: boolean }) {
  const navigate = useNavigate();
  return (
    <button type="button" id="guide_btn" onClick={() => navigate("/guide")} title={TITLE} aria-label="Руководство" className={cls(compact)}>
      <Content compact={compact} />
    </button>
  );
}

/** Кнопка «Руководство» для шапки и стартового экрана (рядом с «Обратной связью»). */
export function GuideButton({ compact = false }: { compact?: boolean }) {
  // Вне роутера (изолированные тесты, встраивание) — обычная ссылка.
  if (!useInRouterContext()) {
    return (
      <a id="guide_btn" href="/guide" title={TITLE} aria-label="Руководство" className={cls(compact)}>
        <Content compact={compact} />
      </a>
    );
  }
  return <RoutedGuideButton compact={compact} />;
}
