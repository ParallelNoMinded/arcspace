import { useState, useEffect, useRef, useCallback } from "react";
import { Bot, Send, RefreshCw, User, Trash2, ChevronDown, ChevronRight, Wrench, Cpu, FolderTree, ArrowLeft, Plus, History, Link, Code, X } from "lucide-react";
import { FileTree } from "../components/FileTree";
import { FilePreview } from "../components/FilePreview";
import { useAgentChat, type ChatMsg } from "../hooks/useAgentChat";
import { createSkill, createMCPServer, deleteMCPServer, fetchMCPServers, listProjects, getProject } from "../services/api";
import { logger } from "../utils/logger";

interface Props {
  onGoToArchitecture: () => void;
  onGoToLanding: () => void;
}

async function createSession(): Promise<string> {
  const res = await fetch("/api/agent/sessions", { method: "POST", headers: { "Content-Type": "application/json" } });
  const data = await res.json();
  return data.id;
}

interface SessionMessage {
  role: string;
  content?: string;
  model?: string;
  tokensIn?: number;
  tokensOut?: number;
}

async function loadSession(sessionId: string): Promise<ChatMsg[]> {
  const res = await fetch(`/api/agent/sessions/${sessionId}`, { headers: { "Content-Type": "application/json" } });
  const data = await res.json();
  if (!data.messages) return [];
  return data.messages.map((m: SessionMessage) => ({
    role: m.role === "assistant" ? "assistant" : "user",
    content: m.content || "",
    model: m.model,
    tokens: m.tokensIn || m.tokensOut ? { in: m.tokensIn || 0, out: m.tokensOut || 0 } : undefined,
  }));
}

async function deleteSession(sessionId: string) {
  await fetch(`/api/agent/sessions/${sessionId}`, { method: "DELETE" });
}

async function listSessions(): Promise<{ id: string; createdAt: string }[]> {
  const res = await fetch("/api/agent/sessions", { headers: { "Content-Type": "application/json" } });
  const data = await res.json();
  return Array.isArray(data) ? data : [];
}

