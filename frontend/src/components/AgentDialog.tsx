import { useEffect, useRef, useState } from "react";
import { Bot, Check, MessageCircle, Plus, RefreshCw, Send, Trash2, User, X } from "lucide-react";
import { AgentChatProvider, type AgentScope, useAgentChat } from "../context/AgentChatContext";
import { renderPuml } from "../services/api";
import { mlDeliveryApi } from "../features/mlDelivery/api";
import { useTheme } from "../context/ThemeContext";

type Props = {
  scope: AgentScope;
  activeProvider: string | null;
  activeModel: string | null;
  onApplyDiagram?: (tab: NonNullable<AgentScope["diagramTab"]>, pumlCode: string) => void;
};

export function AgentDialog({ scope, activeProvider, activeModel, onApplyDiagram }: Props) {
  const [open, setOpen] = useState(false);
  return <>
    {!open && <button type="button" onClick={() => setOpen(true)} aria-label="Открыть помощника" title="Помощник по текущему проекту" className="fixed bottom-5 right-5 z-40 flex h-12 w-12 items-center justify-center rounded-full border border-cyan-700/70 bg-cyan-950 text-cyan-300 shadow-lg shadow-cyan-950/50 hover:bg-cyan-900"><MessageCircle className="h-5 w-5" /></button>}
    {open && <AgentChatProvider scope={scope} activeProvider={activeProvider} activeModel={activeModel}><Chat onClose={() => setOpen(false)} scope={scope} onApplyDiagram={onApplyDiagram} /></AgentChatProvider>}
  </>;
}

function pumlProposal(text: string): string | null {
  const match = text.match(/```puml\s*([\s\S]*?)```/i);
  return match?.[1]?.trim() || null;
}

// Модель отдаёт документ целиком в блоке ```markdown; внутри документа могут быть свои блоки кода,
// поэтому конец — последняя тройная кавычка, а не первая.
export function mlDocProposal(text: string): { markdown: string; rest: string } | null {
  const open = /```(?:markdown|md)[ \t]*\r?\n/i.exec(text);
  if (!open) return null;
  const start = open.index + open[0].length;
  const end = text.lastIndexOf("```");
  if (end <= start) return null;
  const markdown = text.slice(start, end).trim();
  return markdown ? { markdown, rest: (text.slice(0, open.index) + text.slice(end + 3)).trim() } : null;
}

function MLDocProposal({ projectId, num, markdown }: { projectId: string; num: string; markdown: string }) {
  const [state, setState] = useState<"idle" | "busy" | "done">("idle");
  const [error, setError] = useState("");
  const apply = async () => {
    setState("busy"); setError("");
    try {
      await mlDeliveryApi.saveDoc(projectId, num, markdown);
      window.dispatchEvent(new CustomEvent("arcspace:ml-doc-changed", { detail: { projectId } }));
      setState("done");
    } catch (e) { setError(e instanceof Error ? e.message : String(e)); setState("idle"); }
  };
  return <div className="mt-2">
    <details className="rounded border border-panel bg-page"><summary className="cursor-pointer px-2 py-1 text-xs text-secondary">Предложенная версия документа {num} ({markdown.length} симв.)</summary><pre className="max-h-64 overflow-auto whitespace-pre-wrap p-2 text-[11px] text-secondary">{markdown}</pre></details>
    <button type="button" disabled={state !== "idle"} onClick={() => void apply()} title="Заменит текст документа; утверждение документов будет снято" className="mt-2 inline-flex items-center gap-1.5 rounded border border-cyan-700/70 bg-cyan-950 px-2 py-1 text-xs text-cyan-300 hover:bg-cyan-900 disabled:opacity-50"><Check className="h-3.5 w-3.5" />{state === "done" ? `Документ ${num} обновлён` : `Применить к документу ${num}`}</button>
    {error && <p className="mt-1 text-xs text-red-400">{error}</p>}
  </div>;
}

function DiagramPreview({ code }: { code: string }) {
  const { theme } = useTheme();
  const [svg, setSvg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    let cancelled = false;
    setSvg(null); setError(null);
    void renderPuml(code, theme).then((result) => { if (!cancelled) setSvg(result); }).catch(() => { if (!cancelled) setError("Не удалось отрисовать предложение"); });
    return () => { cancelled = true; };
  }, [code, theme]);
  return <div className="mt-2 overflow-hidden rounded border border-panel bg-page p-2" aria-label="Предпросмотр схемы">
    {svg ? <div className="max-h-48 overflow-auto [&_svg]:h-auto [&_svg]:max-w-none" dangerouslySetInnerHTML={{ __html: svg }} /> : <p className="text-[11px] text-muted">{error || "Отрисовываем схему…"}</p>}
  </div>;
}

