import { createContext, useContext } from "react";
import type { TaskScope } from "../../services/wbsFlatApi";

// Выбор строк дерева WBS для точечной перегенерации задач. Без провайдера (или в режиме
// «только просмотр») чекбоксов нет. Ключ: "epic:<id>" | "story:<id>" | "task:<id>".
export interface WBSSelection {
  selected: ReadonlySet<string>;
  toggle: (key: string) => void;
  clear: () => void;
}

export const WBSSelectionContext = createContext<WBSSelection | null>(null);

export const useWBSSelection = () => useContext(WBSSelectionContext);

export function scopeOf(selected: ReadonlySet<string>): TaskScope {
  const pick = (kind: string) => [...selected].filter((k) => k.startsWith(`${kind}:`)).map((k) => k.slice(kind.length + 1));
  return { epics: pick("epic"), stories: pick("story"), tasks: pick("task") };
}

/** Сколько историй и задач заменит перегенерация выбранного (зеркало TaskScope.storyIDs на сервере). */
export function scopeImpact(
  selected: ReadonlySet<string>,
  flat: { stories: { id: string; epicId: string }[]; tasks: { id: string; storyId: string; track?: string }[] },
  track: "full" | "ai",
): { stories: number; tasks: number } {
  const sc = scopeOf(selected);
  const ids = new Set<string>(sc.stories);
  for (const st of flat.stories) if (sc.epics?.includes(st.epicId)) ids.add(st.id);
  for (const t of flat.tasks) if (sc.tasks?.includes(t.id)) ids.add(t.storyId);
  const inTrack = (t: { track?: string }) => (t.track === "ai") === (track === "ai");
  return { stories: ids.size, tasks: flat.tasks.filter((t) => ids.has(t.storyId) && inTrack(t)).length };
}

export function SelectBox({ kind, id, name }: { kind: "epic" | "story" | "task"; id: string; name: string }) {
  const sel = useWBSSelection();
  if (!sel) return null;
  const key = `${kind}:${id}`;
  return (
    <input type="checkbox" aria-label={`Выбрать «${name}» для перегенерации`} checked={sel.selected.has(key)}
      onChange={() => sel.toggle(key)} onClick={(e) => e.stopPropagation()}
      className="h-3.5 w-3.5 shrink-0 cursor-pointer" title="Выбрать для точечной перегенерации задач" />
  );
}
