import { useState } from "react";
import { Bot, Send, RefreshCw, User, Trash2, ChevronDown, ChevronRight, Wrench, Cpu } from "lucide-react";
import { useAgentChat, AGENT_MODELS } from "../hooks/useAgentChat";

export function AgentPanel() {
  const {
    msgs, input, setInput, busy, status,
    selectedModel, setSelectedModel,
    providers, skills,
    toggleProvider, send, clearChat, bottomRef,
  } = useAgentChat();
  const [showProviders, setShowProviders] = useState(false);
  const [showSkills, setShowSkills] = useState(false);

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      send();
    }
  };

  return (
    <div className="h-full flex flex-col bg-page">
      <div className="h-7 bg-panel/90 border-b border-panel flex items-center px-3 gap-2 shrink-0">
        <Bot className="w-3 h-3 text-cyan-400" />
        <span className="text-[9px] font-mono text-secondary uppercase tracking-wider">AI Agent</span>

        <select
          value={selectedModel}
          onChange={(e) => setSelectedModel(e.target.value)}
          className="ml-2 bg-elevated border border-panel rounded px-2 py-0.5 text-[9px] font-mono text-primary outline-none focus:border-cyan-800/60"
        >
          {AGENT_MODELS.map((m) => (
            <option key={m} value={m}>{m}</option>
          ))}
        </select>

        <div className={`w-1.5 h-1.5 rounded-full ml-2 ${
          status === "online" ? "bg-emerald-400 shadow-[0_0_6px_rgba(52,211,153,0.6)]"
          : status === "offline" ? "bg-red-400 shadow-[0_0_6px_rgba(239,68,68,0.6)]"
          : "bg-amber-400 animate-pulse"
        }`} />

        {msgs.length > 0 && (
          <button
            onClick={clearChat}
            className="flex items-center gap-1 px-2 py-0.5 text-[9px] font-mono text-muted hover:text-red-400 transition-colors ml-auto"
          >
            <Trash2 className="w-2.5 h-2.5" />
            Очистить
          </button>
        )}
      </div>

      <div className="border-b border-panel bg-panel/30">
        <button
          onClick={() => setShowProviders(!showProviders)}
          className="flex items-center gap-2 w-full px-3 py-1.5 text-[9px] font-mono text-muted hover:text-primary transition-colors"
        >
          {showProviders ? <ChevronDown className="w-2.5 h-2.5" /> : <ChevronRight className="w-2.5 h-2.5" />}
          <Cpu className="w-2.5 h-2.5" />
          Providers ({providers.length})
        </button>
        {showProviders && (
          <div className="px-4 pb-2 space-y-1">
            {providers.map((p) => (
              <label key={p.name} className="flex items-center gap-2 py-0.5 cursor-pointer">
                <input
                  type="checkbox"
                  checked={p.enabled}
                  onChange={(e) => toggleProvider(p.name, e.target.checked)}
                  className="w-2.5 h-2.5 accent-cyan-600"
                />
                <span className="text-[9px] font-mono text-secondary">{p.name}</span>
                <span className="text-[8px] font-mono text-muted ml-auto">{p.model}</span>
              </label>
            ))}
          </div>
        )}

        <button
          onClick={() => setShowSkills(!showSkills)}
          className="flex items-center gap-2 w-full px-3 py-1.5 text-[9px] font-mono text-muted hover:text-primary transition-colors border-t border-panel/50"
        >
          {showSkills ? <ChevronDown className="w-2.5 h-2.5" /> : <ChevronRight className="w-2.5 h-2.5" />}
          <Wrench className="w-2.5 h-2.5" />
          Skills ({skills.length})
        </button>
        {showSkills && (
          <div className="px-4 pb-2 space-y-1">
            {skills.map((s) => (
              <div key={s.name} className="py-0.5">
                <div className="flex items-center gap-2">
                  <span className="text-[9px] font-mono text-secondary">{s.name}</span>
                  <span className="text-[8px] font-mono text-muted">{s.tools.length} tools</span>
                </div>
                {s.tools.map((t) => (
                  <div key={t.name} className="ml-4 text-[8px] font-mono text-muted">
                    └ {t.name}
                  </div>
                ))}
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="flex-1 overflow-y-auto">
        {msgs.length === 0 ? (
          <div className="h-full flex flex-col items-center justify-center text-center px-6">
            <Bot className="w-10 h-10 text-muted mb-4" />
            <p className="text-[11px] font-mono text-muted max-w-md leading-relaxed">
              Чат с AI-агентом. Выбери модель, включи провайдеры и скиллы.
            </p>
            <div className="mt-6 flex flex-wrap gap-2 justify-center">
              {["Напиши код REST API на Go", "Сгенерируй D2-схему микросервисов", "Что такое SEC-OP-01?"].map((hint) => (
                <button
                  key={hint}
                  onClick={() => { setInput(hint); }}
                  className="px-3 py-1.5 text-[9px] font-mono text-muted border border-panel rounded hover:border-cyan-800 hover:text-cyan-400 transition-colors"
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
                <div className={`w-6 h-6 rounded-full flex items-center justify-center shrink-0 mt-0.5 ${
                  m.role === "user" ? "bg-elevated" : "bg-cyan-950"
                }`}>
                  {m.role === "user" ? (
                    <User className="w-3 h-3 text-secondary" />
                  ) : (
                    <Bot className="w-3 h-3 text-cyan-400" />
                  )}
                </div>
                <div className="flex-1 min-w-0">
                  <div className={`font-mono text-[10px] leading-relaxed whitespace-pre-wrap break-words ${
                    m.role === "user" ? "text-primary" : "text-secondary"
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
            className="flex-1 bg-panel border border-panel rounded-lg px-3 py-2 text-[11px] font-mono text-primary placeholder-muted resize-none outline-none focus:border-cyan-800/60 transition-colors"
          />
          <button
            onClick={send}
            disabled={busy || !input.trim()}
            className={`px-3 py-2 rounded-lg border transition-colors font-mono text-[10px] ${
              busy || !input.trim()
                ? "bg-elevated border-panel text-muted cursor-not-allowed"
                : "bg-cyan-950 border-cyan-800/60 text-cyan-400 hover:bg-cyan-900 hover:text-white"
            }`}
          >
            {busy ? (
              <RefreshCw className="w-3.5 h-3.5 animate-spin" />
            ) : (
              <Send className="w-3.5 h-3.5" />
            )}
          </button>
        </div>
      </div>
    </div>
  );
}
