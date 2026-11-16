// Действия по находке дрейфа: починить схему адресной перегенерацией,
// оформить решением архитектора (ADR в паспорте), перейти к плану работ.

import { useState } from "react";
import { Loader2, Stamp, Wrench, ListChecks } from "lucide-react";
import type { DecisionDraft, Finding } from "./types";

/** Схемы, которые умеет перегенерировать экран схем. */
export type FixTab = "c1" | "c2" | "c3" | "deploy" | "sequence" | "er" | "api";

const TAB_BY_DIM: Record<string, FixTab> = {
  "Платформа": "deploy", "Среды": "deploy", "Контуры": "deploy",
  "Контейнеры": "c2", "Хранилища": "c2", "Протоколы": "c2", "Связи": "c2", "Стек": "c2",
  "Компоненты": "c3", "Сущности": "er", "Операции API": "api", "Сценарии": "sequence", "Контекст": "c1",
};

const TABS: FixTab[] = ["c1", "c2", "c3", "deploy", "sequence", "er", "api"];

/** Схема, где чинится находка; null — чинится решением или планом работ. */
export function fixTabOf(f: Pick<Finding, "tab" | "dim" | "class">): FixTab | null {
  if (f.class === "control_gap" || f.class === "design_wbs_gap" || f.class === "ds_review") return null;
  if (f.tab && (TABS as string[]).includes(f.tab)) return f.tab as FixTab;
  return TAB_BY_DIM[f.dim] ?? null;
}

/** Фидбек для перегенерации: только эта находка, остальное не трогать. */
export function fixFeedback(message: string): string {
  return `Исправь расхождение, найденное контролем архитектуры: ${message}. Остальные элементы схемы не меняй.`;
}

interface Props {
  /** Черновик решения: название и измерение заполнены по находке. */
  draft: DecisionDraft;
  fixTab?: FixTab | null;
  fixMessage?: string;
  toPlan?: boolean;
  busy: boolean;
  onFix?: (tab: FixTab, feedback: string) => void;
  onDecide: (d: DecisionDraft) => Promise<void>;
  onPlan?: () => void;
}

export function FindingActions({ draft, fixTab, fixMessage, toPlan, busy, onFix, onDecide, onPlan }: Props) {
  const [open, setOpen] = useState(false);
  const [title, setTitle] = useState(draft.title);
  const [choice, setChoice] = useState(draft.choice);
  const [rationale, setRationale] = useState("");
  const [saving, setSaving] = useState(false);

  const save = async () => {
    setSaving(true);
    try {
      await onDecide({ ...draft, title, choice, rationale });
      setOpen(false);
    } finally {
      setSaving(false);
    }
  };

  const btn = "inline-flex items-center gap-1 h-6 px-2 rounded border border-[var(--border-color)] text-[11.5px] text-secondary hover:text-primary cursor-pointer disabled:opacity-50";
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap gap-1.5">
        {fixTab && onFix && (
          <button type="button" disabled={busy} className={btn} title={`Перегенерировать ${fixTab.toUpperCase()} с этой находкой в фидбеке`}
            onClick={() => onFix(fixTab, fixFeedback(fixMessage ?? draft.title))}>
            <Wrench className="w-3 h-3" />Починить в {fixTab.toUpperCase()}
          </button>
        )}
        <button type="button" disabled={busy} className={btn} aria-expanded={open} onClick={() => setOpen((v) => !v)}
          title="Записать решение в паспорт: станет ограничением для генерации, находка перестанет считаться ненормальной">
          <Stamp className="w-3 h-3" />Оформить решением
        </button>
        {toPlan && onPlan && (
          <button type="button" disabled={busy} className={btn} onClick={onPlan}><ListChecks className="w-3 h-3" />В план работ</button>
        )}
      </div>
      {open && (
        <div className="grid gap-2 rounded-md border border-[var(--border-color)] p-2.5 text-[12px] max-w-2xl">
          <label className="grid gap-1"><span className="text-muted">Что решается</span>
            <input value={title} onChange={(e) => setTitle(e.target.value)} className="h-7 px-2 rounded border border-[var(--border-color)] bg-transparent text-primary" />
          </label>
          <label className="grid gap-1"><span className="text-muted">Решение</span>
            <input value={choice} onChange={(e) => setChoice(e.target.value)} placeholder="Например: принять API Gateway; WAF провайдера на ingress; убрать кэш"
              className="h-7 px-2 rounded border border-[var(--border-color)] bg-transparent text-primary" />
          </label>
          <label className="grid gap-1"><span className="text-muted">Обоснование (необязательно)</span>
            <input value={rationale} onChange={(e) => setRationale(e.target.value)} className="h-7 px-2 rounded border border-[var(--border-color)] bg-transparent text-primary" />
          </label>
          <div className="flex gap-2">
            <button type="button" disabled={saving || !title.trim() || !choice.trim()} onClick={save}
              className="inline-flex items-center gap-1 h-7 px-3 rounded-md bg-[var(--accent)] text-[var(--accent-contrast)] cursor-pointer disabled:opacity-50">
              {saving && <Loader2 className="w-3 h-3 animate-spin" />}Записать в паспорт
            </button>
            <button type="button" onClick={() => setOpen(false)} className="h-7 px-3 rounded-md text-secondary cursor-pointer">Отмена</button>
          </div>
        </div>
      )}
    </div>
  );
}
