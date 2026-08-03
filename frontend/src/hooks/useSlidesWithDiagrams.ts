import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Slide, C4Diagram, C4Tab } from "../types";
import { renderPuml as apiRenderPuml } from "../services/api";
import { fixMojibake } from "../utils/fixMojibake";

export const DIAGRAM_SLIDE_ORDER: C4Tab[] = ["c1", "c2", "c3", "deploy", "sequence", "er", "api"];

export const DIAGRAM_SLIDE_TITLES: Record<C4Tab, string> = {
  "c1": "C4 · Контекст системы",
  "c2": "C4 · Контейнеры",
  "c3": "C4 · Компоненты",
  "deploy": "C4 · Развёртывание",
  "sequence": "C4 · Последовательность",
  "er": "C4 · Модель данных",
  "api": "C4 · Карта API",
};

export interface SlidesWithDiagrams {
  slides: Slide[];
  ensureSvg: (diagramId: string) => void;
}

export function useSlidesWithDiagrams(
  textSlides: Slide[],
  diagrams: Partial<Record<C4Tab, C4Diagram>>,
  theme: string,
  costSlide?: Slide | null
): SlidesWithDiagrams {
  const [slides, setSlides] = useState<Slide[]>([]);
  const cacheRef = useRef<Map<string, string>>(new Map());
  const pendingRef = useRef<Set<string>>(new Set());

  const diagramSlides = useMemo<Slide[]>(() => {
    return DIAGRAM_SLIDE_ORDER
      .filter((t) => diagrams[t]?.pumlCode)
      .map((t) => ({
        title: DIAGRAM_SLIDE_TITLES[t],
        points: [],
        diagramId: t,
        puml: diagrams[t]!.pumlCode,
      }));
  }, [diagrams]);

  const fixText = useCallback((s: Slide): Slide => {
    if (s.diagramId) return s;
    return {
      ...s,
      title: fixMojibake(s.title ?? ""),
      points: (s.points ?? []).map((p) => fixMojibake(p)),
    };
  }, []);

  useEffect(() => {
    const merged = [...textSlides, ...diagramSlides];
    if (costSlide) merged.push(costSlide);
    setSlides(
      merged.map((s) => {
        const fixed = fixText(s);
        if (!fixed.diagramId) return fixed;
        const svg = cacheRef.current.get(`${fixed.diagramId}:${theme}`);
        return svg ? { ...fixed, svg } : fixed;
      })
    );
  }, [textSlides, diagramSlides, theme, costSlide, fixText]);

  const ensureSvg = useCallback(
    async (diagramId: string) => {
      const key = `${diagramId}:${theme}`;
      if (cacheRef.current.has(key) || pendingRef.current.has(key)) return;
      const diagram = diagrams[diagramId as C4Tab];
      if (!diagram?.pumlCode) return;
      pendingRef.current.add(key);
      let svg = "";
      try {
        svg = await apiRenderPuml(diagram.pumlCode, theme);
      } catch (err) {
        console.error(`[useSlidesWithDiagrams] render ${diagramId} failed`, err);
      } finally {
        pendingRef.current.delete(key);
      }
      cacheRef.current.set(key, svg || "");
      setSlides((prev) =>
        prev.map((s) =>
          s.diagramId === diagramId
            ? { ...s, svg: svg || undefined, svgError: !svg }
            : s
        )
      );
    },
    [diagrams, theme]
  );

  return { slides, ensureSvg };
}
