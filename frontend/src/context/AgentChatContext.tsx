import { createContext, useCallback, useContext, useEffect, useRef, useState, ReactNode } from "react";
import {
  fetchFCCHealth, fetchFCCProviders, fetchFCCSkills, fetchFCCModels, fetchMCPServers,
  sendFCCMessage,
  listAgentThreads, createAgentThread, getAgentThread, updateAgentThread, deleteAgentThread,
  addAgentMessage, listClaudeMdFiles, listProjects,
  type ProviderInfo, type SkillInfo, type FCCModelEntry, type MCPServerEntry,
  type AgentThread, type ClaudeMdFile, type ProjectListItem,
} from "../services/api";
import { logger } from "../utils/logger";
import { useUIState } from "./DashboardContext";

export interface ChatMsg {
  role: "user" | "assistant";
  content: string;
  model?: string;
  tokens?: { in: number; out: number };
}

interface AgentChatValue {
  msgs: ChatMsg[];
  input: string;
  setInput: (v: string) => void;
  busy: boolean;
  status: "checking" | "online" | "offline";
  models: FCCModelEntry[];
  providers: ProviderInfo[];
  skills: SkillInfo[];
  mcpServers: MCPServerEntry[];
  claudeMdFiles: ClaudeMdFile[];
  projects: ProjectListItem[];
  threads: AgentThread[];
  thread: AgentThread | null;
  selectedProvider: string;
  selectedModel: string;
  send: () => Promise<void>;
  newThread: () => Promise<void>;
  switchThread: (id: string) => Promise<void>;
  deleteThread: (id: string) => Promise<void>;
  updateThreadConfig: (patch: Partial<AgentThread>) => void;
  reloadData: () => void;
  bottomRef: React.RefObject<HTMLDivElement | null>;
}

const AgentChatContext = createContext<AgentChatValue | null>(null);

