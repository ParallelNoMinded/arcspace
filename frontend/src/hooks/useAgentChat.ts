import { useState, useEffect, useRef, useCallback } from "react";
import { fetchFCCHealth, fetchFCCProviders, fetchFCCSkills, fetchFCCModels, fetchMCPServers, toggleProvider as apiToggleProvider, toggleSkill as apiToggleSkill, sendFCCMessage, type ProviderInfo, type SkillInfo, type FCCModelEntry, type MCPServerEntry } from "../services/api";
import { logger } from "../utils/logger";

export interface ChatMsg {
  role: "user" | "assistant";
  content: string;
  model?: string;
  tokens?: { in: number; out: number };
}

export function useAgentChat() {
  const [msgs, setMsgs] = useState<ChatMsg[]>([]);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState<"checking" | "online" | "offline">("checking");
  const [models, setModels] = useState<FCCModelEntry[]>([]);
  const [selectedModel, setSelectedModel] = useState("");
  const [providers, setProviders] = useState<ProviderInfo[]>([]);
  const [skills, setSkills] = useState<SkillInfo[]>([]);
  const [mcpServers, setMcpServers] = useState<MCPServerEntry[]>([]);
  const bottomRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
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
    return () => clearInterval(interval);
  }, []);

  useEffect(() => {
    fetchFCCModels().then((list) => {
      setModels(list);
      if (list.length > 0 && !selectedModel) {
        setSelectedModel(list[0].id);
      }
    }).catch(() => logger.warn("Failed to fetch models"));
    fetchFCCProviders().then(setProviders).catch(() => logger.warn("Failed to fetch providers"));
    fetchFCCSkills().then(setSkills).catch(() => logger.warn("Failed to fetch skills"));
    fetchMCPServers().then(setMcpServers).catch(() => logger.warn("Failed to fetch MCP servers"));
  }, []);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [msgs]);

  const toggleProvider = useCallback(async (name: string, enabled: boolean) => {
    try {
      await apiToggleProvider(name, enabled);
      setProviders((p: ProviderInfo[]) => p.map((pr) => pr.name === name ? { ...pr, enabled } : pr));
    } catch {
      logger.error("Failed to toggle provider");
    }
  }, []);

  const toggleSkill = useCallback(async (name: string, enabled: boolean) => {
    try {
      await apiToggleSkill(name, enabled);
      setSkills((s: SkillInfo[]) => s.map((sk) => sk.name === name ? { ...sk, enabled } : sk));
    } catch {
      logger.error("Failed to toggle skill");
    }
  }, []);

  const send = useCallback(async () => {
    const text = input.trim();
    if (!text || busy) return;
    setInput("");
    setMsgs((p: ChatMsg[]) => [...p, { role: "user", content: text }]);
    setBusy(true);

    try {
      const history = msgs.map((m: ChatMsg) => ({ role: m.role, content: m.content }));
      const data = await sendFCCMessage(selectedModel, [...history, { role: "user", content: text }]);
      const reply = data.content?.[0]?.text || "(empty response)";
      setMsgs((p: ChatMsg[]) => [
        ...p,
        {
          role: "assistant",
          content: reply,
          model: data.model,
          tokens: { in: data.usage?.input_tokens || 0, out: data.usage?.output_tokens || 0 },
        },
      ]);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : "Unknown error";
      setMsgs((p: ChatMsg[]) => [...p, { role: "assistant", content: `Network error: ${msg}` }]);
    } finally {
      setBusy(false);
    }
  }, [input, busy, selectedModel]);

  const clearChat = useCallback(() => setMsgs([]), []);

  return {
    msgs, setMsgs, input, setInput, busy, status,
    models, selectedModel, setSelectedModel,
    providers, skills, mcpServers, setMcpServers,
    toggleProvider, toggleSkill, send, clearChat, bottomRef,
  };
}
