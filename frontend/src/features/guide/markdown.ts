// Markdown статьи руководства → HTML с якорями заголовков (для оглавления
// «На этой странице» и ссылок на раздел). Контент — свои статические файлы.

import { marked } from "marked";

export interface Heading {
  id: string;
  text: string;
  level: 2 | 3;
}

/** id якоря из текста заголовка (кириллица сохраняется). */
export function slugify(text: string): string {
  return text
    .toLowerCase()
    .replace(/<[^>]+>/g, "")
    .replace(/[^\p{L}\p{N}\s-]/gu, "")
    .trim()
    .replace(/\s+/g, "-");
}

function decode(html: string): string {
  return html
    .replace(/<[^>]+>/g, "")
    .replace(/&amp;/g, "&")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'");
}

/** HTML статьи и заголовки h2/h3 с уникальными id. */
export function renderGuide(md: string): { html: string; headings: Heading[]; title: string } {
  const raw = marked.parse(md, { async: false, gfm: true }) as string;
  const headings: Heading[] = [];
  const used = new Map<string, number>();
  let title = "";
  const html = raw.replace(/<h([1-3])>([\s\S]*?)<\/h\1>/g, (_m, lvl: string, inner: string) => {
    const text = decode(inner).trim();
    if (lvl === "1") {
      title ||= text;
      return `<h1>${inner}</h1>`;
    }
    let id = slugify(text) || "section";
    const n = used.get(id) ?? 0;
    used.set(id, n + 1);
    if (n > 0) id = `${id}-${n}`;
    headings.push({ id, text, level: Number(lvl) as 2 | 3 });
    return `<h${lvl} id="${id}">${inner}</h${lvl}>`;
  });
  return { html, headings, title };
}

/** Текст статьи без разметки — для поиска. */
export function plainText(md: string): string {
  return md
    .replace(/```[\s\S]*?```/g, " ")
    .replace(/[#>*_`|[\]()-]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}
