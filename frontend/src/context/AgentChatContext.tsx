import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { addAgentMessage, createAgentThread, deleteAgentThread, fetchFCCHealth, fetchFCCModels, fetchFCCProviders, fetchMyVaultKeys, getAgentThread, listAgentThreads, sendFCCMessage, updateAgentThread, type AgentThread, type FCCModelEntry, type ProviderInfo } from "../services/api";
import type { C4Tab } from "../types";

export interface AgentScope { projectId: string; projectName: string; page: string; diagramTab?: C4Tab; diagramView?: string; mlDoc?: string; }
export interface ChatMsg { role: "user" | "assistant"; content: string; model?: string; tokens?: { in: number; out: number }; diagramTab?: C4Tab; mlDoc?: string; }
interface Value { msgs: ChatMsg[]; input: string; setInput: (v: string) => void; busy: boolean; status: "checking" | "online" | "offline"; threads: AgentThread[]; thread: AgentThread | null; selectedModel: string; models: FCCModelEntry[]; selectModel: (model: string) => Promise<void>; send: () => Promise<void>; newThread: () => Promise<void>; switchThread: (id: string) => Promise<void>; deleteThread: (id: string) => Promise<void>; bottomRef: React.RefObject<HTMLDivElement | null>; }
const Ctx = createContext<Value | null>(null);

