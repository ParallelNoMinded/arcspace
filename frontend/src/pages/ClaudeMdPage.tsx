import { useState, useEffect } from "react";
import { ArrowLeft, FileText, Plus, Trash2, Code, X } from "lucide-react";
import { listClaudeMdFiles, getClaudeMdFile, saveClaudeMdFile, deleteClaudeMdFile, type ClaudeMdFile } from "../services/api";
import { logger } from "../utils/logger";

interface Props {
  onBack: () => void;
}

export function ClaudeMdPage({ onBack }: Props) {
  const [files, setFiles] = useState<ClaudeMdFile[]>([]);
  const [showAdd, setShowAdd] = useState(false);
  const [addPath, setAddPath] = useState("");
  const [addBody, setAddBody] = useState("");
  const [editPath, setEditPath] = useState<string | null>(null);
  const [editBody, setEditBody] = useState("");
  const [editLoading, setEditLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    listClaudeMdFiles().then(setFiles).catch(() => logger.warn("Failed to fetch claude.md files"));
  }, []);

  const refresh = () => listClaudeMdFiles().then(setFiles).catch(() => {});

  const handleAdd = async () => {
    const path = addPath.trim();
    if (!path) return;
    try {
      await saveClaudeMdFile(path, addBody);
      setShowAdd(false);
      setAddPath("");
      setAddBody("");
      refresh();
    } catch (e) {
      logger.error("Failed to create claude.md file", e);
    }
  };

  const handleEditOpen = async (name: string) => {
    setEditLoading(true);
    try {
      const f = await getClaudeMdFile(name);
      setEditPath(f.name);
      setEditBody(f.body);
    } catch (e) {
      logger.error("Failed to load claude.md file", e);
    } finally {
      setEditLoading(false);
    }
  };

  const handleEditSave = async () => {
    if (!editPath) return;
    setSaving(true);
    try {
      await saveClaudeMdFile(editPath, editBody);
      setEditPath(null);
      setEditBody("");
      refresh();
    } catch (e) {
      logger.error("Failed to update claude.md file", e);
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (name: string) => {
    if (!confirm(`Delete "${name}"? This will remove the file from the claude folder.`)) return;
    try {
      await deleteClaudeMdFile(name);
      refresh();
    } catch (e) {
      logger.error("Failed to delete claude.md file", e);
    }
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
          <button onClick={() => { setAddPath(""); setAddBody(""); setShowAdd(true); }} className="flex items-center gap-1 px-2 py-1 text-[12.5px] font-mono rounded border border-cyan-800/40 text-cyan-400 hover:text-white transition-colors cursor-pointer">
            <Plus className="w-3 h-3" /> Add .md
          </button>
        </div>
      </div>

      <div className="flex-1 overflow-y-auto p-4">
        <div className="max-w-4xl mx-auto space-y-1">
          {files.length === 0 && (
            <div className="text-[12.5px] font-mono text-muted text-center py-8">No .md files in the claude folder</div>
          )}
          {files.map((f) => (
            <div key={f.name} className="flex items-center gap-3 border border-panel rounded-lg px-3 py-2 hover:bg-panel/40 transition-colors">
              <FileText className="w-3.5 h-3.5 text-emerald-400 shrink-0" />
              <div className="flex-1 min-w-0">
                <div className="text-[13.75px] font-mono text-primary font-semibold">{f.name}</div>
                <div className="text-[12.5px] font-mono text-muted mt-0.5">{f.size} b</div>
              </div>
              <button onClick={() => handleEditOpen(f.name)} disabled={editLoading} className="text-muted hover:text-cyan-400 transition-colors cursor-pointer" title="Edit">
                <Code className="w-3 h-3" />
              </button>
              <button onClick={() => handleDelete(f.name)} className="text-muted hover:text-red-400 transition-colors cursor-pointer" title="Delete">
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
              <span className="text-[13.75px] font-mono text-primary font-semibold">Add .md File</span>
              <button onClick={() => setShowAdd(false)} className="text-muted hover:text-primary"><X className="w-3.5 h-3.5" /></button>
            </div>
            <div className="p-4 space-y-3 overflow-y-auto">
              <input value={addPath} onChange={(e) => setAddPath(e.target.value)} placeholder="File path (e.g. rules/architecture.md or CLAUDE.md)" className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60" />
              <textarea value={addBody} onChange={(e) => setAddBody(e.target.value)} placeholder="Markdown content..." rows={14} className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60 resize-none" />
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button onClick={() => setShowAdd(false)} className="px-3 py-1.5 text-[12.5px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors">Cancel</button>
              <button onClick={handleAdd} disabled={!addPath.trim() || !addBody} className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors disabled:opacity-40">Create</button>
            </div>
          </div>
        </div>
      )}

      {editPath && (
        <div className="fixed inset-0 z-[100] flex items-center justify-center bg-black/60">
          <div className="bg-elevated border border-panel rounded-xl w-[600px] max-h-[80vh] flex flex-col shadow-2xl">
            <div className="flex items-center justify-between px-4 py-3 border-b border-panel">
              <span className="text-[13.75px] font-mono text-primary font-semibold">Edit .md — {editPath}</span>
              <button onClick={() => setEditPath(null)} className="text-muted hover:text-primary"><X className="w-3.5 h-3.5" /></button>
            </div>
            <div className="p-4 overflow-y-auto">
              <textarea value={editBody} onChange={(e) => setEditBody(e.target.value)} rows={18} className="w-full bg-panel border border-panel rounded px-3 py-2 text-[12.5px] font-mono text-primary placeholder-muted outline-none focus:border-cyan-800/60 resize-none" />
            </div>
            <div className="flex justify-end gap-2 px-4 py-3 border-t border-panel">
              <button onClick={() => setEditPath(null)} className="px-3 py-1.5 text-[12.5px] font-mono text-muted hover:text-primary border border-panel rounded transition-colors">Cancel</button>
              <button onClick={handleEditSave} disabled={saving} className="px-3 py-1.5 text-[12.5px] font-mono text-cyan-400 bg-cyan-950 border border-cyan-800/60 rounded hover:bg-cyan-900 transition-colors disabled:opacity-50">Save</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
