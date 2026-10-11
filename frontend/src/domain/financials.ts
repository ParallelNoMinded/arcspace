// Стоимость работ (ставки ролей, суммы в ₽) скрыта во всём интерфейсе по
// требованию заказчика: видны только часы. Вернуть — собрать фронтенд с
// VITE_SHOW_FINANCIALS=true (отчёт в GitLab — переменная SHOW_FINANCIALS бэкенда).
export const SHOW_FINANCIALS = import.meta.env.VITE_SHOW_FINANCIALS === "true";
