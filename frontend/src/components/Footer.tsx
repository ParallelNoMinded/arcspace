import { NormItem } from "../types";

interface FooterProps {
  recognizedNorms: NormItem[];
  analysisSummary: string;
}

export function Footer({
  recognizedNorms,
  analysisSummary,
}: FooterProps) {
  return (
    <footer className="h-8 border-t border-panel bg-panel/80 flex items-center justify-between px-6 z-10">
      <div className="flex items-center gap-5 text-[11.25px] font-mono text-muted">
        <div className="flex items-center gap-2">
          <span className="w-2 h-2 rounded-full bg-green-500 shadow-[0_0_8px_rgba(34,197,94,0.6)]"></span>
          <span className="uppercase tracking-wider">Engine: connected</span>
        </div>
        <span className="text-muted">|</span>
        <span className="uppercase">
          Norms Applied: {recognizedNorms.length} Active
        </span>
      </div>

      <div className="flex items-center gap-5 text-[11.875px] font-mono text-muted">
        <span className="truncate max-w-[200px] md:max-w-none text-secondary">
          {analysisSummary.slice(0, 100)}
        </span>
        <span className="text-cyan-500/60 uppercase">ArcSpace Pro</span>
      </div>
    </footer>
  );
}