function Chat({ onClose, scope, onApplyDiagram }: { onClose: () => void; scope: AgentScope; onApplyDiagram?: Props["onApplyDiagram"] }) {
  const { msgs, input, setInput, busy, status, threads, thread, selectedModel, models, selectModel, send, newThread, switchThread, deleteThread, bottomRef } = useAgentChat();
  const ref = useRef<HTMLTextAreaElement>(null);
  useEffect(() => { ref.current?.focus(); }, []);
  const contextLabel = scope.projectName ? `Контекст: ${scope.projectName}${scope.page ? ` · ${scope.page}` : ""}` : "Откройте проект для контекста";

  return <section role="dialog" aria-label="Помощник по проекту" className="fixed bottom-5 right-5 z-50 flex h-[min(76dvh,680px)] w-[min(calc(100vw-2rem),460px)] flex-col overflow-hidden rounded-2xl border border-panel bg-page shadow-2xl shadow-black/50">
    <header className="flex items-center gap-2 border-b border-panel bg-panel/90 px-4 py-3">
      <span className={`h-2 w-2 rounded-full ${status === "online" ? "bg-emerald-400" : status === "offline" ? "bg-red-400" : "animate-pulse bg-amber-400"}`} />
      <Bot className="h-4 w-4 text-cyan-400" />
      <div className="min-w-0 flex-1"><h2 className="text-sm font-semibold text-heading">Помощник</h2><p className="truncate text-[11px] text-muted" title={contextLabel}>{contextLabel}</p></div>
      <button onClick={() => void newThread()} title="Новый диалог" className="p-1.5 text-cyan-400"><Plus className="h-4 w-4" /></button>
      <button onClick={onClose} aria-label="Закрыть помощника" className="p-1.5 text-muted"><X className="h-4 w-4" /></button>
    </header>
    <div className="border-b border-panel p-2"><label className="mb-1 block text-[10px] font-medium uppercase tracking-wide text-muted" htmlFor="agent-thread-history">История диалогов</label><select id="agent-thread-history" aria-label="Выбрать диалог из истории" value={thread?.id ?? ""} onChange={(e) => void switchThread(e.target.value)} className="w-full rounded border border-panel bg-elevated px-2 py-1.5 text-xs text-secondary">{threads.map((t) => <option key={t.id} value={t.id}>{t.title ? `Диалог: ${t.title}` : "Новый диалог"}</option>)}</select></div>
    <div className="min-h-0 flex-1 overflow-y-auto p-4">{msgs.length === 0 ? <div className="flex h-full flex-col items-center justify-center text-center"><Bot className="mb-3 h-10 w-10 text-cyan-800" /><p className="max-w-xs text-sm text-secondary">Спросите о текущей странице, схеме или проекте.</p></div> : <div className="space-y-4">{msgs.map((m, i) => {
      const diagramTab = m.diagramTab;
      const proposal = m.role === "assistant" && diagramTab ? pumlProposal(m.content) : null;
      const mlProp = m.role === "assistant" && m.mlDoc ? mlDocProposal(m.content) : null;
      const responseText = proposal ? m.content.replace(/```puml\s*[\s\S]*?```/i, "").trim() : mlProp ? mlProp.rest : m.content;
      return <div key={i} className="flex gap-2.5"><div className={`mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-full ${m.role === "user" ? "bg-elevated" : "bg-cyan-950"}`}>{m.role === "user" ? <User className="h-3.5 w-3.5" /> : <Bot className="h-3.5 w-3.5 text-cyan-400" />}</div><div className="min-w-0 flex-1"><p className="whitespace-pre-wrap break-words text-[13px] leading-relaxed text-secondary">{responseText}</p>{proposal && <DiagramPreview code={proposal} />}{proposal && diagramTab && onApplyDiagram && <button type="button" onClick={() => onApplyDiagram(diagramTab, proposal)} className="mt-2 inline-flex items-center gap-1.5 rounded border border-cyan-700/70 bg-cyan-950 px-2 py-1 text-xs text-cyan-300 hover:bg-cyan-900"><Check className="h-3.5 w-3.5" />Применить предложение к {diagramTab.toUpperCase()}</button>}{mlProp && m.mlDoc && <MLDocProposal projectId={scope.projectId} num={m.mlDoc} markdown={mlProp.markdown} />}</div></div>;
    })}<div ref={bottomRef} /></div>}</div>
    <footer className="border-t border-panel bg-panel/60 p-3"><div className="flex gap-2"><textarea ref={ref} value={input} onChange={(e) => setInput(e.target.value)} onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); void send(); } }} placeholder="Напишите помощнику…" rows={2} className="min-h-10 flex-1 resize-none rounded-lg border border-panel bg-page px-3 py-2 text-xs outline-none focus:border-cyan-700" /><button onClick={() => void send()} disabled={busy || !input.trim()} aria-label="Отправить" className="flex w-10 items-center justify-center rounded-lg border border-cyan-800/60 bg-cyan-950 text-cyan-300 disabled:border-panel disabled:bg-elevated">{busy ? <RefreshCw className="h-4 w-4 animate-spin" /> : <Send className="h-4 w-4" />}</button></div><div className="mt-2 flex justify-between gap-2 text-[10px] text-muted"><select aria-label="Модель помощника" value={selectedModel} onChange={(e) => void selectModel(e.target.value)} disabled={busy} className="min-w-0 max-w-[280px] cursor-pointer truncate bg-transparent text-cyan-300 outline-none hover:text-cyan-200 disabled:cursor-not-allowed"><option value="">Модель выбирается автоматически</option>{models.map((item) => <option key={item.id} value={item.id}>{item.id}</option>)}</select>{thread && <button onClick={() => void deleteThread(thread.id)} className="flex shrink-0 items-center gap-1 hover:text-red-400"><Trash2 className="h-3 w-3" />Удалить</button>}</div></footer>
  </section>;
}
