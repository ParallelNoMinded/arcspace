// Обучение (ADR-049): GET /api/me/tours — пройденные туры (первый вход и
// разделы), POST — отметить прохождение версии тура.

export interface TourMark {
  version: number;
  completedAt: string;
}

async function json<T>(res: Response): Promise<T> {
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    throw new Error((body as { error?: string }).error || `HTTP ${res.status}`);
  }
  return res.json() as Promise<T>;
}

export function getTours(): Promise<Record<string, TourMark>> {
  return fetch("/api/me/tours")
    .then((r) => json<{ tours?: Record<string, TourMark> }>(r))
    .then((d) => {
      if (!d || typeof d.tours !== "object" || d.tours === null) throw new Error("bad response");
      return d.tours;
    });
}

export function completeTour(tour: string, version: number): Promise<void> {
  return fetch("/api/me/tours", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ tour, version }),
  }).then((r) => json(r)).then(() => undefined);
}

/** Пройти обучение заново (кнопка в руководстве); закрыть такой тур можно. */
export function openOnboarding() {
  window.dispatchEvent(new Event("arcspace:open-onboarding"));
}
