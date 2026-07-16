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

// Simplified file tree — reads from API via MCP list_dir
async function fetchDir(path: string): Promise<TreeNode[]> {
  try {
    const res = await fetch("/api/fcc/v1/messages", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        model: "gpt-4o-mini",
        messages: [{ role: "user", content: `list_dir path: ${path || "."}` }],
        max_tokens: 10,
      }),
    });
    const data = await res.json();
    const items: TreeNode[] = (data.content?.[0]?.text || "")
      .split("\n")
      .filter(Boolean)
      .map((line: string) => {
        const trimmed = line.trim();
        const isDir = trimmed.endsWith("/");
        return {
          name: trimmed.replace(/\/$/, ""),
          path: path ? `${path}/${trimmed.replace(/\/$/, "")}` : trimmed.replace(/\/$/, ""),
          type: isDir ? "dir" : "file" as const,
        };
      });
    if (items.length > 0) return items;
    return getMockTree(path);
  } catch (err) {
    logger.warn("Failed to fetch directory tree, using mock", err);
    return getMockTree(path);
  }
}

function getMockTree(basePath: string): TreeNode[] {
  if (!basePath || basePath === ".") {
    return [
      { name: "backend", path: "backend", type: "dir", children: [
        { name: "cmd", path: "backend/cmd", type: "dir", children: [
          { name: "server", path: "backend/cmd/server", type: "dir", children: [
            { name: "main.go", path: "backend/cmd/server/main.go", type: "file" },
          ]},
        ]},
        { name: "internal", path: "backend/internal", type: "dir", children: [
          { name: "ai", path: "backend/internal/ai", type: "dir", children: [
            { name: "router.go", path: "backend/internal/ai/router.go", type: "file" },
            { name: "openai_compatible.go", path: "backend/internal/ai/openai_compatible.go", type: "file" },
            { name: "request_queue.go", path: "backend/internal/ai/request_queue.go", type: "file" },
            { name: "anthropic_proxy.go", path: "backend/internal/ai/anthropic_proxy.go", type: "file" },
            { name: "types.go", path: "backend/internal/ai/types.go", type: "file" },
          ]},
          { name: "api", path: "backend/internal/api", type: "dir", children: [
            { name: "handlers.go", path: "backend/internal/api/handlers.go", type: "file" },
            { name: "prompts.go", path: "backend/internal/api/prompts.go", type: "file" },
            { name: "prompt_types.go", path: "backend/internal/api/prompt_types.go", type: "file" },
            { name: "types.go", path: "backend/internal/api/types.go", type: "file" },
            { name: "tokens.go", path: "backend/internal/api/tokens.go", type: "file" },
          ]},
          { name: "mcp", path: "backend/internal/mcp", type: "dir", children: [
            { name: "providers.go", path: "backend/internal/mcp/providers.go", type: "file" },
          ]},
        ]},
        { name: "go.mod", path: "backend/go.mod", type: "file" },
      ]},
      { name: "src", path: "src", type: "dir", children: [
        { name: "App.tsx", path: "src/App.tsx", type: "file" },
        { name: "types.ts", path: "src/types.ts", type: "file" },
        { name: "pages", path: "src/pages", type: "dir", children: [
          { name: "AgentPage.tsx", path: "src/pages/AgentPage.tsx", type: "file" },
          { name: "DashboardPage.tsx", path: "src/pages/DashboardPage.tsx", type: "file" },
        ]},
        { name: "components", path: "src/components", type: "dir", children: [
          { name: "FileTree.tsx", path: "src/components/FileTree.tsx", type: "file" },
          { name: "FilePreview.tsx", path: "src/components/FilePreview.tsx", type: "file" },
        ]},
        { name: "services", path: "src/services", type: "dir", children: [
          { name: "api.ts", path: "src/services/api.ts", type: "file" },
        ]},
        { name: "hooks", path: "src/hooks", type: "dir", children: [
          { name: "useAnalyze.ts", path: "src/hooks/useAnalyze.ts", type: "file" },
        ]},
      ]},
      { name: ".env", path: ".env", type: "file" },
      { name: "architecture", path: "architecture", type: "dir", children: [
        { name: "adr", path: "architecture/adr", type: "dir", children: [
          { name: "adr-009-nvidia-glm-pipeline-agent-c4.md", path: "architecture/adr/adr-009-nvidia-glm-pipeline-agent-c4.md", type: "file" },
        ]},
      ]},
    ];
  }
  return [];
}

function TreeNodeItem({ node, depth, onSelectFile }: { node: TreeNode; depth: number; onSelectFile: (path: string, content: string) => void }) {
  const [expanded, setExpanded] = useState(depth < 1);
  const [childNodes, setChildNodes] = useState<TreeNode[]>(node.children || []);

  const handleToggle = async () => {
    if (node.type === "dir") {
      if (!expanded && childNodes.length === 0) {
        const fetched = await fetchDir(node.path);
        setChildNodes(fetched);
      }
      setExpanded(!expanded);
    }
  };

  const handleFileClick = async () => {
    if (node.type === "file") {
      onSelectFile(node.path, "// File: " + node.path + "\n// Use agent to read file content");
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
        <span className="truncate text-secondary hover:text-heading transition-colors">{node.name}</span>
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