export function AgentChatProvider({ children }: { children: ReactNode }) {
  const [msgs, setMsgs] = useState<ChatMsg[]>([]);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState<"checking" | "online" | "offline">("checking");
  const [models, setModels] = useState<FCCModelEntry[]>([]);
  const [providers, setProviders] = useState<ProviderInfo[]>([]);
  const [skills, setSkills] = useState<SkillInfo[]>([]);
  const [mcpServers, setMcpServers] = useState<MCPServerEntry[]>([]);
  const [claudeMdFiles, setClaudeMdFiles] = useState<ClaudeMdFile[]>([]);
  const [projects, setProjects] = useState<ProjectListItem[]>([]);
  const [threads, setThreads] = useState<AgentThread[]>([]);
  const [thread, setThread] = useState<AgentThread | null>(null);
  const bottomRef = useRef<HTMLDivElement>(null);
  const loadingInit = useRef(false);
  const { activeModel, activeProvider } = useUIState();

  const loadThreads = useCallback(async () => {
    try {
      const list = await listAgentThreads();
      setThreads(list);
      return list;
    } catch {
      logger.warn("Failed to load threads");
      return [];
    }
  }, []);

  const reloadData = useCallback(() => {
    fetchFCCModels().then(setModels).catch(() => logger.warn("Failed to fetch models"));
    fetchFCCProviders().then(setProviders).catch(() => logger.warn("Failed to fetch providers"));
    fetchFCCSkills().then(setSkills).catch(() => logger.warn("Failed to fetch skills"));
    fetchMCPServers().then(setMcpServers).catch(() => logger.warn("Failed to fetch MCP servers"));
    listClaudeMdFiles().then(setClaudeMdFiles).catch(() => logger.warn("Failed to fetch claude.md files"));
    listProjects().then(setProjects).catch(() => logger.warn("Failed to fetch projects"));
  }, []);

   const updateThreadConfig = useCallback((patch: Partial<AgentThread>) => {
    setThread((prev) => {
      if (!prev) return prev;
      const next = { ...prev, ...patch };
      updateAgentThread(prev.id, patch).catch((e) => logger.warn("Failed to save thread config", e));
      return next;
    });
  }, []);

   const switchThread = useCallback(async (id: string) => {
    try {
      const detail = await getAgentThread(id);
      setThread(detail.session);
      setMsgs(
        detail.messages.map((m) => ({
          role: m.role === "assistant" ? "assistant" : "user",
          content: m.content || "",
          model: m.model,
          tokens: m.tokensIn || m.tokensOut ? { in: m.tokensIn || 0, out: m.tokensOut || 0 } : undefined,
        }))
      );
      localStorage.setItem("arcspace.lastThreadId", id);
      if (!detail.session.model && activeModel) {
        const prov = providers.find((p) => p.name === activeProvider)
          ?? providers.find((p) => p.enabled) ?? providers[0];
        updateThreadConfig({ provider: prov.name, model: activeModel });
      }
    } catch {
      logger.warn("Failed to load thread", id);
    }
  }, [activeModel, activeProvider, providers, updateThreadConfig]);

   const newThread = useCallback(async () => {
    try {
      const t = await createAgentThread();
      setThread(t);
      setMsgs([]);
      setThreads((prev) => [t, ...prev]);
      localStorage.setItem("arcspace.lastThreadId", t.id);
      if (activeModel) {
        const prov = providers.find((p) => p.name === activeProvider)
          ?? providers.find((p) => p.enabled) ?? providers[0];
        updateThreadConfig({ provider: prov.name, model: activeModel });
      }
    } catch {
      logger.warn("Failed to create thread (offline)");
    }
  }, [activeModel, activeProvider, providers, updateThreadConfig]);

  const deleteThread = useCallback(async (id: string) => {
    try {
      await deleteAgentThread(id);
      const list = await loadThreads();
      if (id === thread?.id) {
        if (list.length > 0) {
          switchThread(list[0].id);
        } else {
          newThread();
        }
      }
    } catch {
      logger.error("Failed to delete thread");
    }
  }, [thread?.id, loadThreads, switchThread, newThread]);

  useEffect(() => {
    if (loadingInit.current) return;
    loadingInit.current = true;

    const check = async () => {
      try {
        await fetchFCCHealth();
        setStatus("online");
      } catch {
        setStatus("offline");
      }
    };
    check();
    const interval = setInterval(check, 10000);
    const refreshInterval = setInterval(() => {
      fetchFCCProviders().then(setProviders).catch(() => {});
      fetchFCCModels().then(setModels).catch(() => {});
    }, 30000);

    reloadData();

    (async () => {
      const list = await loadThreads();
      const lastId = localStorage.getItem("arcspace.lastThreadId");
      const target = list.find((t) => t.id === lastId) ?? list[0];
      if (target) {
        switchThread(target.id);
      } else {
        try {
          const t = await createAgentThread();
          setThread(t);
          setThreads([t]);
          localStorage.setItem("arcspace.lastThreadId", t.id);
        } catch {
          logger.warn("Failed to create thread (offline)");
        }
      }
    })();

    return () => {
      clearInterval(interval);
      clearInterval(refreshInterval);
    };
  }, [loadThreads, switchThread, reloadData]);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [msgs]);

  const send = useCallback(async () => {
    const text = input.trim();
    if (!text || busy) return;
    setInput("");
    setBusy(true);

    try {
      let activeId = thread?.id ?? null;
      if (!activeId) {
        const t = await createAgentThread();
        setThread(t);
        setThreads((prev) => [t, ...prev]);
        activeId = t.id;
        localStorage.setItem("arcspace.lastThreadId", t.id);
      }

      await addAgentMessage(activeId, { role: "user", content: text });
      if (!thread?.title) {
        updateThreadConfig({ title: text.slice(0, 80) });
      }

      // Привязка модели к треду: эффективная модель провайдера, пока пользователь не сменит в UI
      const prov = providers.find((p) => p.name === (thread?.provider || selectedProvider))
        ?? providers.find((p) => p.enabled) ?? providers[0];
      const defaultModel = activeModel || prov?.effectiveModel || prov?.model || models[0]?.id || "";
      const model = thread?.model || defaultModel;
      if (!thread?.model && activeId) {
        updateThreadConfig({ provider: prov.name, model });
      }

      setMsgs((prev) => [...prev, { role: "user", content: text }]);
      const history = msgs.map((m) => ({ role: m.role, content: m.content }));
      const data = await sendFCCMessage(model, [...history, { role: "user", content: text }], [], activeId);
      const reply = data.content?.[0]?.text?.trim() || "(инструменты вызваны — уточните вопрос, чтобы продолжить)";
      setMsgs((prev) => [
        ...prev,
        {
          role: "assistant",
          content: reply,
          model: data.model,
          tokens: { in: data.usage?.input_tokens || 0, out: data.usage?.output_tokens || 0 },
        },
      ]);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Unknown error";
      setMsgs((prev) => [...prev, { role: "assistant", content: `Ошибка AI: ${msg}` }]);
    } finally {
      setBusy(false);
    }
  }, [input, busy, thread, msgs, models, providers, activeModel, updateThreadConfig]);

   const provider = thread?.provider
     ? providers.find((p) => p.name === thread.provider) ?? providers.find((p) => p.enabled) ?? providers[0]
     : providers.find((p) => p.enabled) ?? providers[0];
   const selectedProvider = provider?.name ?? "";
   const selectedModel = thread?.model || activeModel || provider?.effectiveModel || models[0]?.id || "";

  return (
    <AgentChatContext.Provider
      value={{
        msgs, input, setInput, busy, status,
        models, providers, skills, mcpServers, claudeMdFiles, projects,
        threads, thread, selectedProvider, selectedModel,
        send, newThread, switchThread, deleteThread, updateThreadConfig, reloadData,
        bottomRef,
      }}
    >
      {children}
    </AgentChatContext.Provider>
  );
}

export function useAgentChat(): AgentChatValue {
  const ctx = useContext(AgentChatContext);
  if (!ctx) {
    throw new Error("useAgentChat must be used within AgentChatProvider");
  }
  return ctx;
}
