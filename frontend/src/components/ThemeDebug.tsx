import { useEffect, useRef, useState } from "react";

// ThemeDebug — временный диагностический бейдж (?debug=theme).
// Показывает ТЕКУЩИЕ рантайм-значения: атрибут темы, вычисленные фоны
// ключевых узлов и хеши загруженных бандлов. Только для отладки
// расхождения тёмной темы, будет удалён после фикса.
export function ThemeDebug() {
  const [lines, setLines] = useState<string[]>(["сбор данных..."]);
  const [reads, setReads] = useState(0);
  const counter = useRef(0);

  const readValues = () => {
    const bg = (sel: string): string => {
      const el =
        sel === "html"
          ? document.documentElement
          : sel === "body"
            ? document.body
            : document.querySelector(sel);
      if (!el) return "n/a (нет узла)";
      return getComputedStyle(el as Element).backgroundColor;
    };
    const css = Array.from(document.querySelectorAll('link[rel="stylesheet"]'))
      .map((l) => (l.getAttribute("href") || "").split("/").pop() ?? "")
      .filter(Boolean)
      .join(", ");
    const js = Array.from(document.querySelectorAll("script[src]"))
      .map((s) => (s.getAttribute("src") || "").split("/").pop() ?? "")
      .filter((n) => n.endsWith(".js"))
      .join(", ");
    setReads((n) => n + 1);
    counter.current += 1;
    setLines([
      `замер #${counter.current} в ${new Date().toLocaleTimeString("ru-RU")}`,
      `data-theme: ${document.documentElement.getAttribute("data-theme") ?? "НЕТ АТРИБУТА"}`,
      `html bg: ${bg("html")}`,
      `body bg: ${bg("body")}`,
      `#arcspace_app_root bg: ${bg("#arcspace_app_root")}`,
      `#requirements_dropzone bg: ${bg("#requirements_dropzone")}`,
      `css: ${css || "n/a (vite dev: стили инлайн)"}`,
      `js: ${js || "n/a (vite dev: /src/main.tsx)"}`,
      `viewport: ${window.innerWidth}x${window.innerHeight}`,
    ]);
  };

  useEffect(() => {
    readValues();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  return (
    <div
      data-testid="theme-debug"
      className="fixed bottom-2 left-2 z-[9999] max-w-[92vw] rounded-lg border border-red-500 bg-black/90 px-3 py-2 font-mono text-[11px] leading-relaxed text-left text-lime-300 shadow-xl"
    >
      <div className="flex items-center gap-2">
        <span className="font-bold text-red-400">?debug=theme</span>
        <button
          onClick={readValues}
          className="px-2 py-0.5 rounded border border-lime-700 text-lime-300 hover:bg-lime-900/40 cursor-pointer"
        >
          перечитать ({reads})
        </button>
      </div>
      {lines.map((l, i) => (
        <div key={i} className="break-all whitespace-pre-wrap">
          {l}
        </div>
      ))}
    </div>
  );
}

// useThemeDebug — true, если в URL есть ?debug=theme.
export function useThemeDebug(): boolean {
  const [on] = useState(() => {
    try {
      return new URLSearchParams(window.location.search).has("debug");
    } catch {
      return false;
    }
  });
  return on;
}
