// Экспорт диаграмм всегда выполняется на прозрачном фоне (ТЗ п.7).
// PlantUML при заданном skinparam BackgroundColor «запекает» фон в SVG:
// либо style="background: ..." на корневом элементе, либо полноэкранный
// <rect>. prepareSvgForExport снимает оба, чтобы PNG/SVG не имели фона.

export function prepareSvgForExport(svg: string): string {
  const doc = new DOMParser().parseFromString(svg, "image/svg+xml");
  const root = doc.documentElement;
  if (!root || root.getElementsByTagName("parsererror").length > 0) return svg;

  // 1) Фон на корневом элементе (style="background(-color): ...") и bgcolor-атрибут.
  const style = root.getAttribute("style");
  if (style) {
    const cleaned = style.replace(/background(-color)?\s*:[^;]+;?/gi, "").trim();
    if (cleaned) root.setAttribute("style", cleaned);
    else root.removeAttribute("style");
  }
  root.removeAttribute("bgcolor");

  // 2) Первый <rect>, накрывающий весь холст viewBox, — фон PlantUML.
  const vb = (root.getAttribute("viewBox") || "")
    .split(/[\s,]+/)
    .filter(Boolean)
    .map(Number);
  const rects = root.getElementsByTagName("rect");
  if (rects.length > 0) {
    const r = rects[0];
    const x = parseFloat(r.getAttribute("x") || "0") || 0;
    const y = parseFloat(r.getAttribute("y") || "0") || 0;
    const w = parseFloat(r.getAttribute("width") || "0") || 0;
    const h = parseFloat(r.getAttribute("height") || "0") || 0;
    let covers = false;
    if (vb.length === 4) {
      covers = x <= vb[0] && y <= vb[1] && x + w >= vb[0] + vb[2] && y + h >= vb[1] + vb[3];
    } else if (w > 0 && h > 0) {
      covers = true;
    }
    const fill = (r.getAttribute("fill") || "").toLowerCase();
    if (covers && fill !== "none") {
      r.parentNode?.removeChild(r);
    }
  }

  if (!root.hasAttribute("xmlns")) root.setAttribute("xmlns", "http://www.w3.org/2000/svg");
  return new XMLSerializer().serializeToString(root);
}
