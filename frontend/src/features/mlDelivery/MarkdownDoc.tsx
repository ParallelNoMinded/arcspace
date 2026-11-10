// Документ в виде отрендеренного Markdown; «Править» (или двойной клик) превращает его в поле ввода
// на том же месте. Ctrl/⌘+Enter сохраняет, Esc отменяет.

import { useMemo, useState } from "react";
import { renderPrdMarkdown } from "../../components/PrdView";

interface Props {
  markdown: string;
  busy?: boolean;
  onSave: (markdown: string) => Promise<void>;
}

// YAML-шапка шаблона (--- tags/status/date ---) в просмотре только мешает; в редакторе она остаётся.
export const stripFrontMatter = (md: string) => md.replace(/^\s*---\n[\s\S]*?\n---\s*\n/, "");

export function MarkdownDoc({ markdown, busy, onSave }: Props) {
  const [draft, setDraft] = useState<string | null>(null);
  // TBD подсвечиваем только в отображении; в редакторе текст не меняется.
  const html = useMemo(() => renderPrdMarkdown(stripFrontMatter(markdown).replace(/\bTBD\b/g, "<mark>TBD</mark>")).html, [markdown]);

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
        <article className="prd-markdown px-5 py-4 max-h-[32rem] overflow-auto" title="Двойной клик — править"
          onDoubleClick={() => setDraft(markdown)} dangerouslySetInnerHTML={{ __html: html }} />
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
