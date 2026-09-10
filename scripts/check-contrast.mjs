// Проверка WCAG-контраста токенов темы ArcSpace (ТЗ п.5, этап E).
// Запуск: node scripts/check-contrast.mjs
// Падает (exit 1), если какая-то пара текст/фон ниже порога:
//   обычный текст ≥ 4.5:1, крупный текст/иконки/графика ≥ 3:1.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const css = readFileSync(join(root, "frontend", "src", "index.css"), "utf8");

// --- парсинг переменных темы ---
function parseTheme(block) {
  const vars = {};
  const re = /--([a-z0-9-]+)\s*:\s*([^;]+);/gi;
  let m;
  while ((m = re.exec(block)) !== null) {
    vars[m[1]] = m[2].trim();
  }
  return vars;
}
const darkBlock = css.match(/\[data-theme="dark"\]\s*\{([\s\S]*?)\n\}/)?.[1] ?? "";
const lightBlock = css.match(/\[data-theme="light"\]\s*\{([\s\S]*?)\n\}/)?.[1] ?? "";
const themes = { dark: parseTheme(darkBlock), light: parseTheme(lightBlock) };

// --- цвета ---
function parseColor(input) {
  const v = input.trim();
  if (v.startsWith("#")) {
    const hex = v.slice(1);
    if (hex.length === 3) {
      return [parseInt(hex[0] + hex[0], 16), parseInt(hex[1] + hex[1], 16), parseInt(hex[2] + hex[2], 16), 1];
    }
    if (hex.length === 6 || hex.length === 8) {
      return [parseInt(hex.slice(0, 2), 16), parseInt(hex.slice(2, 4), 16), parseInt(hex.slice(4, 6), 16), hex.length === 8 ? parseInt(hex.slice(6, 8), 16) / 255 : 1];
    }
  }
  const rgba = v.match(/rgba?\(([^)]+)\)/i);
  if (rgba) {
    const parts = rgba[1].split(/[\s,\/]+/).filter(Boolean).map(Number);
    return [parts[0], parts[1], parts[2], parts[3] ?? 1];
  }
  return null;
}
// alpha-смешение цвета на фоне (для badge/-bg токенов)
function blend(fg, bg) {
  const a = fg[3] * (fg.length === 4 ? 1 : 1);
  return [
    Math.round(fg[0] * a + bg[0] * (1 - a)),
    Math.round(fg[1] * a + bg[1] * (1 - a)),
    Math.round(fg[2] * a + bg[2] * (1 - a)),
    1,
  ];
}
function luminance([r, g, b]) {
  const f = (c) => {
    c /= 255;
    return c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4);
  };
  return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
}
function contrast(fg, bg) {
  const l1 = luminance(fg);
  const l2 = luminance(bg);
  return (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05);
}
function colorOf(theme, name, against) {
  const raw = theme[name];
  if (!raw) return null;
  const c = parseColor(raw);
  if (!c) return null;
  if (c[3] >= 1) return c;
  return blend(c, against);
}

// --- проверяемые пары: [текст, фон, порог, описание] ---
const surfaces = ["bg-page", "bg-panel", "bg-elevated", "bg-input"];
const pairs = [];
for (const surface of surfaces) {
  for (const text of ["text-primary", "text-secondary", "text-muted", "text-heading"]) {
    pairs.push([text, surface, 4.5, `${text} на ${surface} (обычный текст)`]);
  }
  for (const status of ["success", "warning", "danger", "info", "accent"]) {
    pairs.push([status, surface, 4.5, `${status} на ${surface} (текст статуса)`]);
  }
}
// badge: текст статуса на его -bg фоне (bg поверх панели)
for (const status of ["success", "warning", "danger", "info"]) {
  pairs.push([status, `${status}-bg`, 4.5, `badge ${status}: текст на плашке`]);
}

let violations = 0;
for (const [themeName, theme] of Object.entries(themes)) {
  const panel = parseColor(theme["bg-panel"]);
  for (const [fgName, bgName, min, label] of pairs) {
    let bg = parseColor(theme[bgName]);
    if (!bg) continue;
    if (bg[3] < 1) bg = blend(bg, panel);
    const fg = colorOf(theme, fgName, bg);
    if (!fg) {
      console.error(`[${themeName}] ${label}: токен --${fgName} не найден`);
      violations++;
      continue;
    }
    const ratio = contrast(fg, bg);
    const ok = ratio >= min;
    const mark = ok ? "ok  " : "FAIL";
    if (!ok) violations++;
    console.log(`[${themeName}] ${mark} ${label}: ${ratio.toFixed(2)}:1 (минимум ${min})`);
  }
}

console.log(violations === 0 ? "\nВсе пары проходят WCAG." : `\nНарушений: ${violations}`);
process.exit(violations === 0 ? 0 : 1);
