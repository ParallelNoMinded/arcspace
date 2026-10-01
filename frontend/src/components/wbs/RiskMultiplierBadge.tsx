import { useState } from "react";
import { deriveRiskMultiplier } from "@/domain/wbs/calculations";
import type { Risk } from "@/domain/wbs/types";

const impactLabel: Record<string, string> = {
  critical: "Критический",
  high: "Высокий",
  medium: "Средний",
  low: "Низкий",
};

const impactColor: Record<string, string> = {
  critical: "text-red-500",
  high: "text-orange-500",
  medium: "text-yellow-600",
  low: "text-blue-500",
};

function badgeClass(m: number) {
  if (m >= 1.5) return "bg-red-50 text-red-600";
  if (m >= 1.25) return "bg-orange-50 text-orange-600";
  if (m >= 1.1) return "bg-amber-50 text-amber-700";
  return "bg-gray-100 text-gray-400";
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
        className={`px-1.5 py-0.5 rounded text-xs font-mono cursor-default ${badgeClass(multiplier)} ${className}`}
        onMouseEnter={() => setOpen(true)}
        onMouseLeave={() => setOpen(false)}
      >
        ×{multiplier.toFixed(2)}
      </span>

      {open && (
        <div className="absolute left-0 top-full mt-1 z-50 w-56 bg-gray-900 text-white text-xs rounded-lg shadow-xl p-2 space-y-1 pointer-events-none">
          {risks.map((r) => (
            <div key={r.id} className="flex items-start gap-2">
              <span className={`shrink-0 font-mono ${impactColor[r.impact] ?? "text-gray-400"}`}>
                ×{r.multiplier.toFixed(2)}
              </span>
              <div className="min-w-0">
                <p className="truncate text-gray-100">{r.title}</p>
                <p className={`text-xs ${impactColor[r.impact] ?? "text-gray-400"}`}>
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