export function AgentChatProvider({ scope, activeProvider, activeModel, children }: { scope: AgentScope; activeProvider: string | null; activeModel: string | null; children: ReactNode }) {
  const [msgs, setMsgs] = useState<ChatMsg[]>([]); const [input, setInput] = useState(""); const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState<Value["status"]>("checking"); const [models, setModels] = useState<FCCModelEntry[]>([]); const [providers, setProviders] = useState<ProviderInfo[]>([]);
  const [threads, setThreads] = useState<AgentThread[]>([]); const [thread, setThread] = useState<AgentThread | null>(null); const bottomRef = useRef<HTMLDivElement>(null); const scopeRef = useRef(scope); scopeRef.current = scope;
  const load = useCallback(async () => { const list = await listAgentThreads().catch(() => [] as AgentThread[]); setThreads(list); return list; }, []);
  const saveThread = useCallback(async (current: AgentThread, patch: Partial<AgentThread>) => {
    // API сессий заменяет конфигурацию целиком, поэтому сохраняем остальные
    // поля при любом точечном изменении (например, выборе модели).
    const updated = await updateAgentThread(current.id, { ...current, ...patch });
    setThread((value) => value?.id === updated.id ? updated : value);
    setThreads((value) => value.map((item) => item.id === updated.id ? updated : item));
    return updated;
  }, []);
  const select = useCallback(async (id: string) => { const d = await getAgentThread(id); setThread(d.session); setMsgs(d.messages.map((m) => ({ role: m.role === "assistant" ? "assistant" : "user", content: m.content || "", model: m.model, tokens: m.tokensIn || m.tokensOut ? { in: m.tokensIn || 0, out: m.tokensOut || 0 } : undefined }))); localStorage.setItem("arcspace.lastThreadId", id); return d.session; }, []);
  const newThread = useCallback(async () => { const t = await createAgentThread(); setThread(t); setMsgs([]); setThreads((v) => [t, ...v]); localStorage.setItem("arcspace.lastThreadId", t.id); }, []);
  const syncScope = useCallback(async (t: AgentThread) => { const projectIds = scopeRef.current.projectId && scopeRef.current.projectId !== "saving..." ? [scopeRef.current.projectId] : []; if (JSON.stringify(t.projectIds) === JSON.stringify(projectIds)) return t; return saveThread(t, { projectIds }); }, [saveThread]);
  useEffect(() => {
    const check = () => fetchFCCHealth().then(() => setStatus("online")).catch(() => setStatus("offline"));
    check();
    // /v1/models содержит включённые глобальные провайдеры. Дополняем его
    // только личными записями Vault: shared-ключи в помощнике не предлагаем.
    // У ключа без своей модели берём
    // effectiveModel карточки провайдера, как в остальных селекторах моделей.
    void Promise.all([fetchFCCModels().catch(() => [] as FCCModelEntry[]), fetchFCCProviders().catch(() => [] as ProviderInfo[]), fetchMyVaultKeys().catch(() => [])]).then(([baseModels, providerList, ownKeys]) => {
      const ids = new Set(baseModels.map((entry) => entry.id));
      const addKey = (key: { provider: string; model?: string }) => {
        const provider = providerList.find((item) => item.name.toLowerCase() === key.provider.toLowerCase());
        const model = key.model?.trim() || provider?.effectiveModel || provider?.model;
        if (model) ids.add(`${key.provider}/${model}`);
      };
      ownKeys.forEach(addKey);
      setProviders(providerList);
      setModels([...ids].map((id) => ({ id, object: "model" })));
    });
    const timer = window.setInterval(check, 10000);
    void (async () => { const list = await load(); const id = localStorage.getItem("arcspace.lastThreadId"); if (list.find((x) => x.id === id)) await select(id!); else if (list[0]) await select(list[0].id); else await newThread(); })();
    return () => window.clearInterval(timer);
  }, [load, newThread, select]);
  useEffect(() => { if (thread) void syncScope(thread); }, [scope.projectId, syncScope, thread]);
  useEffect(() => { bottomRef.current?.scrollIntoView({ behavior: "smooth" }); }, [msgs]);
  const send = useCallback(async () => {
    const text = input.trim(); if (!text || busy) return;
    setInput(""); setBusy(true);
    try {
      const created = thread ?? await createAgentThread();
      if (!thread) { setThread(created); setThreads((v) => [created, ...v]); }
      let t: AgentThread = await syncScope(created);
      if (!t.title) { t = await saveThread(t, { title: text.slice(0, 80) }); }
      const p = providers.find((x) => x.name === t.provider || x.name === activeProvider) ?? providers.find((x) => x.enabled) ?? providers[0];
      const model = t.model || activeModel || p?.effectiveModel || p?.model || models[0]?.id || "";
      if (!t.model && p && model) { t = await saveThread(t, { provider: p.name, model }); }
      await addAgentMessage(t.id, { role: "user", content: text }); setMsgs((v) => [...v, { role: "user", content: text }]);
      const data = await sendFCCMessage(model, [...msgs.map((m) => ({ role: m.role, content: m.content })), { role: "user", content: text }], [], t.id, { page: scopeRef.current.page, projectName: scopeRef.current.projectName, diagramTab: scopeRef.current.diagramTab, diagramView: scopeRef.current.diagramView, mlDoc: scopeRef.current.mlDoc });
      const reply = data.content?.[0]?.text?.trim() || "(инструменты вызваны — уточните вопрос, чтобы продолжить)";
      setMsgs((v) => [...v, { role: "assistant", content: reply, model: data.model, tokens: { in: data.usage?.input_tokens || 0, out: data.usage?.output_tokens || 0 }, diagramTab: scopeRef.current.diagramTab, mlDoc: scopeRef.current.mlDoc }]);
      await addAgentMessage(t.id, { role: "assistant", content: reply, model: data.model, tokensIn: data.usage?.input_tokens, tokensOut: data.usage?.output_tokens });
    } catch (e) { setMsgs((v) => [...v, { role: "assistant", content: `Ошибка AI: ${e instanceof Error ? e.message : "Unknown error"}` }]); }
    finally { setBusy(false); }
  }, [activeModel, activeProvider, busy, input, models, msgs, providers, saveThread, syncScope, thread]);
  const provider = thread?.provider ? providers.find((p) => p.name === thread.provider) : providers.find((p) => p.enabled);
  const selectModel = useCallback(async (model: string) => {
    const current = thread ?? await createAgentThread();
    if (!thread) { setThread(current); setThreads((value) => [current, ...value]); }
    const providerName = model ? (providers.find((p) => model === p.model || model === p.effectiveModel)?.name ?? model.split("/", 1)[0]) : "";
    await saveThread(current, { provider: providerName, model, modelOwner: "" });
  }, [providers, saveThread, thread]);
  const value: Value = { msgs, input, setInput, busy, status, threads, thread, selectedModel: thread?.model || activeModel || provider?.effectiveModel || models[0]?.id || "", models, selectModel, send, newThread, switchThread: async (id) => { await select(id); }, deleteThread: async (id: string) => { await deleteAgentThread(id); const list = await load(); if (id === thread?.id) list[0] ? await select(list[0].id) : await newThread(); }, bottomRef };
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}
export function useAgentChat() { const value = useContext(Ctx); if (!value) throw new Error("useAgentChat must be used within AgentChatProvider"); return value; }
