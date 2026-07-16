import { X, FileIcon } from "lucide-react";

interface Props {
  path: string;
  content: string;
  onClose: () => void;
}

export function FilePreview({ path, content, onClose }: Props) {
  const ext = path.split(".").pop() || "";
  const lang = ext === "go" ? "go" : ext === "ts" || ext === "tsx" ? "typescript" : ext === "json" ? "json" : ext === "md" ? "markdown" : ext;

  return (
    <div className="flex flex-col h-full">
      <div className="flex items-center justify-between px-3 py-2 border-b border-slate-800 bg-slate-950/50">
        <div className="flex items-center gap-2 min-w-0">
          <FileIcon className="w-3 h-3 text-cyan-500 shrink-0" />
          <span className="text-[10px] font-mono text-slate-400 truncate">{path}</span>
        </div>
        <button
          onClick={onClose}
          className="text-slate-600 hover:text-red-400 transition-colors cursor-pointer shrink-0"
        >
          <X className="w-3.5 h-3.5" />
        </button>
      </div>
      <div className="flex-1 overflow-y-auto p-3">
        <pre className="text-[10px] font-mono text-secondary leading-relaxed whitespace-pre-wrap">
          <code className={`language-${lang}`}>{content}</code>
        </pre>
      </div>
    </div>
  );
}
