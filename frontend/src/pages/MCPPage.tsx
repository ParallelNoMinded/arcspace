import { useState, useEffect } from "react";
import { ArrowLeft, Link, Plus, Trash2, Code, X } from "lucide-react";
import { fetchMCPServers, createMCPServer, deleteMCPServer, updateMCPServer, toggleMCPServer, type MCPServerEntry } from "../services/api";
import { logger } from "../utils/logger";

interface Props {
  onBack: () => void;
}

export function MCPPage({ onBack }: Props) {
  const [servers, setServers] = useState<MCPServerEntry[]>([]);
  const [showAdd, setShowAdd] = useState(false);
  const [mcpTab, setMcpTab] = useState<"url" | "config" | "github">("url");
  const [mcpName, setMcpName] = useState("");
  const [mcpUrl, setMcpUrl] = useState("");
  const [mcpCommand, setMcpCommand] = useState("");
  const [mcpArgs, setMcpArgs] = useState("");
  const [mcpEnv, setMcpEnv] = useState("");
  const [mcpGithubUrl, setMcpGithubUrl] = useState("");
  const [editServer, setEditServer] = useState<MCPServerEntry | null>(null);
  const [editJson, setEditJson] = useState("");

  useEffect(() => {
    fetchMCPServers().then(setServers).catch(() => logger.warn("Failed to fetch MCP servers"));
  }, []);

  const refresh = () => fetchMCPServers().then(setServers).catch(() => {});

  const handleAdd = async () => {
    try {
      if (mcpTab === "url") {
        await createMCPServer({ name: mcpName, url: mcpUrl });
      } else {
        const args = mcpArgs ? mcpArgs.split(",").map((a) => a.trim()).filter(Boolean) : [];
        let env: Record<string, string> = {};
        if (mcpEnv.trim()) { try { env = JSON.parse(mcpEnv); } catch {} }
        await createMCPServer({ name: mcpName, config: { command: mcpCommand, args, env } });
      }
      setShowAdd(false);
      setMcpName(""); setMcpUrl(""); setMcpCommand(""); setMcpArgs(""); setMcpEnv(""); setMcpGithubUrl("");
      refresh();
    } catch { logger.error("Failed to add MCP server"); }
  };

  const handleEditSave = async () => {
    if (!editServer) return;
    try {
      const parsed = JSON.parse(editJson);
      await updateMCPServer(editServer.name, parsed);
      setEditServer(null);
      setEditJson("");
      refresh();
    } catch { logger.error("Failed to update MCP server"); }
  };

  return (
    <div className="h-full flex flex-col bg-page">
      <div className="h-12 border-b border-panel bg-panel/60 backdrop-blur-md flex items-center justify-between px-4 shrink-0">
        <div className="flex items-center gap-3">
          <button onClick={onBack} className="flex items-center gap-1.5 px-2 py-1 text-[12.5px] font-mono text-muted hover:text-cyan-400 transition-colors cursor-pointer">
            <ArrowLeft className="w-3 h-3" />
            Назад
          </button>
        </div>
        <div className="flex items-center gap-2">
          <button onClick={() => { setMcpTab("url"); setMcpName(""); setMcpUrl(""); setMcpCommand(""); setMcpArgs(""); setMcpEnv(""); setShowAdd(true); }} className="flex items-center gap-1 px-2 py-1 text-[12.5px] font-mono rounded border border-cyan-800/40 text-cyan-400 hover:text-white transition-colors cursor-pointer">
            <Plus className="w-3 h-3" /> Add MCP Server
          </button>
        </div>
      </div>

      <div className="flex-1 overflow-y-auto p-4">
        <div className="max-w-4xl mx-auto space-y-1">
          {servers.length === 0 && (
            <div className="text-[12.5px] font-mono text-muted text-center py-8">No MCP servers configured</div>
          )}
          {servers.map((s) => (
            <div key={s.name} className="flex items-center gap-3 border border-panel rounded-lg px-3 py-2 hover:bg-panel/40 transition-colors">
              <input type="checkbox" checked={s.enabled !== false} onChange={async (e) => { await toggleMCPServer(s.name, e.target.checked); setServers((prev) => prev.map((x) => x.name === s.name ? { ...x, enabled: e.target.checked } : x)); }} className="w-3 h-3 accent-cyan-600 shrink-0" />
              <Link className="w-3.5 h-3.5 text-cyan-400 shrink-0" />
              <div className="flex-1 min-w-0">
                <div className="text-[13.75px] font-mono text-primary font-semibold">{s.name}</div>
                <div className="text-[11.25px] font-mono text-muted truncate">{s.url || s.config?.command || ""}</div>
                {s.config?.env && Object.keys(s.config.env).length > 0 && (
                  <div className="text-[12.5px] font-mono text-muted mt-0.5">env: {Object.keys(s.config.env).join(", ")}</div>
                )}
              </div>
              <button onClick={() => { setEditServer(s); setEditJson(JSON.stringify(s, null, 2)); }} className="text-muted hover:text-cyan-400 transition-colors cursor-pointer" title="Edit">
                <Code className="w-3 h-3" />
              </button>
              <button onClick={async () => { if (!confirm(`Delete MCP server "${s.name}"?`)) return; await deleteMCPServer(s.name); refresh(); }} className="text-muted hover:text-red-400 transition-colors cursor-pointer" title="Delete">
                <Trash2 className="w-3 h-3" />
              </button>
            </div>
          ))}
        </div>
      </div>

      {showAdd && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60">
          <div className="bg-elevated border border-panel rounded-xl w-[520px] max-h-[80vh] flex flex-col shadow-2xl">
            <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
              <span className="text-[13.75px] font-mono text-primary font-semibold">Add MCP Server</span>
              <button onClick={() => setShowAdd(false)} className="text-muted hover:text-primary"><X className="w-3.5 h-3.5" /></button>
            </div>
            <div className="flex border-b border-panel">
              <button onClick={() => setMcpTab("url")} className={`flex-1 px-3 py-2 text-[12.5px] font-mono text-center transition-colors ${mcpTab === "url" ? "text-cyan-400 border-b border-cyan-800" : "text-muted hover:text-primary"}`}><Link className="w-3 h-3 inline mr-1" /> By URL</button>
              <button onClick={() => setMcpTab("config")} className={`flex-1 px-3 py-2 text-[12.5px] font-mono text-center transition-colors ${mcpTab === "config" ? "text-cyan-400 border-b border-cyan-800" : "text-muted hover:text-primary"}`}><Code className="w-3 h-3 inline mr-1" /> Config</button>
              <button onClick={() => setMcpTab("github")} className={`flex-1 px-3 py-2 text-[12.5px] font-mono text-center transition-colors ${mcpTab === "github" ? "text-cyan-400 border-b border-cyan-800" : "text-muted hover:text-primary"}`}><Code className="w-3 h-3 inline mr-1" /> From GitHub</button>
            </div>
            <div className="p-4 space-y-3 overflow-y-auto">
              <input value={mcpName} onChange={(e) => setMcpName(e.target.value)} placeholder="Server name" className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60" />
              {mcpTab === "url" ? (
                <input value={mcpUrl} onChange={(e) => setMcpUrl(e.target.value)} placeholder="MCP SSE URL (e.g. https://mcp.example.com/sse)" className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60" />
              ) : mcpTab === "config" ? (
                <div className="space-y-2">
                  <input value={mcpCommand} onChange={(e) => setMcpCommand(e.target.value)} placeholder="Command (e.g. uvx)" className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60" />
                  <input value={mcpArgs} onChange={(e) => setMcpArgs(e.target.value)} placeholder="Args (comma-separated)" className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60" />
                  <textarea value={mcpEnv} onChange={(e) => setMcpEnv(e.target.value)} placeholder='Env vars as JSON (optional, e.g. {"TOKEN": "abc"})' rows={3} className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60 resize-none" />
                </div>
              ) : (
                <div className="space-y-2">
                  <input value={mcpGithubUrl} onChange={(e) => setMcpGithubUrl(e.target.value)} placeholder="Raw GitHub URL" className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60" />
                  <button onClick={async () => { try { const res = await fetch(mcpGithubUrl); if (!res.ok) throw new Error(); const text = await res.text(); try { const parsed = JSON.parse(text); if (parsed.name) setMcpName(parsed.name); if (parsed.url) { setMcpUrl(parsed.url); setMcpTab("url"); } else if (parsed.config) { setMcpCommand(parsed.config.command || ""); setMcpArgs((parsed.config.args || []).join(", ")); setMcpEnv(JSON.stringify(parsed.config.env || {}, null, 2)); setMcpTab("config"); } } catch { const cmdMatch = text.match(/Command:\s*(\S+)/); if (cmdMatch) { setMcpCommand(cmdMatch[1]); const argsMatch = text.match(/Args:\s*(.+)/); if (argsMatch) setMcpArgs(argsMatch[1]); setMcpTab("config"); } } } catch { logger.error("Failed to fetch"); } }} className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors">Fetch</button>
                </div>
              )}
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button onClick={() => setShowAdd(false)} className="px-3 py-1.5 text-[12.5px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors">Cancel</button>
              <button onClick={handleAdd} disabled={!mcpName} className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors disabled:opacity-40">Add</button>
            </div>
          </div>
        </div>
      )}

      {editServer && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60">
          <div className="bg-elevated border border-panel rounded-xl w-[520px] max-h-[80vh] flex flex-col shadow-2xl">
            <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
              <span className="text-[13.75px] font-mono text-primary font-semibold">Edit MCP Server: {editServer.name}</span>
              <button onClick={() => setEditServer(null)} className="text-muted hover:text-primary"><X className="w-3.5 h-3.5" /></button>
            </div>
            <div className="p-4 space-y-3 overflow-y-auto">
              <textarea value={editJson} onChange={(e) => setEditJson(e.target.value)} rows={16} className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60 resize-none" />
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button onClick={() => setEditServer(null)} className="px-3 py-1.5 text-[12.5px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors">Cancel</button>
              <button onClick={handleEditSave} disabled={!editJson} className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors disabled:opacity-40">Save</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
