import { useMemo, useState } from "react";
import { marked } from "marked";
import DOMPurify from "dompurify";
import { Check, Copy, Download, FileText, ListTree } from "lucide-react";
import type { PrdSource } from "../domain/prd";

// Раздел «PRD»: исходные требования проекта в том виде, в каком их загрузили.
// Markdown — отрисованный документ (GFM: таблицы, списки, код), «Текст» —
// исходник как есть. HTML из markdown очищается DOMPurify.

export type PrdViewMode = "markdown" | "text";
const MODE_KEY = "prd-view-mode";

function loadMode(): PrdViewMode {
  try {
    return localStorage.getItem(MODE_KEY) === "text" ? "text" : "markdown";
  } catch {
    return "markdown";
  }
}

function saveMode(m: PrdViewMode) {
  try {
    localStorage.setItem(MODE_KEY, m);
  } catch {
    /* хранилище недоступно — режим просто не запомнится */
  }
}

export interface TocItem {
  id: string;
  text: string;
  level: number;
}

function slug(text: string): string {
  const s = text.toLowerCase().replace(/ё/g, "е").replace(/[^a-zа-я0-9]+/gi, "-").replace(/^-+|-+$/g, "");
  return s || "section";
}

/** Markdown → безопасный HTML + оглавление (h1–h3 получают id для якорей). */
export function renderPrdMarkdown(text: string): { html: string; toc: TocItem[] } {
  const raw = marked.parse(text, { gfm: true, breaks: false, async: false }) as string;
  const clean = DOMPurify.sanitize(raw, { USE_PROFILES: { html: true } });
  const doc = new DOMParser().parseFromString(`<div>${clean}</div>`, "text/html");
  const root = doc.body.firstElementChild as HTMLElement;
  const used = new Map<string, number>();
  const toc: TocItem[] = [];
  root.querySelectorAll("h1, h2, h3").forEach((h) => {
    const text = (h.textContent ?? "").trim();
    const base = `prd-${slug(text)}`;
    const n = used.get(base) ?? 0;
    used.set(base, n + 1);
    const id = n ? `${base}-${n + 1}` : base;
    h.id = id;
    toc.push({ id, text, level: Number(h.tagName[1]) });
  });
  root.querySelectorAll("a[href]").forEach((a) => {
    a.setAttribute("target", "_blank");
    a.setAttribute("rel", "noopener noreferrer");
  });
  return { html: root.innerHTML, toc };
}

