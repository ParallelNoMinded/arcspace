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
      <div className="flex items-center justify-between px-3 py-2 border-b border-panel bg-panel/80">
        <div className="flex items-center gap-2 min-w-0">
          <FileIcon className="w-3 h-3 text-cyan-500 shrink-0" />
          <span className="text-[12.5px] font-mono text-secondary truncate">{path}</span>
        </div>
        <button
          onClick={onClose}
          className="text-muted hover:text-danger transition-colors cursor-pointer shrink-0"
        >
          <X className="w-3.5 h-3.5" />
        </button>
      </div>
      <div className="flex-1 overflow-y-auto p-3 bg-page">
        <pre className="text-[12.5px] font-mono text-primary leading-relaxed whitespace-pre-wrap">
          <code className={`language-${lang}`}>{content}</code>
        </pre>
      </div>
    </div>
  );
}
