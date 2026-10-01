// Мини-аналог cn() (clsx + tailwind-merge) из Доли: className перекрывает базовые
// классы примитива по тем же «группам» (h-8 → h-6, hover:text-* и т.п.).
const MERGE_KEYS = ["h", "w", "p", "px", "py", "rounded", "hover:text", "hover:bg", "bg", "max-w", "min-h"];

function keyOf(cls: string): string | null {
  const m = cls.match(/^((?:[a-z-]+:)*)([a-z]+(?:-[a-z]+)?)-/);
  if (!m) return null;
  const variant = m[1];
  // bg-<color> / text-<color>: берём только префикс утилиты
  const util = m[2].split("-")[0] === "max" || m[2].split("-")[0] === "min" ? m[2] : m[2].split("-")[0];
  const key = variant + util;
  return MERGE_KEYS.includes(key) ? key : null;
}

export function cn(base: string, extra?: string | false | null): string {
  if (!extra) return base;
  const overridden = new Set(extra.split(/\s+/).map(keyOf).filter(Boolean));
  const kept = base.split(/\s+/).filter((c) => {
    const k = keyOf(c);
    return !k || !overridden.has(k);
  });
  return [...kept, extra].join(" ");
}
