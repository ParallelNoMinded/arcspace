import { useState, useEffect, useRef, useCallback } from "react";
import { ChevronRight, ChevronDown, FileIcon, Folder, Plus, Pencil, Trash2, X, Check } from "lucide-react";
import { writeFile, createDir, renameFile, deleteFile } from "../services/api";
import { logger } from "../utils/logger";

interface TreeNode {
  name: string;
  path: string;
  type: "file" | "dir";
  children?: TreeNode[];
}

interface Props {
  onSelectFile: (path: string, content: string) => void;
  exclude?: string[];
}

interface ListDirEntry {
  name: string;
  path: string;
  type: string;
}

async function fetchDir(path: string): Promise<TreeNode[]> {
  try {
    const res = await fetch(`/api/tools/list-dir?path=${encodeURIComponent(path)}`);
    if (!res.ok) return [];
    const data = await res.json();
    const items: ListDirEntry[] = [];
    if (data.content?.[0]?.text) {
      for (const line of data.content[0].text.split("\n").filter(Boolean)) {
        const trimmed = line.trim();
        const isDir = trimmed.endsWith("/");
        const name = trimmed.replace(/\/$/, "");
        items.push({
          name,
          path: path ? `${path}/${name}` : name,
          type: isDir ? "dir" : "file",
        });
      }
    }
    return items.map((item) => ({
      name: item.name,
      path: item.path,
      type: item.type as "file" | "dir",
    }));
  } catch (err) {
    logger.warn("Failed to fetch directory", err);
    return [];
  }
}

const deniedNames = ["", ".", ".."];

function isValidName(name: string): boolean {
  return !deniedNames.includes(name) && !name.includes("/") && !name.includes("\\");
}

interface CtxMenu {
  x: number;
  y: number;
  node: TreeNode;
}

