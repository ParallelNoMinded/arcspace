import { useState, useEffect, useRef, useCallback } from "react";
import { fetchFCCHealth, fetchFCCProviders, fetchFCCSkills, toggleProvider as apiToggleProvider, sendFCCMessage, type ProviderInfo, type SkillInfo } from "../services/api";
import { logger } from "../utils/logger";

export interface ChatMsg {
  role: "user" | "assistant";
  content: string;
  model?: string;
  tokens?: { in: number; out: number };
}

export const AGENT_MODELS = [
  "claude-sonnet-4-20250514",
  "claude-haiku-4-20250514",
  "claude-opus-4-20250514",
  "gpt-4o",
  "gpt-4o-mini",
];

export function useAgentChat() {
  const [msgs, setMsgs] = useState<ChatMsg[]>([]);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState<"checking" | "online" | "offline">("checking");
  const [selectedModel, setSelectedModel] = useState(AGENT_MODELS[0]);
  const [providers, setProviders] = useState<ProviderInfo[]>([]);
  const [skills, setSkills] = useState<SkillInfo[]>([]);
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
    fetchFCCProviders().then(setProviders).catch(() => logger.warn("Failed to fetch providers"));
    fetchFCCSkills().then(setSkills).catch(() => logger.warn("Failed to fetch skills"));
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

  const send = useCallback(async () => {
    const text = input.trim();
    if (!text || busy) return;
    setInput("");
    setMsgs((p: ChatMsg[]) => [...p, { role: "user", content: text }]);
    setBusy(true);

    try {
      const data = await sendFCCMessage(selectedModel, [{ role: "user", content: text }]);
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
    selectedModel, setSelectedModel,
    providers, skills, showProvidersRef: { current: false },
    toggleProvider, send, clearChat, bottomRef, AGENT_MODELS,
  };
}
