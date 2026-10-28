import { useEffect, useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { MessageSquarePlus } from "lucide-react";
import { FeedbackModal } from "./FeedbackModal";
import { openFeedback } from "../services/feedbackApi";
import { useAuth } from "../hooks/useAuth";

// Обратная связь (ADR-047): кнопка в шапке, модалка открывается событием
// arcspace:open-feedback. Хост живёт в корне приложения, поэтому форма
// доступна на любой странице; где своей шапки нет — плавающая кнопка.

/** Кнопка «Обратная связь» для шапки. */
export function FeedbackButton({ compact = false }: { compact?: boolean }) {
  return (
    <button
      type="button"
      id="feedback_btn"
      onClick={openFeedback}
      title="Обратная связь: идея, ошибка, неудобство"
      aria-label="Обратная связь"
      className={`${compact ? "w-9 h-9 justify-center" : "h-8 px-2.5"} flex-shrink-0 flex items-center gap-1.5 text-xs rounded-lg border border-panel bg-elevated text-primary hover:border-cyan-500/60 transition-all cursor-pointer`}
    >
      <MessageSquarePlus className="w-4 h-4 text-cyan-400" />
      {!compact && <span className="hidden lg:inline">Обратная связь</span>}
    </button>
  );
}

/** Маршруты со своей шапкой и кнопкой (дашборд, стартовый экран). */
function hasHeaderButton(path: string) {
  return path === "/" || path === "/new" || path === "/workspace" || path.startsWith("/p/");
}

/** Форма со ссылками «Мои обращения» и (админу) «Бэклог обращений»; роль
 * запрашивается только при открытии формы. */
function RoutedFeedbackModal(props: { onClose: () => void; projectId?: string; projectTitle?: string }) {
  const navigate = useNavigate();
  const { isAdmin } = useAuth();
  return (
    <FeedbackModal {...props}
      onOpenMine={() => navigate("/feedback")}
      onOpenBacklog={isAdmin ? () => navigate("/admin/feedback") : undefined} />
  );
}

export function FeedbackHost({ projectTitle }: { projectTitle?: string }) {
  const [open, setOpen] = useState(false);
  const { pathname } = useLocation();

  useEffect(() => {
    const onOpen = () => setOpen(true);
    window.addEventListener("arcspace:open-feedback", onOpen);
    return () => window.removeEventListener("arcspace:open-feedback", onOpen);
  }, []);
  const projectId = pathname.match(/^\/p\/([^/]+)/)?.[1];

  return (
    <>
      {!hasHeaderButton(pathname) && (
        <button
          type="button"
          data-feedback-ignore
          onClick={openFeedback}
          title="Обратная связь"
          aria-label="Обратная связь"
          className="fixed bottom-4 right-4 z-40 w-11 h-11 rounded-full border border-cyan-500/40 bg-panel/90 backdrop-blur shadow-lg flex items-center justify-center hover:border-cyan-400 cursor-pointer"
        >
          <MessageSquarePlus className="w-5 h-5 text-cyan-400" />
        </button>
      )}
      {open && (
        <RoutedFeedbackModal
          onClose={() => setOpen(false)}
          projectId={projectId ? decodeURIComponent(projectId) : undefined}
          projectTitle={projectId ? projectTitle : undefined}
        />
      )}
    </>
  );
}
