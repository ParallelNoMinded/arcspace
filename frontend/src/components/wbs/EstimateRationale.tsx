import { Minus, Plus, Sparkles } from "lucide-react";
import { formatHours } from "@/domain/wbs/estimate";
import type { TaskEstimateDetails } from "@/domain/wbs/types";

// Подробное обоснование оценки задачи (ADR-027): декомпозиция полной оценки,
// факторы относительно норматива, границы работ, AI-часть и уверенность.
// Используется во всплывающем окне WBS и во вкладке «Риски».

const cn = (...parts: (string | false | null | undefined)[]) => parts.filter(Boolean).join(" ");

const CONFIDENCE: Record<NonNullable<TaskEstimateDetails["confidence"]>, { label: string; badge: string; hint: string }> = {
  high: { label: "уверенность: высокая", badge: "badge-success", hint: "Требований достаточно, аналоги известны" },
  medium: { label: "уверенность: средняя", badge: "badge-info", hint: "Есть неизвестные, оценка может сдвинуться" },
  low: { label: "уверенность: низкая", badge: "badge-warning", hint: "Требований не хватает — см. границы работ" },
};

export function ConfidenceBadge({ confidence }: { confidence?: TaskEstimateDetails["confidence"] | null }) {
  if (!confidence || !CONFIDENCE[confidence]) return null;
  const c = CONFIDENCE[confidence];
  return (
    <span className={cn("badge leading-none whitespace-nowrap", c.badge)} title={c.hint}>
      {c.label}
    </span>
  );
}

const sectionLabel = "text-[10px] font-mono uppercase tracking-wider text-muted mb-1";

/** Есть ли что показать помимо краткого вывода. */
export function hasRationaleDetails(d?: TaskEstimateDetails | null): d is TaskEstimateDetails {
  return !!d && (
    (d.breakdown?.length ?? 0) > 0 || (d.drivers?.length ?? 0) > 0 || !!d.assumptions?.trim() || !!d.aiRationale?.trim()
  );
}

function driverSign(s: string): { sign: "+" | "−" | null; text: string } {
  const t = s.trim();
  if (/^\+/.test(t)) return { sign: "+", text: t.replace(/^\+\s*/, "") };
  if (/^[−–-]/.test(t)) return { sign: "−", text: t.replace(/^[−–-]\s*/, "") };
  return { sign: null, text: t };
}

/**
 * Подробности обоснования. totalHours — полная оценка задачи (для долей и
 * проверки суммы); compact — плотная вёрстка для карточек вкладки «Риски».
 */
export function RationaleDetails({
  details,
  totalHours,
  compact = false,
}: {
  details: TaskEstimateDetails;
  totalHours?: number | null;
  compact?: boolean;
}) {
  const items = (details.breakdown ?? []).filter((it) => it.work?.trim() && it.hours > 0);
  const sum = items.reduce((acc, it) => acc + it.hours, 0);
  const max = items.reduce((m, it) => Math.max(m, it.hours), 0);
  const drivers = (details.drivers ?? []).map(driverSign).filter((d) => d.text);
  const text = compact ? "text-[12px]" : "text-[12.5px]";

  return (
    <div className={compact ? "space-y-2" : "space-y-2.5"}>
      {items.length > 0 && (
        <div>
          <p className={sectionLabel}>Из чего складываются часы</p>
          <ul className="space-y-1" aria-label="Декомпозиция оценки">
            {items.map((it, i) => (
              <li key={i} className={cn("grid grid-cols-[1fr_auto] items-center gap-x-2", text)}>
                <span className="text-primary leading-snug">{it.work}</span>
                <span className="font-mono text-heading tabular-nums">{formatHours(it.hours)} ч</span>
                <span className="col-span-2 h-1 rounded-full bg-[var(--border-subtle)] overflow-hidden" aria-hidden>
                  <span
                    className="block h-full rounded-full bg-[color-mix(in_srgb,var(--accent)_70%,transparent)]"
                    style={{ width: `${max > 0 ? Math.max(6, (it.hours / max) * 100) : 0}%` }}
                  />
                </span>
              </li>
            ))}
          </ul>
          <p className="mt-1 text-[10.5px] font-mono text-muted flex justify-between gap-2">
            <span>
              {details.breakdownAdjusted ? "разбивка приведена к оценке по нормативу" : "сумма работ"}
            </span>
            <span className="tabular-nums">
              {formatHours(sum)} ч{typeof totalHours === "number" && Math.abs(sum - totalHours) >= 0.05 && ` из ${formatHours(totalHours)} ч`}
            </span>
          </p>
        </div>
      )}

      {drivers.length > 0 && (
        <div>
          <p className={sectionLabel}>Что влияет на объём</p>
          <ul className="space-y-0.5">
            {drivers.map((d, i) => (
              <li key={i} className={cn("flex gap-1.5 leading-snug", text)}>
                {d.sign === "+" ? (
                  <Plus className="h-3.5 w-3.5 shrink-0 mt-px text-warning" aria-label="увеличивает" />
                ) : d.sign === "−" ? (
                  <Minus className="h-3.5 w-3.5 shrink-0 mt-px text-success" aria-label="уменьшает" />
                ) : (
                  <span className="w-3.5 shrink-0 text-center text-muted">·</span>
                )}
                <span className="text-primary">{d.text}</span>
              </li>
            ))}
          </ul>
        </div>
      )}

      {details.assumptions?.trim() && (
        <div>
          <p className={sectionLabel}>Границы работ</p>
          <p className={cn("text-secondary leading-relaxed whitespace-pre-line", text)}>{details.assumptions.trim()}</p>
        </div>
      )}

      {details.aiRationale?.trim() && (
        <div>
          <p className={cn(sectionLabel, "flex items-center gap-1")}>
            <Sparkles className="h-3 w-3" /> Почему AI-разработка быстрее
          </p>
          <p className={cn("text-secondary leading-relaxed whitespace-pre-line", text)}>{details.aiRationale.trim()}</p>
        </div>
      )}
    </div>
  );
}
