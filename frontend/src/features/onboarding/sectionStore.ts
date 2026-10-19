// Текущий раздел дашборда для туров разделов (ADR-049): DashboardPage
// сообщает раздел, OnboardingHost подписан.

type Listener = (key: string | null) => void;

let current: string | null = null;
const listeners = new Set<Listener>();

export function setDashboardSection(key: string | null) {
  if (key === current) return;
  current = key;
  listeners.forEach((l) => l(key));
}

export function getDashboardSection() {
  return current;
}

export function subscribeDashboardSection(l: Listener) {
  listeners.add(l);
  return () => { listeners.delete(l); };
}