/** Похоже ли на markdown — чтобы по умолчанию не «рендерить» простой текст. */
export function looksLikeMarkdown(text: string): boolean {
  return /^(#{1,6}\s|[-*+]\s|\d+\.\s|>\s|\|.*\||```)/m.test(text);
}

interface PrdViewProps {
  requirements: string;
  source?: PrdSource | null;
  projectName?: string;
}

export function PrdView({ requirements, source, projectName }: PrdViewProps) {
  const text = requirements ?? "";
  const isMarkdown = useMemo(() => looksLikeMarkdown(text), [text]);
  const [mode, setMode] = useState<PrdViewMode>(() => loadMode());
  const [copied, setCopied] = useState(false);
  const rendered = useMemo(() => (mode === "markdown" && text ? renderPrdMarkdown(text) : null), [mode, text]);
  const stats = useMemo(() => ({
    chars: text.length,
    words: (text.match(/\S+/g) ?? []).length,
    lines: text ? text.split("\n").length : 0,
  }), [text]);

  const choose = (m: PrdViewMode) => { setMode(m); saveMode(m); };

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      /* буфер обмена недоступен (http, права) — без сообщения */
    }
  };

  const download = () => {
    const name = source?.fileName?.trim() || `${(projectName || "prd").replace(/[\\/:*?"<>|]+/g, "_").slice(0, 80)}.md`;
    const url = URL.createObjectURL(new Blob([text], { type: "text/markdown;charset=utf-8" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 0);
  };

  if (!text.trim()) {
    return (
      <div className="h-full flex items-center justify-center p-8">
        <div className="text-center max-w-md">
          <FileText className="w-8 h-8 text-muted mx-auto mb-3" />
          <p className="text-[13px] text-secondary">Для этого проекта PRD не сохранён.</p>
          <p className="text-[12px] text-muted mt-1">Требования сохраняются при анализе — загрузите PRD на стартовой странице.</p>
        </div>
      </div>
    );
  }

  const uploaded = source?.uploadedAt ? new Date(source.uploadedAt) : null;
  const seg = (active: boolean) =>
    `px-2.5 py-1 rounded text-[11.25px] font-mono uppercase tracking-wider transition-colors cursor-pointer focus-ring ${
      active ? "bg-[var(--accent-bg)] text-[var(--accent)]" : "text-secondary hover:text-primary"
    }`;
  const toc = rendered?.toc ?? [];
  const showToc = mode === "markdown" && toc.length >= 3;

  return (
    <div className="h-full flex flex-col min-h-0" data-testid="prd-view">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 px-4 py-2 bg-panel border-b border-subtle shrink-0">
        <span className="flex items-center gap-1.5 text-[11.25px] font-mono uppercase tracking-wider text-secondary">
          <FileText className="w-3.5 h-3.5 text-cyan-400" /> PRD
        </span>
        {source?.fileName && <span className="badge badge-neutral font-mono normal-case" title="Загруженный файл">{source.fileName}</span>}
        {source?.system === "sirin" && (
          <a href={source.url} target="_blank" rel="noreferrer" className="badge badge-info font-mono normal-case hover:underline" data-testid="prd-sirin"
            title={`PRD из Сирин (SalesWiki): ${source.title ?? ""}${source.revisionId ? ` · ревизия ${source.revisionId}` : ""}`}>
            Сирин{source.revision ? ` · ревизия ${source.revision}` : ""}
          </a>
        )}
        <span className="text-[11.25px] font-mono text-muted">
          {stats.chars.toLocaleString("ru-RU")} симв. · {stats.words.toLocaleString("ru-RU")} слов · {stats.lines.toLocaleString("ru-RU")} строк
          {uploaded && !Number.isNaN(uploaded.getTime()) && <> · загружен {uploaded.toLocaleString("ru-RU", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" })}</>}
        </span>
        <span className="ml-auto flex items-center gap-2">
          <span className="flex items-center gap-0.5 rounded-md border border-[var(--border-color)] p-0.5" role="radiogroup" aria-label="Вид PRD">
            <button type="button" role="radio" aria-checked={mode === "markdown"} className={seg(mode === "markdown")} onClick={() => choose("markdown")}
              title={isMarkdown ? "Отрисованный markdown" : "Текст без разметки markdown — отрисовка почти не изменит вид"}>
              Markdown
            </button>
            <button type="button" role="radio" aria-checked={mode === "text"} className={seg(mode === "text")} onClick={() => choose("text")} title="Исходный текст как есть">
              Текст
            </button>
          </span>
          <button type="button" onClick={copy} className="flex items-center gap-1 px-2 py-1 rounded text-[11.25px] font-mono text-secondary hover:text-primary cursor-pointer focus-ring" title="Скопировать PRD">
            {copied ? <Check className="w-3.5 h-3.5 text-success" /> : <Copy className="w-3.5 h-3.5" />} {copied ? "Скопировано" : "Копировать"}
          </button>
          <button type="button" onClick={download} className="flex items-center gap-1 px-2 py-1 rounded text-[11.25px] font-mono text-secondary hover:text-primary cursor-pointer focus-ring" title="Скачать PRD">
            <Download className="w-3.5 h-3.5" /> Скачать
          </button>
        </span>
      </div>

      <div className="flex-1 min-h-0 flex">
        {showToc && (
          <nav aria-label="Содержание PRD" className="hidden lg:block w-64 shrink-0 overflow-y-auto border-r border-subtle bg-panel/40 px-3 py-4">
            <p className="flex items-center gap-1.5 text-[10.5px] font-mono uppercase tracking-wider text-muted mb-2">
              <ListTree className="w-3 h-3" /> Содержание
            </p>
            <ul className="space-y-0.5">
              {toc.map((t) => (
                <li key={t.id} style={{ paddingLeft: (t.level - 1) * 10 }}>
                  <a
                    href={`#${t.id}`}
                    onClick={(e) => { e.preventDefault(); document.getElementById(t.id)?.scrollIntoView({ behavior: "smooth", block: "start" }); }}
                    className={`block truncate rounded px-1.5 py-0.5 text-[12px] hover:bg-[var(--accent-bg)] hover:text-[var(--accent)] ${t.level === 1 ? "text-primary font-medium" : "text-secondary"}`}
                    title={t.text}
                  >
                    {t.text}
                  </a>
                </li>
              ))}
            </ul>
          </nav>
        )}
        <div className="flex-1 min-w-0 overflow-y-auto">
          {mode === "markdown" && rendered ? (
            <article className="prd-markdown mx-auto max-w-4xl px-6 py-6" dangerouslySetInnerHTML={{ __html: rendered.html }} />
          ) : (
            <pre className="prd-text px-6 py-6 text-[13px] leading-relaxed text-primary font-mono whitespace-pre-wrap break-words" aria-label="Исходный текст PRD">{text}</pre>
          )}
        </div>
      </div>
    </div>
  );
}
