import { useState, useEffect } from "react";
import { ArrowLeft, Wrench, Plus, Trash2, Code, X, ExternalLink } from "lucide-react";
import { fetchFCCSkills, createSkill, toggleSkill, type SkillInfo } from "../services/api";
import { logger } from "../utils/logger";

interface Props {
  onBack: () => void;
}

export function SkillsPage({ onBack }: Props) {
  const [skills, setSkills] = useState<SkillInfo[]>([]);
  const [showAdd, setShowAdd] = useState(false);
  const [addName, setAddName] = useState("");
  const [addBody, setAddBody] = useState("");
  const [addTab, setAddTab] = useState<"text" | "github">("text");
  const [addGithubUrl, setAddGithubUrl] = useState("");
  const [editSkill, setEditSkill] = useState<SkillInfo | null>(null);
  const [editBody, setEditBody] = useState("");

  useEffect(() => {
    fetchFCCSkills().then(setSkills).catch(() => logger.warn("Failed to fetch skills"));
  }, []);

  const refresh = () => fetchFCCSkills().then(setSkills).catch(() => {});

  const handleToggle = async (name: string, enabled: boolean) => {
    try {
      await toggleSkill(name, enabled);
      setSkills((prev) => prev.map((s) => (s.name === name ? { ...s, enabled } : s)));
    } catch { logger.error("Failed to toggle skill"); }
  };

  const handleCreate = async () => {
    try {
      await createSkill(addName, addBody);
      setShowAdd(false);
      setAddName(""); setAddBody(""); setAddGithubUrl("");
      refresh();
    } catch { logger.error("Failed to create skill"); }
  };

  const handleEditSave = async () => {
    if (!editSkill) return;
    try {
      await createSkill(editSkill.name, editBody);
      setEditSkill(null);
      setEditBody("");
      refresh();
    } catch { logger.error("Failed to update skill"); }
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
          <button onClick={() => { setAddTab("text"); setAddName(""); setAddBody(""); setShowAdd(true); }} className="flex items-center gap-1 px-2 py-1 text-[12.5px] font-mono rounded border border-cyan-800/40 text-cyan-400 hover:text-white transition-colors cursor-pointer">
            <Plus className="w-3 h-3" /> Add Skill
          </button>
        </div>
      </div>

      <div className="flex-1 overflow-y-auto p-4">
        <div className="max-w-4xl mx-auto space-y-1">
          {skills.length === 0 && (
            <div className="text-[12.5px] font-mono text-muted text-center py-8">No skills loaded</div>
          )}
          {skills.map((s) => (
            <div key={s.name} className="flex items-center gap-3 border border-panel rounded-lg px-3 py-2 hover:bg-panel/40 transition-colors">
              <input type="checkbox" checked={s.enabled} onChange={(e) => handleToggle(s.name, e.target.checked)} className="w-3 h-3 accent-cyan-600 shrink-0" />
              <Wrench className="w-3.5 h-3.5 text-cyan-400 shrink-0" />
              <div className="flex-1 min-w-0">
                <div className="text-[13.75px] font-mono text-primary font-semibold">{s.title || s.name}</div>
                <div className="text-[11.25px] font-mono text-muted truncate">{s.description || ""}</div>
                <div className="text-[12.5px] font-mono text-muted mt-0.5">{s.tools?.length || 0} tools</div>
              </div>
              <button onClick={() => { setEditSkill(s); setEditBody(""); }} className="text-muted hover:text-cyan-400 transition-colors cursor-pointer" title="Edit SKILL.md">
                <Code className="w-3 h-3" />
              </button>
              <button onClick={async () => { if (!confirm(`Delete skill "${s.name}"?`)) return; try { await createSkill(s.name, ""); refresh(); } catch {} }} className="text-muted hover:text-red-400 transition-colors cursor-pointer" title="Delete">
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
              <span className="text-[13.75px] font-mono text-primary font-semibold">Add Skill</span>
              <button onClick={() => setShowAdd(false)} className="text-muted hover:text-primary"><X className="w-3.5 h-3.5" /></button>
            </div>
            <div className="flex border-b border-panel">
              <button onClick={() => setAddTab("text")} className={`flex-1 px-3 py-2 text-[12.5px] font-mono text-center transition-colors ${addTab === "text" ? "text-cyan-400 border-b border-cyan-800" : "text-muted hover:text-primary"}`}><Code className="w-3 h-3 inline mr-1" /> Text</button>
              <button onClick={() => setAddTab("github")} className={`flex-1 px-3 py-2 text-[12.5px] font-mono text-center transition-colors ${addTab === "github" ? "text-cyan-400 border-b border-cyan-800" : "text-muted hover:text-primary"}`}><ExternalLink className="w-3 h-3 inline mr-1" /> From GitHub</button>
            </div>
            <div className="p-4 space-y-3 overflow-y-auto">
              <input value={addName} onChange={(e) => setAddName(e.target.value)} placeholder="Skill name (e.g. my-custom-skill)" className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60" />
              {addTab === "text" ? (
                <textarea value={addBody} onChange={(e) => setAddBody(e.target.value)} placeholder="Paste SKILL.md content here..." rows={14} className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60 resize-none" />
              ) : (
                <div className="space-y-2">
                  <input value={addGithubUrl} onChange={(e) => setAddGithubUrl(e.target.value)} placeholder="Raw GitHub URL (e.g. https://raw.githubusercontent.com/.../SKILL.md)" className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60" />
                  <button onClick={async () => { try { const res = await fetch(addGithubUrl); if (!res.ok) throw new Error(); setAddBody(await res.text()); setAddTab("text"); } catch { logger.error("Failed to fetch"); } }} className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors">Fetch</button>
                </div>
              )}
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button onClick={() => setShowAdd(false)} className="px-3 py-1.5 text-[12.5px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors">Cancel</button>
              <button onClick={handleCreate} disabled={!addName || !addBody} className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors disabled:opacity-40">Create</button>
            </div>
          </div>
        </div>
      )}

      {editSkill && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60">
          <div className="bg-elevated border border-panel rounded-xl w-[520px] max-h-[80vh] flex flex-col shadow-2xl">
            <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
              <span className="text-[13.75px] font-mono text-primary font-semibold">Edit SKILL.md — {editSkill.name}</span>
              <button onClick={() => setEditSkill(null)} className="text-muted hover:text-primary"><X className="w-3.5 h-3.5" /></button>
            </div>
            <div className="p-4 space-y-3 overflow-y-auto">
              <textarea value={editBody} onChange={(e) => setEditBody(e.target.value)} placeholder="SKILL.md content will be fetched on save..." rows={18} className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60 resize-none" />
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button onClick={() => setEditSkill(null)} className="px-3 py-1.5 text-[12.5px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors">Cancel</button>
              <button onClick={handleEditSave} disabled={!editBody} className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors disabled:opacity-40">Save</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
