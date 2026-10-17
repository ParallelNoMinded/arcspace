// Обучение при первом входе (ADR-049): GET /api/me/onboarding — пройдено ли,
// POST — отметить прохождение текущей версии тура.

export interface OnboardingStatus {
  completed: boolean;
  version: number;
  current: number;
  completedAt?: string;
}

async function json<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error((body as { error?: string }).error || `HTTP ${res.status}`);
  }
  return res.json() as Promise<T>;
}

export function getOnboarding(): Promise<OnboardingStatus> {
  return fetch("/api/me/onboarding").then((r) => json<OnboardingStatus>(r));
}

export function completeOnboarding(version: number): Promise<OnboardingStatus> {
  return fetch("/api/me/onboarding", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ version }),
  }).then((r) => json<OnboardingStatus>(r));
}

/** Пройти обучение заново (кнопка в руководстве); закрыть такой тур можно. */
export function openOnboarding() {
  window.dispatchEvent(new Event("arcspace:open-onboarding"));
}
