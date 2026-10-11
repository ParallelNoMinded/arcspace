// Режим WBS (ADR-030): кто генерирует WBS и можно ли править её в ArcSpace.

/** Режим WBS: кто генерирует и можно ли править в ArcSpace. */
export interface WBSConfig {
  generator: "builtin" | "hermes";
  readOnly: boolean;
  hermesConfigured: boolean;
}

let wbsConfigCache: Promise<WBSConfig> | null = null;

/** GET /api/wbs/config (один раз за сессию). При ошибке — встроенный режим. */
export function getWBSConfig(): Promise<WBSConfig> {
  if (!wbsConfigCache) {
    wbsConfigCache = fetch("/api/wbs/config")
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(`HTTP ${r.status}`))))
      .then((c: Partial<WBSConfig>) => ({
        generator: c.generator === "hermes" ? "hermes" : "builtin",
        readOnly: !!c.readOnly,
        hermesConfigured: !!c.hermesConfigured,
      }) as WBSConfig)
      .catch(() => {
        wbsConfigCache = null;
        return { generator: "builtin", readOnly: false, hermesConfigured: false } as WBSConfig;
      });
  }
  return wbsConfigCache;
}

/** Сброс кэша режима (тесты). */
export function resetWBSConfigCache() {
  wbsConfigCache = null;
}
