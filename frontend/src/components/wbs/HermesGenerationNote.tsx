import { useEffect, useState } from "react";
import { ChevronDown, ChevronRight, Sparkles } from "lucide-react";
import { getProject } from "../../services/api";
import { usageDetails, usageLabel, type HermesUsage } from "../../utils/hermesUsage";

// Откуда WBS (ADR-030): «Сгенерировано Hermes · модель · версия руководства по
// оценке (ADR-032) · когда» и заметки агента —
// допущения и вопросы к PRD, которые стоит закрыть до утверждения оценки в «Доле».

interface WBSGeneration {
  source?: string;
  model?: string;
  submittedAt?: string;
  notes?: string;
  guideVersion?: number;
  usage?: HermesUsage;
  consistency?: { score: number; verdict: string; wbsFindings?: { message: string; location?: string }[]; otherFindings?: number };
}

// Подсказка к скору консистентности: замечания к WBS при сдаче (ADR-033).
function consistencyTitle(c: NonNullable<WBSGeneration["consistency"]>): string {
  const lines = (c.wbsFindings ?? []).slice(0, 12).map((f) => `• ${f.message}${f.location ? ` — ${f.location}` : ""}`);
  const head = lines.length ? `Замечания к WBS при сдаче (${c.wbsFindings!.length}):` : "Замечаний к WBS при сдаче нет";
  const other = c.otherFindings ? `\nЗамечаний к схемам и спеке: ${c.otherFindings} — Мониторинг → Консистентность` : "";
  return [head, ...lines].join("\n") + other;
}

export function HermesGenerationNote({ projectId, refreshKey }: { projectId: string; refreshKey: number }) {
  const [gen, setGen] = useState<WBSGeneration | null>(null);
  const [open, setOpen] = useState(false);

  useEffect(() => {
    if (!projectId || projectId === "saving...") return;
    let alive = true;
    getProject(projectId)
      .then((p) => {
        const g = (p.result as { wbsGeneration?: WBSGeneration } | null)?.wbsGeneration;
        if (alive) setGen(g?.source === "hermes" ? g : null);
      })
      .catch(() => { if (alive) setGen(null); });
    return () => { alive = false; };
  }, [projectId, refreshKey]);

  if (!gen) return null;
  const when = gen.submittedAt ? new Date(gen.submittedAt) : null;
  const model = (gen.model ?? "").replace(/^[^/]+\//, "");
  const notes = gen.notes?.trim();

  return (
    <div className="mb-3 rounded-lg border border-[var(--border-color)] bg-[var(--bg-panel)] px-3 py-1.5 text-[12.5px]" data-testid="hermes-generation">
      <div className="flex items-center gap-2 flex-wrap text-secondary">
        <Sparkles className="h-3.5 w-3.5 shrink-0 text-[var(--accent)]" />
        <span>
          Сгенерировано Hermes{model && <> · <span className="font-mono">{model}</span></>}
          {gen.guideVersion ? <> · руководство v{gen.guideVersion}</> : null}
          {usageLabel(gen.usage) && <> · <span title={usageDetails(gen.usage)} data-testid="hermes-usage">{usageLabel(gen.usage)}</span></>}
          {gen.consistency && (
            <> · <span title={consistencyTitle(gen.consistency)} data-testid="hermes-consistency"
              className={gen.consistency.verdict === "pass" ? "text-success" : "text-warning"}>
              консистентность {gen.consistency.score}
            </span></>
          )}
          {when && !Number.isNaN(when.getTime()) && <> · {when.toLocaleString("ru-RU", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" })}</>}
        </span>
        {notes && (
          <button type="button" onClick={() => setOpen((v) => !v)} aria-expanded={open}
            className="ml-auto inline-flex items-center gap-1 text-[11.25px] font-mono uppercase tracking-wider text-muted hover:text-primary cursor-pointer">
            {open ? <ChevronDown className="h-3 w-3" /> : <ChevronRight className="h-3 w-3" />} Заметки агента
          </button>
        )}
      </div>
      {open && notes && <p className="mt-1.5 text-primary leading-relaxed whitespace-pre-line">{notes}</p>}
    </div>
  );
}
