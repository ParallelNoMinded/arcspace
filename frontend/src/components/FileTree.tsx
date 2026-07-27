import { useState, useEffect } from "react";
import { ChevronRight, ChevronDown, FileIcon, Folder } from "lucide-react";
import { logger } from "../utils/logger";

interface TreeNode {
  name: string;
  path: string;
  type: "file" | "dir";
  children?: TreeNode[];
}

interface Props {
  onSelectFile: (path: string, content: string) => void;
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
        items.push({
          name: trimmed.replace(/\/$/, ""),
          path: path ? `${path}/${trimmed.replace(/\/$/, "")}` : trimmed.replace(/\/$/, ""),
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

function TreeNodeItem({ node, depth, onSelectFile }: { node: TreeNode; depth: number; onSelectFile: (path: string, content: string) => void }) {
  const [expanded, setExpanded] = useState(depth < 1);
  const [childNodes, setChildNodes] = useState<TreeNode[]>(node.children || []);
  const [loading, setLoading] = useState(false);

  const handleToggle = async () => {
    if (node.type === "dir") {
      if (!expanded && childNodes.length === 0) {
        setLoading(true);
        const fetched = await fetchDir(node.path);
        setChildNodes(fetched);
        setLoading(false);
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

  return (
    <div>
      <div
        onClick={node.type === "dir" ? handleToggle : handleFileClick}
        className="flex items-center gap-1 px-2 py-1 hover:bg-elevated/50 rounded cursor-pointer transition-colors text-[10px] font-mono"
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
        <span className="truncate text-secondary hover:text-heading transition-colors">
          {node.name}
          {loading && "..."}
        </span>
      </div>
      {node.type === "dir" && expanded && childNodes.length > 0 && (
        <div>
          {childNodes.map((child, i) => (
            <TreeNodeItem key={child.path + "-" + i} node={child} depth={depth + 1} onSelectFile={onSelectFile} />
          ))}
        </div>
      )}
    </div>
  );
}

export function FileTree({ onSelectFile }: Props) {
  const [root, setRoot] = useState<TreeNode[]>([]);

  useEffect(() => {
    fetchDir(".").then(setRoot);
  }, []);

  return (
    <div className="text-[10px]">
      {root.map((node, i) => (
        <TreeNodeItem key={node.path + i} node={node} depth={0} onSelectFile={onSelectFile} />
      ))}
    </div>
  );
}
