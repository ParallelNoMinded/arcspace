import PptxGenJS from "pptxgenjs";
import { jsPDF } from "jspdf";
import html2canvas from "html2canvas";
import { Slide } from "../types";
import { renderPuml } from "./api";
import { prepareSvgForExport } from "./svgExport";

export interface RenderedPng {
  dataUrl: string;
  width: number;
  height: number;
}

const PPTX_W = 10;
const PPTX_H = 5.625;
const SLIDE_W = 1280;
const SLIDE_H = 720;

function getSvgViewBox(svg: string): { w: number; h: number } {
  const m = svg.match(/viewBox=["']\s*([\d.\-]+)\s+([\d.\-]+)\s+([\d.\-]+)\s+([\d.\-]+)\s*["']/i);
  if (m) return { w: parseFloat(m[3]), h: parseFloat(m[4]) };
  return { w: 800, h: 600 };
}

export async function svgToPng(svg: string, scale = 2): Promise<RenderedPng> {
  // ТЗ п.7: экспорт всегда на прозрачном фоне — снимаем «запечённый» фон SVG.
  const cleaned = prepareSvgForExport(svg);
  const clone = new DOMParser().parseFromString(cleaned, "image/svg+xml").documentElement;
  if (!clone.hasAttribute("xmlns")) clone.setAttribute("xmlns", "http://www.w3.org/2000/svg");
  const vb = getSvgViewBox(cleaned);
  clone.setAttribute("width", `${vb.w}px`);
  clone.setAttribute("height", `${vb.h}px`);

  const data = new XMLSerializer().serializeToString(clone);
  const url = URL.createObjectURL(new Blob([data], { type: "image/svg+xml;charset=utf-8" }));
  try {
    const img = new Image();
    img.src = url;
    await img.decode();
    const imgW = img.naturalWidth || vb.w;
    const imgH = img.naturalHeight || vb.h;
    const canvas = document.createElement("canvas");
    canvas.width = imgW * scale;
    canvas.height = imgH * scale;
    const ctx = canvas.getContext("2d")!;
    // Фон не заливаем: PNG остаётся с альфа-каналом.
    ctx.scale(scale, scale);
    ctx.drawImage(img, 0, 0);
    const dataUrl = canvas.toDataURL("image/png");
    return { dataUrl, width: imgW, height: imgH };
  } finally {
    URL.revokeObjectURL(url);
  }
}

export async function renderDiagramPng(puml: string): Promise<RenderedPng> {
  const svg = await renderPuml(puml, "light", true);
  if (!svg) throw new Error("Не удалось отрендерить схему");
  return svgToPng(svg, 2);
}

function fitRect(imgW: number, imgH: number, boxW: number, boxH: number) {
  const s = Math.min(boxW / imgW, boxH / imgH);
  return { w: imgW * s, h: imgH * s };
}

const FONT = "Arial";

function addTextSlide(
  pptx: PptxGenJS,
  slide: Slide,
  idx: number,
  total: number
): void {
  const s = pptx.addSlide();
  s.background = { color: "FFFFFF" };

  s.addText("ARCSPACE · АРХИТЕКТУРНЫЙ КОНТУР", {
    x: 0.55, y: 0.32, w: 8.9, h: 0.3,
    fontSize: 9, color: "9AA0A6", fontFace: FONT, charSpacing: 2,
  });

  s.addText(slide.title, {
    x: 0.55, y: 0.78, w: 8.9, h: 1.0,
    fontSize: 26, bold: true, color: "1A1C1E", fontFace: FONT, valign: "middle",
  });

  s.addShape("line", {
    x: 0.55, y: 1.82, w: 2.2, h: 0, line: { color: "22D3EE", width: 2.5 },
  });

  const bullets = (slide.points?.length ? slide.points : [""]).map((p) => ({
    text: p,
    options: {
      bullet: { code: "25AA" },
      fontSize: 15,
      color: "3C4043",
      fontFace: FONT,
      paraSpaceAfter: 10,
      lineSpacingMultiple: 1.15,
    },
  }));
  s.addText(bullets, {
    x: 0.55, y: 2.1, w: 8.9, h: 3.0, valign: "top",
  });

  s.addText(`${idx + 1} / ${total}`, {
    x: 0.55, y: 5.05, w: 4, h: 0.3,
    fontSize: 9, color: "9AA0A6", fontFace: FONT,
  });
}

function addDiagramSlide(
  pptx: PptxGenJS,
  slide: Slide,
  img: RenderedPng
): void {
  const s = pptx.addSlide();
  s.background = { color: "FFFFFF" };

  s.addText("ARCSPACE · АРХИТЕКТУРНЫЙ КОНТУР", {
    x: 0.55, y: 0.32, w: 8.9, h: 0.3,
    fontSize: 9, color: "9AA0A6", fontFace: FONT, charSpacing: 2,
  });

  s.addText(slide.title, {
    x: 0.55, y: 0.78, w: 8.9, h: 0.8,
    fontSize: 22, bold: true, color: "1A1C1E", fontFace: FONT, valign: "middle",
  });

  const { w, h } = fitRect(img.width, img.height, PPTX_W - 1.1, PPTX_H - 2.3);
  const x = (PPTX_W - w) / 2;
  const y = 1.95 + (PPTX_H - 2.3 - h) / 2;
  s.addImage({ data: img.dataUrl, x, y, w, h });
}

export async function exportSlidesPptx(
  slides: Slide[],
  onProgress?: (msg: string) => void
): Promise<void> {
  const pptx = new PptxGenJS();
  pptx.layout = "LAYOUT_16x9";
  pptx.author = "ArcSpace";

  let diagramIdx = 0;
  for (let i = 0; i < slides.length; i++) {
    const slide = slides[i];
    if (slide.puml) {
      diagramIdx++;
      onProgress?.(`Отрисовка схемы ${diagramIdx}…`);
      try {
        const img = await renderDiagramPng(slide.puml);
        addDiagramSlide(pptx, slide, img);
      } catch (err) {
        console.warn("[exportSlidesPptx] diagram render failed", err);
        addTextSlide(pptx, slide, i, slides.length);
      }
    } else {
      addTextSlide(pptx, slide, i, slides.length);
    }
  }

  await pptx.writeFile({ fileName: "arcspace_slides.pptx" });
}

function buildSlideNode(
  slide: Slide,
  idx: number,
  total: number,
  image?: RenderedPng
): HTMLElement {
  const el = document.createElement("div");
  el.style.position = "fixed";
  el.style.left = "-10000px";
  el.style.top = "0";
  el.style.width = `${SLIDE_W}px`;
  el.style.height = `${SLIDE_H}px`;
  el.style.background = "#ffffff";
  el.style.fontFamily = "Arial, Helvetica, sans-serif";
  el.style.boxSizing = "border-box";
  el.style.overflow = "hidden";

  const header = document.createElement("div");
  header.style.position = "absolute";
  header.style.top = "24px";
  header.style.left = "56px";
  header.style.right = "56px";
  header.style.fontSize = "13px";
  header.style.letterSpacing = "2px";
  header.style.color = "#9aa0a6";
  header.style.fontWeight = "bold";
  header.textContent = "ARCSPACE · АРХИТЕКТУРНЫЙ КОНТУР";
  el.appendChild(header);

  if (image) {
    const img = document.createElement("img");
    img.src = image.dataUrl;
    img.style.position = "absolute";
    img.style.top = "100px";
    img.style.left = "64px";
    img.style.width = `${SLIDE_W - 128}px`;
    img.style.height = `${SLIDE_H - 150}px`;
    img.style.objectFit = "contain";
    img.style.background = "#ffffff";
    el.appendChild(img);
  } else {
    const title = document.createElement("div");
    title.style.position = "absolute";
    title.style.top = "88px";
    title.style.left = "56px";
    title.style.right = "56px";
    title.style.fontSize = "38px";
    title.style.fontWeight = "bold";
    title.style.color = "#1a1c1e";
    title.textContent = slide.title;
    el.appendChild(title);

    const rule = document.createElement("div");
    rule.style.position = "absolute";
    rule.style.top = "178px";
    rule.style.left = "56px";
    rule.style.width = "180px";
    rule.style.height = "4px";
    rule.style.background = "#22d3ee";
    el.appendChild(rule);

    const list = document.createElement("div");
    list.style.position = "absolute";
    list.style.top = "220px";
    list.style.left = "56px";
    list.style.right = "56px";
    list.style.bottom = "96px";
    list.style.fontSize = "21px";
    list.style.lineHeight = "1.5";
    list.style.color = "#3c4043";
    list.style.overflow = "hidden";
    const points = slide.points?.length ? slide.points : [];
    points.forEach((p) => {
      const row = document.createElement("div");
      row.style.display = "flex";
      row.style.alignItems = "flex-start";
      row.style.gap = "16px";
      row.style.marginBottom = "18px";
      const mark = document.createElement("span");
      mark.style.color = "#22d3ee";
      mark.style.fontSize = "16px";
      mark.style.lineHeight = "1.6";
      mark.textContent = "\u25AA";
      const text = document.createElement("span");
      text.style.flex = "1";
      text.textContent = p;
      row.appendChild(mark);
      row.appendChild(text);
      list.appendChild(row);
    });
    el.appendChild(list);
  }

  const footer = document.createElement("div");
  footer.style.position = "absolute";
  footer.style.bottom = "28px";
  footer.style.left = "56px";
  footer.style.fontSize = "12px";
  footer.style.color = "#9aa0a6";
  footer.textContent = `${idx + 1} / ${total}`;
  el.appendChild(footer);

  return el;
}

async function slideToPngDataUrl(el: HTMLElement): Promise<string> {
  document.body.appendChild(el);
  try {
    await new Promise((r) => setTimeout(r, 60));
    const canvas = await html2canvas(el, {
      background: "#ffffff",
      logging: false,
      useCORS: true,
    });
    return canvas.toDataURL("image/png");
  } finally {
    el.remove();
  }
}

export async function exportSlidesPdf(
  slides: Slide[],
  onProgress?: (msg: string) => void
): Promise<void> {
  const doc = new jsPDF({
    orientation: "landscape",
    unit: "px",
    format: [SLIDE_W, SLIDE_H],
    compress: true,
    hotfixes: ["px_scaling"],
  });

  let diagramIdx = 0;
  for (let i = 0; i < slides.length; i++) {
    const slide = slides[i];
    if (i > 0) doc.addPage([SLIDE_W, SLIDE_H], "landscape");

    let image: RenderedPng | undefined;
    if (slide.puml) {
      diagramIdx++;
      onProgress?.(`Отрисовка схемы ${diagramIdx}…`);
      try {
        image = await renderDiagramPng(slide.puml);
      } catch (err) {
        console.warn("[exportSlidesPdf] diagram render failed", err);
      }
    }

    const node = buildSlideNode(slide, i, slides.length, image);
    const dataUrl = await slideToPngDataUrl(node);
    doc.addImage(dataUrl, "PNG", 0, 0, SLIDE_W, SLIDE_H, undefined, "FAST");
  }

  doc.save("arcspace_slides.pdf");
}