export function AgentPage({ onGoToArchitecture }: Props) {
  const {
    msgs, setMsgs, input, setInput, busy, status,
    providers, skills, mcpServers, setMcpServers,
    toggleProvider, toggleSkill, send, bottomRef,
  } = useAgentChat();

  const [showProviders, setShowProviders] = useState(false);
  const [showSkills, setShowSkills] = useState(false);
  const [showMCPSection, setShowMCPSection] = useState(false);
  const [showAddSkill, setShowAddSkill] = useState(false);
  const [showAddMCP, setShowAddMCP] = useState(false);
  const [addSkillName, setAddSkillName] = useState("");
  const [addSkillBody, setAddSkillBody] = useState("");
  const [mcpTab, setMcpTab] = useState<"url" | "config">("url");
  const [mcpName, setMcpName] = useState("");
  const [mcpUrl, setMcpUrl] = useState("");
  const [mcpCommand, setMcpCommand] = useState("");
  const [mcpArgs, setMcpArgs] = useState("");
  const [showFileTree, setShowFileTree] = useState(true);
  const [previewFile, setPreviewFile] = useState<{ path: string; content: string } | null>(null);
  const [sessionId, setSessionId] = useState<string | null>(null);
  const [sessions, setSessions] = useState<{ id: string; createdAt: string }[]>([]);
  const [showSessionList, setShowSessionList] = useState(false);
  const [showProjectList, setShowProjectList] = useState(false);
  const [projects, setProjects] = useState<{ id: string; requirements: string; created_at: string }[]>([]);
  const loadingSession = useRef(false);

  const switchSession = useCallback(async (id: string) => {
    if (id === sessionId) return;
    setSessionId(id);
    setShowSessionList(false);
    try {
      const history = await loadSession(id);
      setMsgs(history);
    } catch {
      setMsgs([]);
    }
  }, [sessionId, setMsgs]);

  const handleNewSession = useCallback(async () => {
    try {
      const id = await createSession();
      setSessionId(id);
      setMsgs([]);
      setShowSessionList(false);
      const list = await listSessions();
      setSessions(list);
    } catch {
      logger.warn("Failed to create session (offline)");
    }
  }, [setMsgs]);

  const handleDeleteSession = useCallback(async (id: string) => {
    try {
      await deleteSession(id);
      const list = await listSessions();
      setSessions(list);
      if (id === sessionId) {
        if (list.length > 0) {
          switchSession(list[0].id);
        } else {
          handleNewSession();
        }
      }
    } catch {
      logger.error("Failed to delete session");
    }
  }, [sessionId, switchSession, handleNewSession]);

  useEffect(() => {
    const init = async () => {
      if (loadingSession.current) return;
      loadingSession.current = true;
      try {
        const list = await listSessions();
        setSessions(list);
        if (list.length > 0) {
          setSessionId(list[0].id);
          const history = await loadSession(list[0].id);
          if (history.length > 0) setMsgs(history);
        } else {
          const id = await createSession();
          setSessionId(id);
          setSessions([{ id, createdAt: new Date().toISOString() }]);
        }
      } catch {
        logger.warn("Failed to init session (offline)");
      }
      loadingSession.current = false;
    };
    init();
  }, [setMsgs]);

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      send();
    }
  };

  return (
    <div className="flex-1 flex flex-col bg-page">
      <div className="h-12 border-b border-panel bg-panel/60 backdrop-blur-md flex items-center justify-between px-4 shrink-0">
        <div className="flex items-center gap-3">
          <button
            onClick={onGoToArchitecture}
            className="flex items-center gap-1.5 px-2 py-1 text-[10px] font-mono text-muted hover:text-cyan-400 transition-colors cursor-pointer"
          >
            <ArrowLeft className="w-3 h-3" />
            Архитектура
          </button>

          <div className="relative">
            <button
              onClick={() => setShowSessionList(!showSessionList)}
              className="flex items-center gap-1.5 px-2 py-1 text-[10px] font-mono text-muted hover:text-primary transition-colors cursor-pointer"
            >
              <History className="w-3 h-3" />
              {sessions.length > 0 && <span className="text-muted">{sessions.length}</span>}
            </button>
            {showSessionList && (
              <div className="absolute top-full left-0 mt-1 w-64 bg-elevated border border-panel rounded-lg shadow-xl z-50 max-h-64 overflow-y-auto">
                <div className="p-2 border-b border-panel flex items-center justify-between">
                  <span className="text-[10px] font-mono text-muted">Sessions</span>
                  <button
                    onClick={handleNewSession}
                    className="flex items-center gap-1 px-2 py-0.5 text-[10px] font-mono text-cyan-400 hover:text-white transition-colors cursor-pointer"
                  >
                    <Plus className="w-3 h-3" /> New
                  </button>
                </div>
                {sessions.map((s) => (
                  <div
                    key={s.id}
                    className={`flex items-center gap-2 px-3 py-1.5 text-[10px] font-mono cursor-pointer hover:bg-elevated transition-colors ${
                      s.id === sessionId ? "bg-elevated text-cyan-400" : "text-secondary"
                    }`}
                    onClick={() => switchSession(s.id)}
                  >
                    <span className="flex-1 truncate">
                      {new Date(s.createdAt).toLocaleString("ru-RU", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" })}
                    </span>
                    <button
                      onClick={(e) => { e.stopPropagation(); handleDeleteSession(s.id); }}
                      className="text-muted hover:text-red-400 transition-colors cursor-pointer"
                    >
                      <Trash2 className="w-3 h-3" />
                    </button>
                  </div>
                ))}
                {sessions.length === 0 && (
                  <div className="px-3 py-4 text-[10px] font-mono text-muted text-center">No sessions</div>
                )}
              </div>
            )}
          </div>

          <div className={`w-2 h-2 rounded-full ml-1 ${
            status === "online" ? "bg-emerald-400 shadow-[0_0_6px_rgba(52,211,153,0.6)]"
            : status === "offline" ? "bg-red-400 shadow-[0_0_6px_rgba(239,68,68,0.6)]"
            : "bg-amber-400 animate-pulse"
          }`} />
        </div>

        <div className="flex items-center gap-2">
          <button
            onClick={() => setShowFileTree(!showFileTree)}
            className={`px-2 py-1 text-[10px] font-mono rounded border transition-colors cursor-pointer ${
              showFileTree ? "bg-cyan-950/30 border-cyan-800/40 text-cyan-400" : "bg-elevated border-panel text-muted hover:text-primary"
            }`}
          >
            <FolderTree className="w-3 h-3" />
          </button>
          <button
            onClick={async () => {
              try {
                const list = await listProjects();
                setProjects(list);
              } catch {
                setProjects([]);
              }
              setShowProjectList(true);
            }}
            className="flex items-center gap-1 px-2 py-1 text-[10px] font-mono text-muted hover:text-cyan-400 transition-colors cursor-pointer"
          >
            <History className="w-3 h-3" />
            Load
          </button>
          {msgs.length > 0 && (
            <button
              onClick={handleNewSession}
              className="flex items-center gap-1 px-2 py-1 text-[10px] font-mono text-muted hover:text-red-400 transition-colors cursor-pointer"
            >
              <Plus className="w-3 h-3" />
              New
            </button>
          )}
        </div>
      </div>

      <div className="flex-1 flex overflow-hidden">
        {showFileTree && (
          <div className="w-64 border-r border-panel bg-panel/40 overflow-y-auto shrink-0">
            <div className="h-7 bg-panel/80 border-b border-panel flex items-center px-3">
              <FolderTree className="w-3 h-3 text-amber-500 mr-2" />
              <span className="text-[9px] font-mono text-secondary uppercase tracking-wider">Files</span>
            </div>
            <FileTree onSelectFile={(path, content) => setPreviewFile({ path, content })} />
          </div>
        )}

        <div className="flex-1 flex flex-col min-w-0">
          <div className="flex-1 overflow-y-auto">
            {msgs.length === 0 ? (
              <div className="h-full flex flex-col items-center justify-center text-center px-6">
                <Bot className="w-12 h-12 text-muted mb-4" />
                <p className="text-[12px] font-mono text-muted max-w-md leading-relaxed">
                  Чат с AI-агентом. Выбери модель, включи провайдеры и скиллы.
                </p>
                <div className="mt-6 flex flex-wrap gap-2 justify-center">
                  {["Напиши код REST API на Go", "Сгенерируй D2-схему микросервисов", "Что такое SEC-OP-01?"].map((hint) => (
                    <button
                      key={hint}
                      onClick={() => { setInput(hint); }}
                      className="px-3 py-1.5 text-[10px] font-mono text-muted border border-panel rounded hover:border-cyan-800 hover:text-cyan-400 transition-colors cursor-pointer"
                    >
                      {hint}
                    </button>
                  ))}
                </div>
              </div>
            ) : (
              <div className="px-4 py-4 space-y-4">
                {msgs.map((m, i) => (
                  <div key={i} className="flex gap-3">
                    <div className={`w-7 h-7 rounded-full flex items-center justify-center shrink-0 mt-0.5 ${
                      m.role === "user" ? "bg-elevated" : "bg-cyan-950"
                    }`}>
                      {m.role === "user" ? (
                        <User className="w-3.5 h-3.5 text-secondary" />
                      ) : (
                        <Bot className="w-3.5 h-3.5 text-cyan-400" />
                      )}
                    </div>
                    <div className="flex-1 min-w-0">
                      <div className={`font-mono text-[11px] leading-relaxed whitespace-pre-wrap break-words ${
                        m.role === "user" ? "text-heading" : "text-secondary"
                      }`}>
                        {m.content}
                      </div>
                      {m.role === "assistant" && m.model && (
                        <div className="mt-1.5 flex items-center gap-2 text-[8px] font-mono text-muted">
                          <span>{m.model}</span>
                          {m.tokens && (
                            <span>∙ {m.tokens.in}→{m.tokens.out} tokens</span>
                          )}
                        </div>
                      )}
                    </div>
                  </div>
                ))}
                <div ref={bottomRef} />
              </div>
            )}
          </div>

          <div className="border-t border-panel p-3 bg-panel/50">
            <div className="flex gap-2">
              <textarea
                value={input}
                onChange={(e) => setInput(e.target.value)}
                onKeyDown={handleKeyDown}
                placeholder="Напиши сообщение агенту..."
                rows={1}
                className="flex-1 bg-panel border border-panel rounded-lg px-3 py-2 text-xs font-mono text-primary placeholder-muted resize-none outline-none focus:border-cyan-800/60 transition-colors"
              />
              <button
                onClick={send}
                disabled={busy || !input.trim()}
                className={`px-4 py-2 rounded-lg border transition-colors font-mono text-[11px] cursor-pointer ${
                  busy || !input.trim()
                    ? "bg-elevated border-panel text-muted cursor-not-allowed"
                    : "bg-cyan-950 border-cyan-800/60 text-cyan-400 hover:bg-cyan-900 hover:text-white"
                }`}
              >
                {busy ? (
                  <RefreshCw className="w-4 h-4 animate-spin" />
                ) : (
                  <Send className="w-4 h-4" />
                )}
              </button>
            </div>
          </div>
        </div>

        {previewFile && (
          <div className="w-72 border-l border-panel bg-panel/80 overflow-y-auto shrink-0">
            <FilePreview
              path={previewFile.path}
              content={previewFile.content}
              onClose={() => setPreviewFile(null)}
            />
          </div>
        )}
      </div>

      <div className="border-t border-panel bg-panel/40">
        <div className="border-b border-panel bg-panel/30">
          <button
            onClick={() => setShowProviders(!showProviders)}
            className="flex items-center gap-2 px-4 py-1.5 text-[9px] font-mono text-muted hover:text-primary transition-colors w-full text-left"
          >
            {showProviders ? <ChevronDown className="w-2.5 h-2.5" /> : <ChevronRight className="w-2.5 h-2.5" />}
            <Cpu className="w-2.5 h-2.5" />
            Providers ({providers.length})
          </button>
          {showProviders && (
            <div className="px-6 pb-2 space-y-1">
              {providers.map((p) => (
                <label key={p.name} className="flex items-center gap-2 py-0.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={p.enabled}
                    onChange={(e) => toggleProvider(p.name, e.target.checked)}
                    className="w-2.5 h-2.5 accent-cyan-600"
                  />
                  <span className="text-[10px] font-mono text-secondary">{p.name}</span>
                  <span className="text-[8px] font-mono text-muted ml-auto">{p.model}</span>
                </label>
              ))}
            </div>
          )}
        </div>

        <div className="border-b border-panel bg-panel/30">
          <button
            onClick={() => setShowSkills(!showSkills)}
            className="flex items-center gap-2 w-full px-4 py-1.5 text-[9px] font-mono text-muted hover:text-primary transition-colors"
          >
            {showSkills ? <ChevronDown className="w-2.5 h-2.5" /> : <ChevronRight className="w-2.5 h-2.5" />}
            <Wrench className="w-2.5 h-2.5" />
            Skills ({skills.length})
            <button
              onClick={(e) => { e.stopPropagation(); setShowAddSkill(true); }}
              className="ml-auto px-1.5 py-0.5 text-[8px] font-mono text-cyan-400 hover:text-white border border-cyan-800/40 rounded transition-colors"
            >
              + Add
            </button>
          </button>
          {showSkills && (
            <div className="px-6 pb-2 space-y-1">
              {skills.length === 0 && (
                <div className="text-[9px] font-mono text-muted py-1">No skills loaded</div>
              )}
              {skills.map((s) => (
                <label key={s.name} className="flex items-center gap-2 py-0.5 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={s.enabled}
                    onChange={(e) => toggleSkill(s.name, e.target.checked)}
                    className="w-2.5 h-2.5 accent-cyan-600"
                  />
                  <div className="flex-1 min-w-0">
                    <div className="text-[10px] font-mono text-secondary">{s.name}</div>
                    {s.tools.map((t) => (
                      <div key={t.name} className="ml-3 text-[8px] font-mono text-muted">
                        └ {t.name}
                      </div>
                    ))}
                  </div>
                </label>
              ))}
            </div>
          )}
        </div>

        <div className="border-b border-panel bg-panel/30">
          <button
            onClick={() => setShowMCPSection(!showMCPSection)}
            className="flex items-center gap-2 w-full px-4 py-1.5 text-[9px] font-mono text-muted hover:text-primary transition-colors"
          >
            {showMCPSection ? <ChevronDown className="w-2.5 h-2.5" /> : <ChevronRight className="w-2.5 h-2.5" />}
            <Link className="w-2.5 h-2.5" />
            MCP Servers ({mcpServers.length})
            <button
              onClick={(e) => { e.stopPropagation(); setShowAddMCP(true); }}
              className="ml-auto px-1.5 py-0.5 text-[8px] font-mono text-cyan-400 hover:text-white border border-cyan-800/40 rounded transition-colors"
            >
              + Add
            </button>
          </button>
          {showMCPSection && (
            <div className="px-6 pb-2 space-y-1">
              {mcpServers.length === 0 && (
                <div className="text-[9px] font-mono text-muted py-1">No MCP servers configured</div>
              )}
              {mcpServers.map((s) => (
                <div key={s.name} className="flex items-center gap-2 py-0.5">
                  <span className="text-[10px] font-mono text-secondary">{s.name}</span>
                  <span className="text-[8px] font-mono text-muted ml-auto truncate max-w-[200px]">
                    {s.url ? s.url : (s.config?.command || "")}
                  </span>
                  <button
                    onClick={async () => {
                      await deleteMCPServer(s.name);
                      setMcpServers((prev) => prev.filter((x) => x.name !== s.name));
                    }}
                    className="text-muted hover:text-red-400 transition-colors shrink-0"
                  >
                    <X className="w-2.5 h-2.5" />
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>

      {/* Add Skill modal */}
      {showAddSkill && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60">
          <div className="bg-elevated border border-panel rounded-xl w-[500px] max-h-[80vh] flex flex-col shadow-2xl">
            <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
              <span className="text-[11px] font-mono text-primary font-semibold">Add Skill</span>
              <button onClick={() => setShowAddSkill(false)} className="text-muted hover:text-primary">
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="p-4 space-y-3 overflow-y-auto">
              <input
                value={addSkillName}
                onChange={(e) => setAddSkillName(e.target.value)}
                placeholder="Skill name (e.g. my-custom-skill)"
                className="w-full bg-panel border border-panel rounded px-3 py-2 text-[10px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60"
              />
              <textarea
                value={addSkillBody}
                onChange={(e) => setAddSkillBody(e.target.value)}
                placeholder="Paste SKILL.md content here..."
                rows={14}
                className="w-full bg-panel border border-panel rounded px-3 py-2 text-[10px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60 resize-none"
              />
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button
                onClick={() => setShowAddSkill(false)}
                className="px-3 py-1.5 text-[10px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors"
              >
                Cancel
              </button>
              <button
                onClick={async () => {
                  try {
                    await createSkill(addSkillName, addSkillBody);
                    setShowAddSkill(false);
                    setAddSkillName("");
                    setAddSkillBody("");
                    location.reload();
                  } catch (e) {
                    logger.error("Failed to create skill", e);
                  }
                }}
                className="px-3 py-1.5 text-[10px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors"
              >
                Create
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Add MCP modal */}
      {showAddMCP && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60">
          <div className="bg-elevated border border-panel rounded-xl w-[500px] max-h-[80vh] flex flex-col shadow-2xl">
            <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
              <span className="text-[11px] font-mono text-primary font-semibold">Add MCP Server</span>
              <button onClick={() => setShowAddMCP(false)} className="text-muted hover:text-primary">
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="flex border-b border-panel">
              <button
                onClick={() => setMcpTab("url")}
                className={`flex-1 px-3 py-2 text-[10px] font-mono text-center transition-colors ${
                  mcpTab === "url" ? "text-cyan-400 border-b border-cyan-800" : "text-muted hover:text-primary"
                }`}
              >
                <Link className="w-3 h-3 inline mr-1" /> By URL
              </button>
              <button
                onClick={() => setMcpTab("config")}
                className={`flex-1 px-3 py-2 text-[10px] font-mono text-center transition-colors ${
                  mcpTab === "config" ? "text-cyan-400 border-b border-cyan-800" : "text-muted hover:text-primary"
                }`}
              >
                <Code className="w-3 h-3 inline mr-1" /> Config
              </button>
            </div>
            <div className="p-4 space-y-3 overflow-y-auto">
              <input
                value={mcpName}
                onChange={(e) => setMcpName(e.target.value)}
                placeholder="Server name"
                className="w-full bg-panel border border-panel rounded px-3 py-2 text-[10px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60"
              />
              {mcpTab === "url" ? (
                <input
                  value={mcpUrl}
                  onChange={(e) => setMcpUrl(e.target.value)}
                  placeholder="MCP SSE URL (e.g. https://mcp.example.com/sse)"
                  className="w-full bg-panel border border-panel rounded px-3 py-2 text-[10px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60"
                />
              ) : (
                <div className="space-y-2">
                  <input
                    value={mcpCommand}
                    onChange={(e) => setMcpCommand(e.target.value)}
                    placeholder="Command (e.g. npx)"
                    className="w-full bg-panel border border-panel rounded px-3 py-2 text-[10px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60"
                  />
                  <input
                    value={mcpArgs}
                    onChange={(e) => setMcpArgs(e.target.value)}
                    placeholder="Args (comma-separated, e.g. -y, @modelcontextprotocol/server-filesystem, /path)"
                    className="w-full bg-panel border border-panel rounded px-3 py-2 text-[10px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60"
                  />
                </div>
              )}
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button
                onClick={() => setShowAddMCP(false)}
                className="px-3 py-1.5 text-[10px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors"
              >
                Cancel
              </button>
              <button
                onClick={async () => {
                  try {
                    if (mcpTab === "url") {
                      await createMCPServer({ name: mcpName, url: mcpUrl });
                    } else {
                      const args = mcpArgs ? mcpArgs.split(",").map((a) => a.trim()).filter(Boolean) : [];
                      await createMCPServer({ name: mcpName, config: { command: mcpCommand, args, env: {} } });
                    }
                    setShowAddMCP(false);
                    setMcpName("");
                    setMcpUrl("");
                    setMcpCommand("");
                    setMcpArgs("");
                    const list = await fetchMCPServers();
                    setMcpServers(list);
                  } catch (e) {
                    logger.error("Failed to add MCP server", e);
                  }
                }}
                className="px-3 py-1.5 text-[10px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors"
              >
                Add
              </button>
            </div>
          </div>
        </div>
      )}

      {showProjectList && (
        <div className="fixed inset-0 bg-black/40 z-50 flex items-center justify-center" onClick={() => setShowProjectList(false)}>
          <div className="bg-elevated border border-panel rounded-lg shadow-2xl w-96 max-h-96 overflow-y-auto" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
              <span className="text-[11px] font-mono text-secondary uppercase tracking-wider">Saved Projects</span>
              <button onClick={() => setShowProjectList(false)} className="text-muted hover:text-primary transition-colors cursor-pointer">
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            {projects.length === 0 ? (
              <div className="px-4 py-8 text-[10px] font-mono text-muted text-center">No saved projects</div>
            ) : (
              <div className="p-2">
                {projects.map((p) => (
                  <div
                    key={p.id}
                    className="flex items-center gap-3 px-3 py-2 text-[10px] font-mono text-secondary hover:text-heading hover:bg-panel rounded cursor-pointer transition-colors"
                    onClick={async () => {
                      try {
                        const full = await getProject(p.id);
                        setMsgs([{ role: "user", content: full.requirements }]);
                        setShowProjectList(false);
                      } catch {
                        logger.warn("Failed to load project", p.id);
                      }
                    }}
                  >
                    <FolderTree className="w-3 h-3 text-amber-500 shrink-0" />
                    <div className="flex-1 min-w-0">
                      <div className="truncate font-medium text-heading">{p.requirements.slice(0, 60)}{p.requirements.length > 60 ? "…" : ""}</div>
                      <div className="text-muted">{new Date(p.created_at).toLocaleDateString("ru-RU")}</div>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
