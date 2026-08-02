import { useAgentChat as useAgentChatContext } from "../context/AgentChatContext";

export type { ChatMsg } from "../context/AgentChatContext";

export function useAgentChat() {
  return useAgentChatContext();
}
