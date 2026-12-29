import type { C4Tab } from "../types";
import { C4_TABS } from "../pages/DashboardPage";

// Ключи диаграмм в saved_projects.result.
export const DIAGRAM_RESULT_KEYS: Record<C4Tab, string> = {
  c1: "c1Context", c2: "c2Containers", c3: "_c3", deploy: "_deploy",
  sequence: "_sequence", er: "_er", api: "_api",
};

export const C4_TAB_LABELS = Object.fromEntries(C4_TABS.map((t) => [t.id, `${t.label} — ${t.description}`])) as Record<C4Tab, string>;

export const MODEL_TABS: C4Tab[] = ["c1", "c2", "c3", "deploy", "er", "api", "sequence"];