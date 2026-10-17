// Руководство в стиле GitBook: навигация по группам слева, статья в центре,
// «На этой странице» справа, поиск по всем статьям, «назад / вперёд» внизу.

import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { ArrowLeft, ArrowRight, BookOpen, GraduationCap, Search, X } from "lucide-react";
import { CHAPTERS, GROUPS, chapterBySlug } from "./chapters";
import { plainText, renderGuide } from "./markdown";
import { useGoBack } from "../../hooks/useGoBack";
import { openOnboarding } from "../../services/onboardingApi";

const PROSE = [
  "[&_h1]:text-[28px] [&_h1]:font-semibold [&_h1]:text-heading [&_h1]:mb-4",
  "[&_h2]:text-[20px] [&_h2]:font-semibold [&_h2]:text-heading [&_h2]:mt-8 [&_h2]:mb-3 [&_h2]:scroll-mt-20",
  "[&_h3]:text-[16px] [&_h3]:font-semibold [&_h3]:text-heading [&_h3]:mt-6 [&_h3]:mb-2 [&_h3]:scroll-mt-20",
  "[&_p]:my-3 [&_p]:leading-relaxed [&_ul]:my-3 [&_ul]:pl-5 [&_ul]:list-disc [&_ol]:my-3 [&_ol]:pl-5 [&_ol]:list-decimal [&_li]:my-1",
  "[&_table]:w-full [&_table]:my-4 [&_table]:text-[13.5px] [&_th]:text-left [&_th]:font-semibold [&_th]:border-b [&_th]:border-[var(--border-color)] [&_th]:px-2 [&_th]:py-1.5",
  "[&_td]:border-b [&_td]:border-[var(--border-subtle)] [&_td]:px-2 [&_td]:py-1.5 [&_td]:align-top",
  "[&_code]:font-mono [&_code]:text-[12.5px] [&_code]:px-1 [&_code]:rounded [&_code]:bg-elevated",
  "[&_blockquote]:my-4 [&_blockquote]:border-l-4 [&_blockquote]:border-[var(--accent)] [&_blockquote]:pl-4 [&_blockquote]:text-secondary",
  "[&_strong]:text-primary [&_a]:text-[var(--accent)]",
].join(" ");

