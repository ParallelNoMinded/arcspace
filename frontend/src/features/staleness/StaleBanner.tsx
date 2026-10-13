import { useState } from "react";
import { AlertTriangle, Loader2, RefreshCw } from "lucide-react";
import type { C4Tab } from "../../types";
import { refreshPlan, staleReason, type Staleness } from "./staleness";

const TAB_LABEL: Partial<Record<C4Tab, string>> = { c1: "C1", c2: "C2", c3: "C3", deploy: "Deploy", er: "ER", api: "API", sequence: "Sequence" };

/** Плашка «устарели схемы» с обновлением по порядку зависимостей. */
export function StaleBanner({ stale, onRegenerate, onDone }: {
  stale: Staleness;
  onRegenerate: (tab: C4Tab, feedback?: string) => Promise<void> | void;
  onDone?: () => void;
}) {
  const [busy, setBusy] = useState(false);
  const tabs = (Object.keys(stale) as C4Tab[]).filter((t) => stale[t]?.length);
  if (tabs.length === 0) return null;
  const run = async () => {
    setBusy(true);
    try {
      for (const step of refreshPlan(stale)) await onRegenerate(step.tab, step.feedback);
    } finally {
      setBusy(false);
      onDone?.();
    }
  };
  return (
    <div role="status" className="flex flex-wrap items-center gap-2 text-[12.5px] font-mono text-warning">
      <AlertTriangle className="w-3.5 h-3.5" aria-hidden />
      <span>
        Устарели: {tabs.map((t) => `${TAB_LABEL[t] ?? t} (${staleReason(stale[t])})`).join("; ")}
      </span>
      <button type="button" disabled={busy} onClick={run}
        className="inline-flex items-center gap-1 h-6 px-2 rounded border border-[var(--border-color)] text-secondary hover:text-primary cursor-pointer disabled:opacity-50">
        {busy ? <Loader2 className="w-3 h-3 animate-spin" /> : <RefreshCw className="w-3 h-3" />}Обновить устаревшие
      </button>
    </div>
  );
}
