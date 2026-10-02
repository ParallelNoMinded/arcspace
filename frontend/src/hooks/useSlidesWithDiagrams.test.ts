import { describe, it, expect, vi } from "vitest";
import { renderHook } from "@testing-library/react";
import { useSlidesWithDiagrams } from "./useSlidesWithDiagrams";
import type { Slide } from "../types";

vi.mock("../services/api", () => ({
  renderPuml: vi.fn(async () => "<svg/>"),
}));

// Регрессия на React #185: при нестабильных ссылках во входных данных
// (новый costSlide/textSlides на каждый рендер) эффект не должен бесконечно
// пересобирать slides. Проверяем, что при одинаковом контенте ссылка на
// slides стабильна между рендерами.
describe("useSlidesWithDiagrams", () => {
  it("не пересобирает slides при одинаковом контенте и новых ссылках входа", () => {
    const make = () => ({
      textSlides: [{ title: "Интро", points: ["a", "b"] }] as Slide[],
      costSlide: { title: "Стоимость внедрения", points: ["40 ч", "12 ч"] } as Slide,
    });

    const first = make();
    const { result, rerender } = renderHook(
      ({ textSlides, costSlide }) => useSlidesWithDiagrams(textSlides, {}, "dark", costSlide),
      { initialProps: first },
    );

    const slidesAfterFirst = result.current.slides;
    expect(slidesAfterFirst.map((s) => s.title)).toEqual(["Интро", "Стоимость внедрения"]);

    // Новые ссылки на объекты того же содержимого (как было бы без useMemo у вызывающего).
    for (let i = 0; i < 5; i++) rerender(make());

    expect(result.current.slides).toBe(slidesAfterFirst); // та же ссылка — пересборки не было
  });

  it("пересобирает slides при изменении контента", () => {
    const { result, rerender } = renderHook(
      ({ textSlides }) => useSlidesWithDiagrams(textSlides, {}, "dark", null),
      { initialProps: { textSlides: [{ title: "A", points: [] }] as Slide[] } },
    );
    const before = result.current.slides;
    rerender({ textSlides: [{ title: "B", points: [] }] as Slide[] });
    expect(result.current.slides).not.toBe(before);
    expect(result.current.slides.map((s) => s.title)).toEqual(["B"]);
  });
});
