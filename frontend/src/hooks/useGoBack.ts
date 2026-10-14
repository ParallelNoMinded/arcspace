import { useCallback } from "react";
import { useNavigate } from "react-router-dom";

/**
 * Единая логика кнопки «Назад»: на предыдущую страницу в истории браузера;
 * если страницу открыли напрямую (истории внутри приложения нет) — на старт.
 */
export function useGoBack() {
  const navigate = useNavigate();
  return useCallback(() => {
    const idx = (window.history.state as { idx?: number } | null)?.idx ?? 0;
    if (idx > 0) navigate(-1);
    else navigate("/");
  }, [navigate]);
}
