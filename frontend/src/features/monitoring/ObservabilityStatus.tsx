// Состояние компонентов наблюдаемости: что работает, почему нет, что из-за
// этого не видно и как починить. Без внешнего стека работают встроенные
// вкладки — это тоже показано.

import type { ReactNode } from "react";
import { CheckCircle2, CircleAlert, CircleSlash } from "lucide-react";
import type { ObservabilityComponent } from "../../types";

const STATE: Record<ObservabilityComponent["state"], { label: string; cls: string; icon: ReactNode }> = {
  ok: { label: "работает", cls: "text-success", icon: <CheckCircle2 className="w-4 h-4" /> },
  not_configured: { label: "не настроен", cls: "text-warning", icon: <CircleSlash className="w-4 h-4" /> },
  unreachable: { label: "не отвечает", cls: "text-danger", icon: <CircleAlert className="w-4 h-4" /> },
};

export function ObservabilityStatus({ components, only }: { components: ObservabilityComponent[]; only?: string[] }) {
  const shown = only ? components.filter((c) => only.includes(c.id)) : components;
  return (
    <ul className="rounded-lg border border-panel bg-card divide-y divide-[var(--border-subtle)]">
      {shown.map((c) => {
        const st = STATE[c.state];
        return (
          <li key={c.id} className="px-4 py-3 text-[12.5px] space-y-1">
            <div className="flex items-center gap-2">
              <span className={st.cls}>{st.icon}</span>
              <span className="font-semibold text-primary">{c.name}</span>
              <span className={`text-[11.5px] ${st.cls}`}>{st.label}</span>
            </div>
            <p className="text-secondary">{c.detail}</p>
            <p className="text-muted">{c.state === "ok" ? "Даёт: " : "Не работает: "}{c.affects}</p>
            {c.fix && <p className="text-muted">Как починить: <code className="font-mono text-[11.5px] text-primary">{c.fix}</code></p>}
          </li>
        );
      })}
    </ul>
  );
}

/** «Внешний стек: 1 из 4 работает» для шапки мониторинга. */
export function stackSummary(components: ObservabilityComponent[] | undefined): { text: string; ok: boolean } {
  const ext = (components ?? []).filter((c) => c.id !== "builtin");
  const up = ext.filter((c) => c.state === "ok").length;
  return { text: `внешний стек: ${up} из ${ext.length} работает`, ok: ext.length > 0 && up === ext.length };
}
