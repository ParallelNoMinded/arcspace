import { useState } from "react";
import { deriveRiskMultiplier } from "@/domain/wbs/calculations";
import type { Risk } from "@/domain/wbs/types";

const impactLabel: Record<string, string> = {
  critical: "Критический",
  high: "Высокий",
  medium: "Средний",
  low: "Низкий",
};

// Цвета — семантические токены ArcSpace (danger/warning/info), см. index.css.
const impactColor: Record<string, string> = {
  critical: "text-danger",
  high: "text-warning",
  medium: "text-warning",
  low: "text-info",
};

function badgeClass(m: number) {
  if (m >= 1.5) return "badge-danger";
  if (m >= 1.1) return "badge-warning";
  return "badge-neutral";
}

interface RiskMultiplierBadgeProps {
  risks: Risk[];
  /** extra classes for the badge span */
  className?: string;
}

export function RiskMultiplierBadge({ risks, className = "" }: RiskMultiplierBadgeProps) {
  const [open, setOpen] = useState(false);

  if (risks.length === 0) return null;

  const multiplier = deriveRiskMultiplier(risks.map((r) => r.multiplier));

  return (
    <div className="relative inline-flex">
      <span
        className={`badge font-mono leading-none cursor-default ${badgeClass(multiplier)} ${className}`}
        onMouseEnter={() => setOpen(true)}
        onMouseLeave={() => setOpen(false)}
      >
        ×{multiplier.toFixed(2)}
      </span>

      {open && (
        <div className="absolute left-0 top-full mt-1 z-50 w-60 bg-elevated border border-panel shadow-card text-[12.5px] font-normal rounded-lg p-2 space-y-1.5 pointer-events-none text-left">
          {risks.map((r) => (
            <div key={r.id} className="flex items-start gap-2">
              <span className={`shrink-0 font-mono ${impactColor[r.impact] ?? "text-muted"}`}>
                ×{r.multiplier.toFixed(2)}
              </span>
              <div className="min-w-0">
                <p className="truncate text-primary">{r.title}</p>
                <p className={`text-[11.25px] font-mono uppercase tracking-wider ${impactColor[r.impact] ?? "text-muted"}`}>
                  {impactLabel[r.impact] ?? r.impact}
                </p>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