function TreeNodeItem({
  node,
  depth,
  onSelectFile,
  onRefresh,
}: {
  node: TreeNode;
  depth: number;
  onSelectFile: (path: string, content: string) => void;
  onRefresh: () => void;
}) {
  const [expanded, setExpanded] = useState(depth < 1);
  const [childNodes, setChildNodes] = useState<TreeNode[]>(node.children || []);
  const [loading, setLoading] = useState(false);
  const [ctxMenu, setCtxMenu] = useState<CtxMenu | null>(null);
  const [creating, setCreating] = useState<"file" | "dir" | null>(null);
  const [createName, setCreateName] = useState("");
  const [renaming, setRenaming] = useState(false);
  const [renameValue, setRenameValue] = useState(node.name);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (creating || renaming) {
      inputRef.current?.focus();
    }
  }, [creating, renaming]);

  const loadChildren = useCallback(async () => {
    setLoading(true);
    const fetched = await fetchDir(node.path);
    setChildNodes(fetched);
    setLoading(false);
  }, [node.path]);

  const handleToggle = async () => {
    if (node.type === "dir") {
      if (!expanded && childNodes.length === 0) {
        await loadChildren();
      }
      setExpanded(!expanded);
    }
  };

  const handleFileClick = async () => {
    if (node.type === "file") {
      try {
        const res = await fetch(`/api/tools/read-file?path=${encodeURIComponent(node.path)}`);
        if (!res.ok) {
          onSelectFile(node.path, "// Error: failed to read file");
          return;
        }
        const data = await res.json();
        const content = data.content?.[0]?.text || "// Error: empty response";
        onSelectFile(node.path, content);
      } catch (err) {
        onSelectFile(node.path, "// Error: " + (err instanceof Error ? err.message : "unknown error"));
      }
    }
  };

  const handleContextMenu = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setCtxMenu({ x: e.clientX, y: e.clientY, node });
  };

  const closeCtxMenu = () => setCtxMenu(null);

  const doCreate = async (type: "file" | "dir") => {
    if (!isValidName(createName)) return;
    const childPath = node.path + "/" + createName;
    try {
      if (type === "file") {
        await writeFile(childPath, "");
      } else {
        await createDir(childPath);
      }
      setCreating(null);
      setCreateName("");
      setExpanded(true);
      await loadChildren();
    } catch (e) {
      logger.error("Failed to create", e);
    }
  };

  const doRename = async () => {
    if (!isValidName(renameValue)) return;
    const parentDir = node.path.substring(0, node.path.lastIndexOf("/"));
    const newPath = parentDir ? parentDir + "/" + renameValue : renameValue;
    try {
      await renameFile(node.path, newPath);
      setRenaming(false);
      await loadChildren();
      onRefresh();
    } catch (e) {
      logger.error("Failed to rename", e);
    }
  };

  const doDelete = async () => {
    try {
      await deleteFile(node.path);
      closeCtxMenu();
      await loadChildren();
      onRefresh();
    } catch (e) {
      logger.error("Failed to delete", e);
    }
  };

  return (
    <div>
      <div
        onClick={node.type === "dir" ? handleToggle : handleFileClick}
        onContextMenu={handleContextMenu}
        className="group flex items-center gap-1 px-2 py-1 hover:bg-elevated/50 rounded cursor-pointer transition-colors text-[12.5px] font-mono"
        style={{ paddingLeft: `${8 + depth * 14}px` }}
      >
        {node.type === "dir" ? (
          <>
            {expanded ? <ChevronDown className="w-2.5 h-2.5 text-muted shrink-0" /> : <ChevronRight className="w-2.5 h-2.5 text-muted shrink-0" />}
            <Folder className="w-3 h-3 text-amber-500 shrink-0" />
          </>
        ) : (
          <>
            <span className="w-5" />
            <FileIcon className="w-3 h-3 text-cyan-600 shrink-0" />
          </>
        )}
        {renaming ? (
          <input
            ref={inputRef}
            value={renameValue}
            onChange={(e) => setRenameValue(e.target.value)}
            onKeyDown={(e) => { if (e.key === "Enter") doRename(); if (e.key === "Escape") setRenaming(false); }}
            onBlur={() => setRenaming(false)}
            className="flex-1 bg-panel border border-cyan-800/60 rounded px-1 py-0 text-[12.5px] font-mono text-primary outline-none"
            onClick={(e) => e.stopPropagation()}
          />
        ) : (
          <span className="truncate text-secondary hover:text-heading transition-colors flex-1">
            {node.name}
            {loading && "..."}
          </span>
        )}
        {node.type === "dir" && !renaming && (
          <div className="hidden group-hover:flex items-center gap-0.5 ml-1">
            <button
              onClick={(e) => { e.stopPropagation(); setCreating("file"); setCreateName(""); setExpanded(true); }}
              className="p-0.5 text-muted hover:text-cyan-400 transition-colors"
              title="New File"
            >
              <Plus className="w-2.5 h-2.5" />
            </button>
            <button
              onClick={(e) => { e.stopPropagation(); setCreating("dir"); setCreateName(""); setExpanded(true); }}
              className="p-0.5 text-muted hover:text-amber-400 transition-colors"
              title="New Folder"
            >
              <Folder className="w-2.5 h-2.5" />
            </button>
          </div>
        )}
      </div>

      {/* Inline create input */}
      {creating && (
        <div className="flex items-center gap-1 px-2 py-1" style={{ paddingLeft: `${8 + (depth + 1) * 14}px` }}>
          {creating === "dir" ? <Folder className="w-3 h-3 text-amber-500 shrink-0" /> : <FileIcon className="w-3 h-3 text-cyan-600 shrink-0" />}
          <input
            ref={inputRef}
            value={createName}
            onChange={(e) => setCreateName(e.target.value)}
            onKeyDown={(e) => { if (e.key === "Enter") doCreate(creating); if (e.key === "Escape") setCreating(null); }}
            placeholder={creating === "file" ? "filename.ext" : "folder-name"}
            className="flex-1 bg-panel border border-cyan-800/60 rounded px-1 py-0 text-[12.5px] font-mono text-primary outline-none"
          />
          <button onClick={() => doCreate(creating)} className="p-0.5 text-muted hover:text-green-400 transition-colors">
            <Check className="w-2.5 h-2.5" />
          </button>
          <button onClick={() => setCreating(null)} className="p-0.5 text-muted hover:text-red-400 transition-colors">
            <X className="w-2.5 h-2.5" />
          </button>
        </div>
      )}

      {/* Children */}
      {node.type === "dir" && expanded && childNodes.length > 0 && (
        <div>
          {childNodes.map((child, i) => (
            <TreeNodeItem key={child.path + "-" + i} node={child} depth={depth + 1} onSelectFile={onSelectFile} onRefresh={loadChildren} />
          ))}
        </div>
      )}

      {/* Context menu */}
      {ctxMenu && ctxMenu.node.path === node.path && (
        <>
          <div className="fixed inset-0 z-[200]" onClick={closeCtxMenu} />
          <div
            className="fixed z-[201] bg-elevated border border-panel rounded-lg shadow-xl py-1 w-36"
            style={{ left: ctxMenu.x, top: ctxMenu.y }}
          >
            {ctxMenu.node.type === "dir" && (
              <>
                <button
                  onClick={() => { closeCtxMenu(); setCreating("file"); setCreateName(""); setExpanded(true); }}
                  className="w-full text-left px-3 py-1 text-[12.5px] font-mono text-secondary hover:bg-panel transition-colors flex items-center gap-2"
                >
                  <Plus className="w-2.5 h-2.5" /> New File
                </button>
                <button
                  onClick={() => { closeCtxMenu(); setCreating("dir"); setCreateName(""); setExpanded(true); }}
                  className="w-full text-left px-3 py-1 text-[12.5px] font-mono text-secondary hover:bg-panel transition-colors flex items-center gap-2"
                >
                  <Plus className="w-2.5 h-2.5" /> New Folder
                </button>
                <div className="border-t border-panel my-1" />
              </>
            )}
            <button
              onClick={() => { closeCtxMenu(); setRenaming(true); setRenameValue(node.name); }}
              className="w-full text-left px-3 py-1 text-[12.5px] font-mono text-secondary hover:bg-panel transition-colors flex items-center gap-2"
            >
              <Pencil className="w-2.5 h-2.5" /> Rename
            </button>
            <button
              onClick={() => { closeCtxMenu(); doDelete(); }}
              className="w-full text-left px-3 py-1 text-[12.5px] font-mono text-red-400 hover:bg-panel transition-colors flex items-center gap-2"
            >
              <Trash2 className="w-2.5 h-2.5" /> Delete
            </button>
          </div>
        </>
      )}
    </div>
  );
}

export function FileTree({ onSelectFile, exclude }: Props) {
  const [root, setRoot] = useState<TreeNode[]>([]);
  const [refreshKey, setRefreshKey] = useState(0);

  const refresh = useCallback(() => setRefreshKey((k) => k + 1), []);

  useEffect(() => {
    fetchDir(".").then((nodes) => {
      if (exclude && exclude.length > 0) {
        setRoot(nodes.filter((n) => !exclude.includes(n.name)));
      } else {
        setRoot(nodes);
      }
    });
  }, [refreshKey, exclude]);

  return (
    <div className="text-[12.5px]">
      {root.map((node, i) => (
        <TreeNodeItem key={node.path + i} node={node} depth={0} onSelectFile={onSelectFile} onRefresh={refresh} />
      ))}
    </div>
  );
}
