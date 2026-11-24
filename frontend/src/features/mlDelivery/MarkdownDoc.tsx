// Документ в виде отрендеренного Markdown; «Править» (или двойной клик) превращает его в поле ввода
// на том же месте. Ctrl/⌘+Enter сохраняет, Esc отменяет.

import { useEffect, useMemo, useRef, useState } from "react";
import { renderPrdMarkdown } from "../../components/PrdView";

/** Замечание проверки согласованности, привязанное к цитате из этого документа. */
export interface DocNote { message: string; quote: string }

interface Props {
  markdown: string;
  notes?: DocNote[];
  busy?: boolean;
  onSave: (markdown: string) => Promise<void>;
}

// YAML-шапка шаблона (--- tags/status/date ---) в просмотре только мешает; в редакторе она остаётся.
export const stripFrontMatter = (md: string) => md.replace(/^\s*---\n[\s\S]*?\n---\s*\n/, "");

export function MarkdownDoc({ markdown, notes = [], busy, onSave }: Props) {
  const [draft, setDraft] = useState<string | null>(null);
  const article = useRef<HTMLElement>(null);
  // TBD и места замечаний подсвечиваем только в отображении; в редакторе текст не меняется.
  // shortcut: цитата ищется как точная подстрока исходного Markdown; найти не удалось — замечание уходит в список под документом.
  const { html, lost } = useMemo(() => {
    let src = stripFrontMatter(markdown);
    const lost: DocNote[] = [];
    notes.forEach((n, i) => {
      const at = n.quote ? src.indexOf(n.quote) : -1;
      if (at < 0) { lost.push(n); return; }
      src = `${src.slice(0, at)}<mark data-audit="${i}">${n.quote}</mark>${src.slice(at + n.quote.length)}`;
    });
    return { html: renderPrdMarkdown(src.replace(/\bTBD\b/g, "<mark>TBD</mark>")).html, lost };
  }, [markdown, notes]);

  // Пометка с текстом замечания сразу после блока, в котором найдена цитата.
  useEffect(() => {
    const root = article.current;
    if (!root) return;
    root.querySelectorAll<HTMLElement>("mark[data-audit]").forEach((mark) => {
      const note = notes[Number(mark.dataset.audit)];
      const block = mark.closest("p, li, blockquote, tr, h1, h2, h3, h4, h5, h6");
      if (!note || !block) return;
      const aside = document.createElement("aside");
      aside.setAttribute("data-audit-note", "");
      aside.setAttribute("role", "note");
      aside.style.cssText = "margin:4px 0 10px;padding:4px 10px;border-left:3px solid #d97706;background:rgba(217,119,6,.12);font-size:12.5px;line-height:1.45";
      aside.textContent = `⚑ Замечание проверки согласованности: ${note.message}`;
      if (block.tagName === "LI") block.appendChild(aside);
      else (block.tagName === "TR" ? block.closest("table") ?? block : block).after(aside);
    });
    // React не перерисовывает неизменённый HTML, поэтому вставленное убираем сами.
    return () => root.querySelectorAll("aside[data-audit-note]").forEach((a) => a.remove());
  }, [html, notes]);

  const save = async () => {
    if (draft === null || !draft.trim()) return;
    await onSave(draft);
    setDraft(null);
  };

  if (draft === null) {
    return (
      <div className="relative rounded-md border border-[var(--border-color)]">
        <button type="button" onClick={() => setDraft(markdown)}
          className="absolute top-2 right-2 h-7 px-2.5 rounded-md border border-[var(--border-color)] bg-panel text-[12px] text-secondary hover:text-primary cursor-pointer">
          Править
        </button>
        <article ref={article} className="prd-markdown px-5 py-4 max-h-[32rem] overflow-auto" title="Двойной клик — править"
          onDoubleClick={() => setDraft(markdown)} dangerouslySetInnerHTML={{ __html: html }} />
        {!!lost.length && (
          <ul className="px-5 pb-3 text-[12.5px] text-secondary list-disc pl-9" aria-label="Замечания без найденного места">
            {lost.map((n, i) => <li key={i}>{n.message}{n.quote && <> — «{n.quote}»</>}</li>)}
          </ul>
        )}
      </div>
    );
  }
  return (
    <div className="space-y-2">
      <textarea value={draft} autoFocus aria-label="Текст документа" onChange={(e) => setDraft(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Escape") setDraft(null);
          if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) void save();
        }}
        rows={Math.min(40, Math.max(12, draft.split("\n").length + 1))}
        className="w-full px-4 py-3 rounded-md border border-[var(--border-color)] bg-transparent text-[12.5px] text-primary font-mono leading-relaxed" />
      <div className="flex gap-2 items-center">
        <button type="button" disabled={busy || !draft.trim() || draft === markdown} onClick={() => void save()}
          className="h-8 px-3 rounded-md border border-[var(--border-color)] text-[12.5px] text-primary cursor-pointer disabled:opacity-40">
          Сохранить
        </button>
        <button type="button" onClick={() => setDraft(null)} className="h-8 px-3 text-[12.5px] text-secondary cursor-pointer">Отмена</button>
        <span className="text-[12px] text-secondary">Ctrl/⌘+Enter — сохранить, Esc — отмена. Сохранение снимает утверждение.</span>
      </div>
    </div>
  );
}
