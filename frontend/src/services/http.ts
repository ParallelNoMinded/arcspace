// Общий HTTP-клиент для сервисов фронтенда: единая обработка ошибок
// (включая диагностику AI-провайдера) и разбор JSON-ответа.

export async function request<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  if (!res.ok) {
    const body = await res.json().catch(() => ({}));
    let msg: string = body.error || `HTTP ${res.status}`;
    // Диагностика AI-провайдера (ТЗ п.2): фактические модель/провайдер/ключ
    // и короткая причина от upstream — чтобы 402 больше не был загадкой.
    const parts: string[] = [];
    if (body.model) parts.push(`модель: ${body.model}`);
    if (body.provider) parts.push(`провайдер: ${body.provider}`);
    if (body.keySource) parts.push(`ключ: ${body.keySource}`);
    if (body.hint) parts.push(String(body.hint));
    if (parts.length > 0) msg += ` — ${parts.join("; ")}`;
    const err = new Error(msg) as Error & { status?: number };
    err.status = res.status;
    throw err;
  }
  const text = await res.text();
  if (!text) return {} as T;
  try {
    return JSON.parse(text) as T;
  } catch (parseErr) {
    throw new Error(`invalid JSON response: ${text.slice(0, 200)}`);
  }
}
