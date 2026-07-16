import {} from "lucide-react";

interface D2EditorProps {
  d2Code: string;
  onCodeChange: (code: string) => void;
}

export function D2Editor({
  d2Code,
  onCodeChange,
}: D2EditorProps) {
  return (
    <div className="h-[280px] md:h-full border-b border-panel/80 flex flex-col bg-panel/80">
      <div className="h-6 bg-panel px-3 flex items-center justify-between border-b border-panel">
        <span className="text-[9px] font-mono text-secondary">
          РЕЖИМ РЕФАКТОРИНГА КОДА D2 (Интерактивный)
        </span>
        <span className="text-[9px] text-muted font-mono">
          Анализирует теги technology: "ID"
        </span>
      </div>
      <div className="flex-1 flex relative font-mono text-xs">
        <div className="hidden sm:block w-10 bg-panel text-muted text-right pr-2.5 pt-4 select-none border-r border-panel leading-relaxed font-mono">
          {d2Code.split("\n").map((_, i) => (
            <div key={i}>{i + 1}</div>
          ))}
        </div>

        <textarea
          id="d2_code_editor"
          value={d2Code}
          onChange={(e) => onCodeChange(e.target.value)}
          className="flex-1 bg-panel/20 p-4 text-primary focus:outline-none focus:bg-panel/50 resize-none font-mono leading-relaxed overflow-y-auto"
          spellCheck={false}
        />
      </div>
    </div>
  );
}
