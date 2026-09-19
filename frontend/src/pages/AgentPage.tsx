import { useState, useRef } from "react";
import { Bot, Send, RefreshCw, User, Trash2, FolderTree, ArrowLeft, Plus, History, Link, Code, X, Cpu, Wrench, FileText } from "lucide-react";
import { FileTree } from "../components/FileTree";
import { FilePreview } from "../components/FilePreview";
import { MultiSelectDropdown, type DropdownOption } from "../components/ui/MultiSelectDropdown";
import { useAgentChat } from "../hooks/useAgentChat";
import { useAuth } from "../hooks/useAuth";
import { useUIActions } from "../context/DashboardContext";
import { createSkill, createMCPServer, updateMCPServer, getSkill, updateSkill, getClaudeMdFile, saveClaudeMdFile, type MCPServerEntry } from "../services/api";
import { logger } from "../utils/logger";

interface Props {
  onGoToArchitecture: () => void;
}

export function AgentPage({ onGoToArchitecture }: Props) {
  const {
    msgs, input, setInput, busy, status,
    models, providers, skills, mcpServers, claudeMdFiles, projects,
    threads, thread, selectedProvider, selectedModel,
    send, newThread, switchThread, deleteThread, updateThreadConfig, reloadData, bottomRef,
  } = useAgentChat();

  const [showAddSkill, setShowAddSkill] = useState(false);
  const [showAddMCP, setShowAddMCP] = useState(false);
  const [editMCP, setEditMCP] = useState<MCPServerEntry | null>(null);
  const [addSkillName, setAddSkillName] = useState("");
  const [addSkillBody, setAddSkillBody] = useState("");
  const [addSkillTab, setAddSkillTab] = useState<"text" | "github">("text");
  const [addSkillGithubUrl, setAddSkillGithubUrl] = useState("");
  const [mcpTab, setMcpTab] = useState<"url" | "config" | "github">("url");
  const [mcpName, setMcpName] = useState("");
  const [mcpUrl, setMcpUrl] = useState("");
  const [mcpCommand, setMcpCommand] = useState("");
  const [mcpArgs, setMcpArgs] = useState("");
  const [mcpGithubUrl, setMcpGithubUrl] = useState("");
  const [mcpEnv, setMcpEnv] = useState("");
  const [mcpRawJson, setMcpRawJson] = useState("");
  const [showFileTree, setShowFileTree] = useState(false);
  const [showThreads, setShowThreads] = useState(true);
  const { isAdmin, auth } = useAuth();
  const canEditMd = auth?.role === "admin" || auth?.role === "architect";
  const uiActions = useUIActions();
  const [previewFile, setPreviewFile] = useState<{ path: string; content: string } | null>(null);
  const [editSkillName, setEditSkillName] = useState<string | null>(null);
  const [editSkillBody, setEditSkillBody] = useState("");
  const [editClaudeMdPath, setEditClaudeMdPath] = useState<string | null>(null);
  const [editClaudeMdBody, setEditClaudeMdBody] = useState("");
  const [editSaving, setEditSaving] = useState(false);
  const inputRef = useRef<HTMLTextAreaElement>(null);

   const providerGroups = providers
     .map((p) => {
       const list = models.filter((m) => m.id.startsWith(`${p.name}/`));
       const defaultModel = p.effectiveModel || p.model;
       const opts = list.length > 0
         ? list.map((m) => ({ value: m.id, label: m.id.replace(`${p.name}/`, "") }))
         : [{ value: `${p.name}/${defaultModel}`, label: defaultModel }];
       return {
         label: p.enabled ? p.name : `${p.name} (выкл)`,
         onSelectGroup: () => selectProvider(p.name),
         options: opts,
       };
     });

  const mcpOptions: DropdownOption[] = mcpServers.map((s) => ({ value: s.name, label: s.name, sub: s.url || s.config?.command, edit: isAdmin }));
  const claudeMdOptions: DropdownOption[] = claudeMdFiles.map((f) => ({ value: f.name, label: f.name, sub: `${f.size} b`, edit: canEditMd }));
  const skillOptions: DropdownOption[] = skills.map((s) => ({ value: s.name, label: s.title || s.name, sub: s.description?.slice(0, 60), edit: isAdmin }));
  const projectOptions: DropdownOption[] = projects.map((p) => ({ value: p.id, label: p.requirements.slice(0, 40), sub: p.created_at }));

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      send();
    }
  };

   const selectProvider = (value: string) => {
     const p = providers.find((x) => x.name === value);
     updateThreadConfig({ provider: value, model: `${value}/${p?.effectiveModel || p?.model || ""}` });
   };

  const handleDeleteThread = (id: string) => {
    if (window.confirm("Удалить этот диалог? История будет удалена навсегда.")) {
      deleteThread(id);
    }
  };

  return (
    <div className="flex-1 flex flex-col bg-page">
      <div className="h-12 border-b border-panel bg-panel/60 backdrop-blur-md flex items-center justify-between px-4 shrink-0">
        <div className="flex items-center gap-3">
          <button
            onClick={onGoToArchitecture}
            className="flex items-center gap-1.5 px-2 py-1 text-[12.5px] font-mono text-muted hover:text-cyan-400 transition-colors cursor-pointer"
          >
            <ArrowLeft className="w-3 h-3" />
            Архитектура
          </button>

          <button
            onClick={() => setShowThreads(!showThreads)}
            className={`flex items-center gap-1.5 px-2 py-1 text-[12.5px] font-mono transition-colors cursor-pointer ${
              showThreads ? "text-cyan-400" : "text-muted hover:text-primary"
            }`}
          >
            <History className="w-3 h-3" />
            Диалоги
            {threads.length > 0 && <span className="text-muted">{threads.length}</span>}
          </button>

          <div className={`w-2 h-2 rounded-full ml-1 ${
            status === "online" ? "bg-emerald-400 shadow-[0_0_6px_rgba(52,211,153,0.6)]"
            : status === "offline" ? "bg-red-400 shadow-[0_0_6px_rgba(239,68,68,0.6)]"
            : "bg-amber-400 animate-pulse"
          }`} />
        </div>

        <div className="flex items-center gap-2">
          <button
            onClick={newThread}
            className="flex items-center gap-1.5 px-2 py-1 text-[12.5px] font-mono text-cyan-400 border border-cyan-800/40 rounded hover:bg-cyan-950/40 transition-colors cursor-pointer"
          >
            <Plus className="w-3 h-3" />
            Новый диалог
          </button>
          {isAdmin && (
            <button
              onClick={() => setShowFileTree(!showFileTree)}
              className={`px-2 py-1 text-[12.5px] font-mono rounded border transition-colors cursor-pointer ${
                showFileTree ? "bg-cyan-950/30 border-cyan-800/40 text-cyan-400" : "bg-elevated border-panel text-muted hover:text-primary"
              }`}
            >
              <FolderTree className="w-3 h-3" />
            </button>
          )}
        </div>
      </div>

      <div className="flex-1 flex overflow-hidden">
        {/* Левая панель — подключения агента */}
        <div className="w-60 border-r border-panel bg-panel/40 overflow-y-auto shrink-0">
          <div className="h-7 bg-panel/80 border-b border-panel flex items-center px-3">
            <span className="text-[11.25px] font-mono text-secondary uppercase tracking-wider">Подключения</span>
          </div>

          <div className="py-1.5">
            <MultiSelectDropdown
              label="Провайдеры"
              icon={<Cpu className="w-2.5 h-2.5 text-cyan-400" />}
              groups={providerGroups}
              selected={selectedModel ? [selectedModel] : selectedProvider ? [selectedProvider] : []}
              single
              onSelectSingle={(v) => {
                updateThreadConfig({ model: v, provider: v.split("/")[0] || selectedProvider });
              }}
              emptyText="Нет провайдеров"
            />
            <MultiSelectDropdown
              label="MCP серверы"
              icon={<Link className="w-2.5 h-2.5 text-cyan-400" />}
              options={mcpOptions}
              selected={thread?.mcpNames ?? []}
              onToggle={(v, checked) => updateThreadConfig({ mcpNames: checked ? [...(thread?.mcpNames ?? []), v] : (thread?.mcpNames ?? []).filter((x) => x !== v) })}
              onEditOption={isAdmin ? (v) => { const s = mcpServers.find((x) => x.name === v); if (s) { setMcpRawJson(""); setEditMCP(s); } } : undefined}
              emptyText="Нет серверов"
            />
            <MultiSelectDropdown
              label="Claude.md"
              icon={<FileText className="w-2.5 h-2.5 text-emerald-400" />}
              options={claudeMdOptions}
              selected={thread?.claudeMdPaths ?? []}
              onToggle={(v, checked) => updateThreadConfig({ claudeMdPaths: checked ? [...(thread?.claudeMdPaths ?? []), v] : (thread?.claudeMdPaths ?? []).filter((x) => x !== v) })}
              onEditOption={(v) => {
                getClaudeMdFile(v)
                  .then((f) => { setEditClaudeMdPath(f.name); setEditClaudeMdBody(f.body); })
                  .catch(() => logger.warn("Failed to load claude.md file", v));
              }}
              emptyText="Нет файлов"
            />
            <MultiSelectDropdown
              label="Скиллы"
              icon={<Wrench className="w-2.5 h-2.5 text-amber-400" />}
              options={skillOptions}
              selected={thread?.skillNames ?? []}
              onToggle={(v, checked) => updateThreadConfig({ skillNames: checked ? [...(thread?.skillNames ?? []), v] : (thread?.skillNames ?? []).filter((x) => x !== v) })}
              onEditOption={(v) => {
                getSkill(v)
                  .then((s) => { setEditSkillName(s.name); setEditSkillBody(s.body); })
                  .catch(() => logger.warn("Failed to load skill", v));
              }}
              emptyText="Нет скиллов"
            />
            <MultiSelectDropdown
              label="Проекты"
              icon={<FolderTree className="w-2.5 h-2.5 text-emerald-400" />}
              options={projectOptions}
              selected={thread?.projectIds ?? []}
              onToggle={(v, checked) => updateThreadConfig({ projectIds: checked ? [...(thread?.projectIds ?? []), v] : (thread?.projectIds ?? []).filter((x) => x !== v) })}
              emptyText="Нет проектов"
            />
          </div>

          {(isAdmin || canEditMd) && (
            <>
              <div className="border-t border-panel p-2 space-y-1">
                {isAdmin && (
                  <button
                    onClick={() => setShowAddSkill(true)}
                    className="flex items-center gap-2 w-full px-3 py-1.5 text-[11.25px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors cursor-pointer"
                  >
                    <Plus className="w-2.5 h-2.5" /> Добавить скилл
                  </button>
                )}
                {isAdmin && (
                  <button
                    onClick={() => setShowAddMCP(true)}
                    className="flex items-center gap-2 w-full px-3 py-1.5 text-[11.25px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors cursor-pointer"
                  >
                    <Plus className="w-2.5 h-2.5" /> Добавить MCP
                  </button>
                )}
                <button
                  onClick={() => uiActions.onSetActiveSection("claude-md")}
                  className="flex items-center gap-2 w-full px-3 py-1.5 text-[11.25px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors cursor-pointer"
                >
                  <Plus className="w-2.5 h-2.5" /> Добавить .md
                </button>
              </div>
              {showFileTree && (
                <div className="border-t border-panel">
                  <FileTree exclude={["mcp", "skills", "spec"]} onSelectFile={(path, content) => setPreviewFile({ path, content })} />
                </div>
              )}
            </>
          )}
        </div>

        {/* Центр — чат */}
        <div className="flex-1 flex flex-col min-w-0">
          <div className="flex-1 overflow-y-auto">
            {msgs.length === 0 ? (
              <div className="h-full flex flex-col items-center justify-center text-center px-6">
                <Bot className="w-12 h-12 text-muted mb-4" />
                <p className="text-[15px] font-mono text-muted max-w-md leading-relaxed">
                  Чат с AI-агентом. Подключи провайдера, модель, скиллы и проекты в левой панели.
                </p>
                <div className="mt-6 flex flex-wrap gap-2 justify-center">
                  {["Напиши код REST API на Go", "Сгенерируй C4-схему микросервисов", "Что такое SEC-OP-01?"].map((hint) => (
                    <button
                      key={hint}
                      onClick={() => { setInput(hint); inputRef.current?.focus(); }}
                      className="px-3 py-1.5 text-[12.5px] font-mono text-muted border border-panel rounded hover:border-cyan-800 hover:text-cyan-400 transition-colors cursor-pointer"
                    >
                      {hint}
                    </button>
                  ))}
                </div>
              </div>
            ) : (
              <div className="max-w-3xl mx-auto px-4 py-4 space-y-4">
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
                      <div className={`font-mono text-[13.75px] leading-relaxed whitespace-pre-wrap break-words ${
                        m.role === "user" ? "text-heading" : "text-secondary"
                      }`}>
                        {m.content}
                      </div>
                      {m.role === "assistant" && m.model && (
                        <div className="mt-1.5 flex items-center gap-2 text-[12.5px] font-mono text-muted">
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

          <div className="border-t border-panel p-4 bg-panel/50">
            <div className="max-w-3xl mx-auto flex gap-2">
              <textarea
                ref={inputRef}
                value={input}
                onChange={(e) => setInput(e.target.value)}
                onKeyDown={handleKeyDown}
                placeholder="Напиши сообщение агенту..."
                className="flex-1 h-[36px] bg-panel border border-panel rounded-lg px-3 py-2 text-xs font-mono text-primary placeholder-muted resize-none outline-none focus:border-cyan-800/60 transition-colors leading-none"
              />
              <button
                onClick={send}
                disabled={busy || !input.trim()}
                className={`px-4 py-2 rounded-lg border transition-colors font-mono text-[13.75px] cursor-pointer ${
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

        {/* Правая панель — треды */}
        {showThreads && (
          <div className="w-64 border-l border-panel bg-panel/40 overflow-y-auto shrink-0">
            <div className="h-7 bg-panel/80 border-b border-panel flex items-center justify-between px-3">
              <span className="text-[11.25px] font-mono text-secondary uppercase tracking-wider">Диалоги</span>
              <button
                onClick={newThread}
                className="flex items-center gap-1 px-1.5 py-0.5 text-[11.25px] font-mono text-cyan-400 hover:text-white transition-colors cursor-pointer"
                title="Новый диалог"
              >
                <Plus className="w-2.5 h-2.5" /> New
              </button>
            </div>
            {threads.length === 0 && (
              <div className="px-3 py-6 text-[12.5px] font-mono text-muted text-center">Нет диалогов</div>
            )}
            {threads.map((t) => (
              <div
                key={t.id}
                className={`flex items-center gap-2 px-3 py-2 text-[12.5px] font-mono cursor-pointer transition-colors ${
                  t.id === thread?.id ? "bg-elevated text-cyan-400" : "text-secondary hover:bg-elevated"
                }`}
                onClick={() => switchThread(t.id)}
              >
                <div className="flex-1 min-w-0">
                  <div className="truncate">
                    {t.title || "Новый диалог"}
                  </div>
                  <div className="text-[12.5px] text-muted">
                    {new Date(t.updatedAt).toLocaleString("ru-RU", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" })}
                  </div>
                </div>
                <button
                  onClick={(e) => { e.stopPropagation(); handleDeleteThread(t.id); }}
                  className="text-muted hover:text-red-400 transition-colors cursor-pointer shrink-0"
                  title="Удалить диалог"
                >
                  <Trash2 className="w-3 h-3" />
                </button>
              </div>
            ))}
          </div>
        )}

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

      {/* Add Skill modal */}
      {showAddSkill && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60">
          <div className="bg-elevated border border-panel rounded-xl w-[500px] max-h-[80vh] flex flex-col shadow-2xl">
            <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
              <span className="text-[13.75px] font-mono text-primary font-semibold">Add Skill</span>
              <button onClick={() => setShowAddSkill(false)} className="text-muted hover:text-primary">
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="flex border-b border-panel">
              <button
                onClick={() => setAddSkillTab("text")}
                className={`flex-1 px-3 py-2 text-[12.5px] font-mono text-center transition-colors ${
                  addSkillTab === "text" ? "text-cyan-400 border-b border-cyan-800" : "text-muted hover:text-primary"
                }`}
              >
                <Code className="w-3 h-3 inline mr-1" /> Text
              </button>
              <button
                onClick={() => setAddSkillTab("github")}
                className={`flex-1 px-3 py-2 text-[12.5px] font-mono text-center transition-colors ${
                  addSkillTab === "github" ? "text-cyan-400 border-b border-cyan-800" : "text-muted hover:text-primary"
                }`}
              >
                <Link className="w-3 h-3 inline mr-1" /> From GitHub
              </button>
            </div>
            <div className="p-4 space-y-3 overflow-y-auto">
              <input
                value={addSkillName}
                onChange={(e) => setAddSkillName(e.target.value)}
                placeholder="Skill name (e.g. my-custom-skill)"
                className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60"
              />
              {addSkillTab === "text" ? (
                <textarea
                  value={addSkillBody}
                  onChange={(e) => setAddSkillBody(e.target.value)}
                  placeholder="Paste SKILL.md content here..."
                  rows={14}
                  className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60 resize-none"
                />
              ) : (
                <div className="space-y-2">
                  <input
                    value={addSkillGithubUrl}
                    onChange={(e) => setAddSkillGithubUrl(e.target.value)}
                    placeholder="Raw GitHub URL (e.g. https://raw.githubusercontent.com/.../SKILL.md)"
                    className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60"
                  />
                  <button
                    onClick={async () => {
                      try {
                        const res = await fetch(addSkillGithubUrl);
                        if (!res.ok) throw new Error(`HTTP ${res.status}`);
                        const text = await res.text();
                        setAddSkillBody(text);
                        setAddSkillTab("text");
                      } catch (e) {
                        logger.error("Failed to fetch from GitHub", e);
                      }
                    }}
                    className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors"
                  >
                    Fetch
                  </button>
                </div>
              )}
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button
                onClick={() => setShowAddSkill(false)}
                className="px-3 py-1.5 text-[12.5px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors"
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
                    setAddSkillGithubUrl("");
                    reloadData();
                  } catch (e) {
                    logger.error("Failed to create skill", e);
                  }
                }}
                className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors"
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
              <span className="text-[13.75px] font-mono text-primary font-semibold">Add MCP Server</span>
              <button onClick={() => setShowAddMCP(false)} className="text-muted hover:text-primary">
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="flex border-b border-panel">
              <button
                onClick={() => setMcpTab("url")}
                className={`flex-1 px-3 py-2 text-[12.5px] font-mono text-center transition-colors ${
                  mcpTab === "url" ? "text-cyan-400 border-b border-cyan-800" : "text-muted hover:text-primary"
                }`}
              >
                <Link className="w-3 h-3 inline mr-1" /> By URL
              </button>
              <button
                onClick={() => setMcpTab("config")}
                className={`flex-1 px-3 py-2 text-[12.5px] font-mono text-center transition-colors ${
                  mcpTab === "config" ? "text-cyan-400 border-b border-cyan-800" : "text-muted hover:text-primary"
                }`}
              >
                <Code className="w-3 h-3 inline mr-1" /> Config
              </button>
              <button
                onClick={() => setMcpTab("github")}
                className={`flex-1 px-3 py-2 text-[12.5px] font-mono text-center transition-colors ${
                  mcpTab === "github" ? "text-cyan-400 border-b border-cyan-800" : "text-muted hover:text-primary"
                }`}
              >
                <Code className="w-3 h-3 inline mr-1" /> From GitHub
              </button>
            </div>
            <div className="p-4 space-y-3 overflow-y-auto">
              <input
                value={mcpName}
                onChange={(e) => setMcpName(e.target.value)}
                placeholder="Server name"
                className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60"
              />
              {mcpTab === "url" ? (
                <input
                  value={mcpUrl}
                  onChange={(e) => setMcpUrl(e.target.value)}
                  placeholder="MCP SSE URL (e.g. https://mcp.example.com/sse)"
                  className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60"
                />
              ) : mcpTab === "config" ? (
                <div className="space-y-2">
                  <input
                    value={mcpCommand}
                    onChange={(e) => setMcpCommand(e.target.value)}
                    placeholder="Command (e.g. npx)"
                    className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60"
                  />
                  <input
                    value={mcpArgs}
                    onChange={(e) => setMcpArgs(e.target.value)}
                    placeholder="Args (comma-separated, e.g. -y, @modelcontextprotocol/server-filesystem, /path)"
                    className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60"
                  />
                  <textarea
                    value={mcpEnv}
                    onChange={(e) => setMcpEnv(e.target.value)}
                    placeholder='Env vars as JSON (optional, e.g. {"TOKEN": "abc"})'
                    rows={3}
                    className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60 resize-none"
                  />
                </div>
              ) : (
                <div className="space-y-2">
                  <input
                    value={mcpGithubUrl}
                    onChange={(e) => setMcpGithubUrl(e.target.value)}
                    placeholder="Raw GitHub URL (e.g. https://raw.githubusercontent.com/.../MCP config)"
                    className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60"
                  />
                  <button
                    onClick={async () => {
                      try {
                        const res = await fetch(mcpGithubUrl);
                        if (!res.ok) throw new Error(`HTTP ${res.status}`);
                        const text = await res.text();
                        try {
                          const parsed = JSON.parse(text);
                          if (parsed.name) setMcpName(parsed.name);
                          if (parsed.url) { setMcpUrl(parsed.url); setMcpTab("url"); }
                          else if (parsed.config) { setMcpCommand(parsed.config.command || ""); setMcpArgs((parsed.config.args || []).join(", ")); setMcpEnv(JSON.stringify(parsed.config.env || {}, null, 2)); setMcpTab("config"); }
                          return;
                        } catch {}
                        const cmdMatch = text.match(/Command:\s*(\S+)/);
                        const argsMatch = text.match(/Args:\s*(.+)/);
                        if (cmdMatch) {
                          setMcpCommand(cmdMatch[1]);
                          if (argsMatch) setMcpArgs(argsMatch[1]);
                          setMcpTab("config");
                        }
                      } catch (e) {
                        logger.error("Failed to fetch from GitHub", e);
                      }
                    }}
                    className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors"
                  >
                    Fetch
                  </button>
                </div>
              )}
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button
                onClick={() => setShowAddMCP(false)}
                className="px-3 py-1.5 text-[12.5px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors"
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
                      let env: Record<string, string> = {};
                      if (mcpEnv.trim()) {
                        try { env = JSON.parse(mcpEnv); } catch {}
                      }
                      await createMCPServer({ name: mcpName, config: { command: mcpCommand, args, env } });
                    }
                    setShowAddMCP(false);
                    setMcpName(""); setMcpUrl(""); setMcpCommand(""); setMcpArgs(""); setMcpEnv(""); setMcpGithubUrl("");
                    reloadData();
                  } catch (e) {
                    logger.error("Failed to add MCP server", e);
                  }
                }}
                className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors"
              >
                Add
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Edit MCP modal */}
      {editMCP && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60">
          <div className="bg-elevated border border-panel rounded-xl w-[500px] max-h-[80vh] flex flex-col shadow-2xl">
            <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
              <span className="text-[13.75px] font-mono text-primary font-semibold">Edit MCP Server: {editMCP.name}</span>
              <button onClick={() => setEditMCP(null)} className="text-muted hover:text-primary">
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="p-4 space-y-3 overflow-y-auto">
              <textarea
                value={mcpRawJson || JSON.stringify(editMCP, null, 2)}
                onChange={(e) => setMcpRawJson(e.target.value)}
                rows={16}
                className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60 resize-none"
              />
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button
                onClick={() => setEditMCP(null)}
                className="px-3 py-1.5 text-[12.5px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors"
              >
                Cancel
              </button>
              <button
                onClick={async () => {
                  try {
                    const parsed = JSON.parse(mcpRawJson || JSON.stringify(editMCP));
                    await updateMCPServer(editMCP.name, parsed);
                    setEditMCP(null);
                    setMcpRawJson("");
                    reloadData();
                  } catch (e) {
                    logger.error("Failed to update MCP server", e);
                  }
                }}
                className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors"
              >
                Save
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Edit Skill modal */}
      {editSkillName && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60">
          <div className="bg-elevated border border-panel rounded-xl w-[600px] max-h-[80vh] flex flex-col shadow-2xl">
            <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
              <span className="text-[13.75px] font-mono text-primary font-semibold">Edit Skill: {editSkillName}</span>
              <button onClick={() => setEditSkillName(null)} className="text-muted hover:text-primary">
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="p-4 overflow-y-auto">
              <textarea
                value={editSkillBody}
                onChange={(e) => setEditSkillBody(e.target.value)}
                rows={18}
                className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60 resize-none"
              />
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button
                onClick={() => setEditSkillName(null)}
                className="px-3 py-1.5 text-[12.5px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors"
              >
                Cancel
              </button>
              <button
                onClick={async () => {
                  setEditSaving(true);
                  try {
                    await updateSkill(editSkillName, editSkillBody);
                    setEditSkillName(null);
                    reloadData();
                  } catch (e) {
                    logger.error("Failed to update skill", e);
                  } finally {
                    setEditSaving(false);
                  }
                }}
                disabled={editSaving}
                className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors disabled:opacity-50"
              >
                Save
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Edit Claude.md modal */}
      {editClaudeMdPath && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60">
          <div className="bg-elevated border border-panel rounded-xl w-[600px] max-h-[80vh] flex flex-col shadow-2xl">
            <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
              <span className="text-[13.75px] font-mono text-primary font-semibold">Edit Claude.md: {editClaudeMdPath}</span>
              <button onClick={() => setEditClaudeMdPath(null)} className="text-muted hover:text-primary">
                <X className="w-3.5 h-3.5" />
              </button>
            </div>
            <div className="p-4 overflow-y-auto">
              <textarea
                value={editClaudeMdBody}
                onChange={(e) => setEditClaudeMdBody(e.target.value)}
                rows={18}
                className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60 resize-none"
              />
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button
                onClick={() => setEditClaudeMdPath(null)}
                className="px-3 py-1.5 text-[12.5px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors"
              >
                Cancel
              </button>
              <button
                onClick={async () => {
                  setEditSaving(true);
                  try {
                    await saveClaudeMdFile(editClaudeMdPath, editClaudeMdBody);
                    setEditClaudeMdPath(null);
                    reloadData();
                  } catch (e) {
                    logger.error("Failed to update claude.md file", e);
                  } finally {
                    setEditSaving(false);
                  }
                }}
                disabled={editSaving}
                className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors disabled:opacity-50"
              >
                Save
              </button>
            </div>
          </div>
        </div>
      )}

    </div>
  );
}