export function GuidePage() {
  const { slug } = useParams<{ slug: string }>();
  const navigate = useNavigate();
  const goBack = useGoBack();
  const chapter = chapterBySlug(slug);
  const { html, headings, title } = useMemo(() => renderGuide(chapter.md), [chapter]);
  const [query, setQuery] = useState("");
  // Корень приложения — h-screen overflow-hidden: страница прокручивает себя сама.
  const scrollRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    document.title = `${title} — Руководство ArcSpace`;
    scrollRef.current?.scrollTo?.({ top: 0 });
  }, [title]);

  const index = useMemo(() => CHAPTERS.map((c) => ({ c, text: plainText(c.md).toLowerCase() })), []);
  const results = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (q.length < 2) return [];
    return index.filter((x) => x.text.includes(q) || x.c.nav.toLowerCase().includes(q)).map((x) => {
      const at = x.text.indexOf(q);
      const snippet = at >= 0 ? "…" + x.text.slice(Math.max(0, at - 40), at + 80) + "…" : "";
      return { c: x.c, snippet };
    });
  }, [query, index]);

  const pos = CHAPTERS.findIndex((c) => c.slug === chapter.slug);
  const prev = CHAPTERS[pos - 1];
  const next = CHAPTERS[pos + 1];
  const open = (s: string) => { setQuery(""); navigate(`/guide/${s}`); };

  return (
    <div ref={scrollRef} className="h-dvh overflow-y-auto bg-page text-primary">
      <header className="sticky top-0 z-20 h-14 border-b border-panel bg-panel/80 backdrop-blur flex items-center gap-4 px-5">
        <button type="button" onClick={goBack} className="flex items-center gap-2 text-[13px] text-secondary hover:text-primary cursor-pointer" title="На предыдущую страницу">
          <ArrowLeft className="w-4 h-4" />Назад
        </button>
        <div className="flex items-center gap-2 text-heading font-semibold"><BookOpen className="w-4 h-4 text-[var(--accent)]" />Руководство</div>
        <button type="button" onClick={openOnboarding} title="Пройти обучение ещё раз: всплывающие подсказки по интерфейсу"
          className="ml-auto shrink-0 h-8 px-3 flex items-center gap-1.5 rounded-md border border-panel bg-elevated text-[13px] text-primary hover:border-[var(--accent)] cursor-pointer">
          <GraduationCap className="w-4 h-4 text-[var(--accent)]" /><span className="hidden sm:inline">Пройти обучение</span>
        </button>
        <div className="relative w-full max-w-sm">
          <Search className="w-4 h-4 absolute left-2.5 top-2 text-muted" />
          <input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Поиск по руководству" aria-label="Поиск по руководству"
            className="w-full h-8 pl-8 pr-8 rounded-md border border-[var(--border-color)] bg-transparent text-[13px]" />
          {query && <button type="button" aria-label="Очистить поиск" onClick={() => setQuery("")} className="absolute right-2 top-2 text-muted cursor-pointer"><X className="w-4 h-4" /></button>}
          {query.trim().length >= 2 && (
            <div role="listbox" aria-label="Результаты поиска" className="absolute right-0 left-0 top-9 max-h-96 overflow-auto rounded-md border border-panel bg-panel shadow-lg">
              {results.length === 0 && <p className="px-3 py-2 text-[12.5px] text-muted">Ничего не найдено.</p>}
              {results.map(({ c, snippet }) => (
                <button key={c.slug} type="button" role="option" aria-selected={false} onClick={() => open(c.slug)} className="block w-full text-left px-3 py-2 border-t border-[var(--border-subtle)] first:border-t-0 hover:bg-elevated cursor-pointer">
                  <div className="text-[13px] text-primary">{c.nav}</div>
                  {snippet && <div className="text-[11.5px] text-muted truncate">{snippet}</div>}
                </button>
              ))}
            </div>
          )}
        </div>
      </header>

      <div className="max-w-[1400px] mx-auto grid grid-cols-1 lg:grid-cols-[260px_minmax(0,1fr)_220px] gap-8 px-5">
        <nav aria-label="Разделы руководства" className="hidden lg:block sticky top-14 self-start max-h-[calc(100vh-56px)] overflow-y-auto py-6">
          {GROUPS.map((g) => (
            <div key={g} className="mb-5">
              <div className="text-[11px] uppercase tracking-wider text-muted mb-1.5">{g}</div>
              <ul>
                {CHAPTERS.filter((c) => c.group === g).map((c) => (
                  <li key={c.slug}>
                    <button type="button" onClick={() => open(c.slug)} aria-current={c.slug === chapter.slug ? "page" : undefined}
                      className={`w-full text-left px-2.5 py-1.5 rounded-md text-[13.5px] cursor-pointer ${c.slug === chapter.slug ? "bg-[var(--accent)]/10 text-[var(--accent)] font-medium" : "text-secondary hover:text-primary hover:bg-elevated"}`}>
                      {c.nav}
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>

        <main className="py-8 min-w-0">
          <div className="lg:hidden mb-4">
            <select aria-label="Статья" value={chapter.slug} onChange={(e) => open(e.target.value)} className="w-full h-9 px-2 rounded-md border border-[var(--border-color)] bg-transparent text-[13px]">
              {CHAPTERS.map((c) => <option key={c.slug} value={c.slug}>{c.group} · {c.nav}</option>)}
            </select>
          </div>
          <div className="text-[12px] text-muted mb-2">{chapter.group}</div>
          <article className={`max-w-3xl text-[15px] text-secondary ${PROSE}`} dangerouslySetInnerHTML={{ __html: html }} />
          <div className="max-w-3xl mt-10 pt-5 border-t border-[var(--border-subtle)] grid grid-cols-2 gap-3">
            {prev ? (
              <button type="button" onClick={() => open(prev.slug)} className="text-left rounded-lg border border-panel px-4 py-3 hover:border-[var(--accent)] cursor-pointer">
                <div className="text-[11.5px] text-muted flex items-center gap-1"><ArrowLeft className="w-3 h-3" />Предыдущая статья</div>
                <div className="text-[13.5px] text-primary">{prev.nav}</div>
              </button>
            ) : <span />}
            {next && (
              <button type="button" onClick={() => open(next.slug)} className="text-right rounded-lg border border-panel px-4 py-3 hover:border-[var(--accent)] cursor-pointer">
                <div className="text-[11.5px] text-muted flex items-center justify-end gap-1">Следующая статья<ArrowRight className="w-3 h-3" /></div>
                <div className="text-[13.5px] text-primary">{next.nav}</div>
              </button>
            )}
          </div>
        </main>

        <aside aria-label="На этой странице" className="hidden lg:block sticky top-14 self-start py-8">
          {headings.length > 0 && (
            <>
              <div className="text-[11px] uppercase tracking-wider text-muted mb-2">На этой странице</div>
              <ul className="space-y-1 text-[12.5px]">
                {headings.map((h) => (
                  <li key={h.id} className={h.level === 3 ? "pl-3" : ""}>
                    <a href={`#${h.id}`} onClick={(e) => { e.preventDefault(); document.getElementById(h.id)?.scrollIntoView({ behavior: "smooth" }); }}
                      className="text-secondary hover:text-[var(--accent)]">{h.text}</a>
                  </li>
                ))}
              </ul>
            </>
          )}
        </aside>
      </div>
    </div>
  );
}
