// Чистые расчёты экрана контроля: индекс доверия, матрица дрейфа,
// трассировка историй. Без React и сети — проверяются юнит-тестами.

import type { Change, Finding, FindingClass, Graph, GraphNode, Passport, Severity } from "./types";

export const MATRIX_ROWS = [
  "Платформа", "Среды", "Контуры", "Стек", "Контейнеры", "Хранилища", "Протоколы", "Сущности",
  "Операции API", "Сценарии", "Безопасность", "Наблюдаемость", "Пайплайны", "WBS", "Контекст", "DS-часть",
] as const;

export type MatrixColumn = "prd" | "source" | "controls" | "cross" | "business" | "wbs" | "code" | "ds" | "stability" | "baseline";

export const MATRIX_COLUMNS: { id: MatrixColumn; label: string; hint: string }[] = [
  { id: "prd", label: "Соответствие PRD", hint: "Схемы противоречат зафиксированным фактам PRD" },
  { id: "source", label: "Без источника", hint: "Элемент не опирается ни на PRD, ни на решение — кандидат в галлюцинации" },
  { id: "controls", label: "Обязательные меры", hint: "Меры безопасности, наблюдаемости и поставки, которые не заданы ни PRD, ни решением" },
  { id: "cross", label: "Схемы между собой", hint: "C2, C3, Deploy, Sequence, ER и API расходятся" },
  { id: "business", label: "Бизнес → дизайн", hint: "Истории без операций и элементов системы" },
  { id: "wbs", label: "Дизайн → WBS", hint: "Элементы системы без задач, задачи без элементов" },
  { id: "code", label: "Дизайн ↔ код", hint: "Контейнеры, связи и операции API, которые расходятся с моделью кода (repowise или другой экспортёр)" },
  { id: "ds", label: "DS-документы", hint: "ML Delivery Pipeline не проверен DS, устарел относительно PRD или содержит открытые вопросы" },
  { id: "stability", label: "Стабильность", hint: "Элементы, которые строит меньшинство прогонов генерации" },
  { id: "baseline", label: "К базе", hint: "Изменения после зафиксированной базы: без решения — ненормальные" },
];

const CLASS_COLUMN: Record<FindingClass, MatrixColumn> = {
  prd_violation: "prd",
  hallucination: "source",
  cross_view: "cross",
  integrity: "cross",
  business_design_gap: "business",
  design_wbs_gap: "wbs",
  control_gap: "controls",
  instability: "stability",
  implementation_drift: "code",
  ds_review: "ds",
};

export function columnOf(f: Finding): MatrixColumn {
  return CLASS_COLUMN[f.class] ?? "cross";
}

export interface MatrixCell { abnormal: number; normal: number; worst: Severity | null }

const SEV_RANK: Record<Severity, number> = { critical: 0, high: 1, medium: 2, low: 3 };

export function worse(a: Severity | null, b: Severity): Severity {
  return a === null || SEV_RANK[b] < SEV_RANK[a] ? b : a;
}

/** Матрица «измерение × проверка»: находки графа и дрейф к базе. */
export function driftMatrix(findings: Finding[], changes: Change[]): Record<string, Record<MatrixColumn, MatrixCell>> {
  const m: Record<string, Record<MatrixColumn, MatrixCell>> = {};
  const cell = (dim: string, col: MatrixColumn) => {
    m[dim] ??= Object.fromEntries(MATRIX_COLUMNS.map((c) => [c.id, { abnormal: 0, normal: 0, worst: null }])) as Record<MatrixColumn, MatrixCell>;
    return m[dim][col];
  };
  for (const f of findings) {
    const c = cell(f.dim, columnOf(f));
    c.abnormal++;
    c.worst = worse(c.worst, f.severity);
  }
  for (const ch of changes) {
    const c = cell(ch.dim, "baseline");
    if (ch.normal) c.normal++;
    else {
      c.abnormal++;
      c.worst = worse(c.worst, ch.op === "removed" ? "high" : "medium");
    }
  }
  return m;
}

/** Строки матрицы: фиксированный порядок, затем измерения, что встретились в данных. */
export function matrixRows(m: Record<string, unknown>): string[] {
  const extra = Object.keys(m).filter((d) => !(MATRIX_ROWS as readonly string[]).includes(d)).sort();
  return [...MATRIX_ROWS, ...extra];
}

const WEIGHT: Record<Severity, number> = { critical: 12, high: 7, medium: 3, low: 0.5 };

export interface Trust {
  score: number;
  /** Prod-пакет можно выпускать: нет критичных и высоких находок и открытых пробелов «к руководителю». */
  gateOpen: boolean;
  critical: number;
  abnormal: number;
  openGaps: number;
  escalatedGaps: number;
}

export function trustIndex(findings: Finding[], changes: Change[], passport: Passport | null): Trust {
  let penalty = 0;
  let critical = 0;
  let blocking = 0;
  for (const f of findings) {
    penalty += WEIGHT[f.severity] ?? 1;
    if (f.severity === "critical") critical++;
    if (f.severity === "critical" || f.severity === "high") blocking++;
  }
  const abnormalChanges = changes.filter((c) => !c.normal).length;
  penalty += abnormalChanges * 2;
  const open = passport?.gaps.filter((g) => g.status === "open") ?? [];
  const escalated = open.filter((g) => g.escalate).length;
  penalty += open.length * 3 + escalated * 2;
  if (!passport) penalty += 15; // без паспорта схемам не на что опереться
  return {
    score: Math.max(0, Math.min(100, Math.round(100 - penalty * 0.6))),
    gateOpen: blocking === 0 && escalated === 0 && !!passport,
    critical,
    abnormal: findings.length + abnormalChanges,
    openGaps: open.length,
    escalatedGaps: escalated,
  };
}

export interface TraceRow {
  story: GraphNode;
  operations: GraphNode[];
  elements: GraphNode[];
  tasks: number;
  hours: number;
  gap: boolean;
}

const SYSTEM_KINDS = new Set(["container", "component", "store", "table", "external", "pipeline", "security", "telemetry"]);

/** Трассировка: история → операции API → элементы системы (через задачи) → задачи и часы. */
export function traceRows(g: Graph): TraceRow[] {
  const byId = new Map(g.nodes.map((n) => [n.id, n]));
  const out = new Map<string, string[]>();
  const inc = new Map<string, string[]>();
  for (const e of g.edges) {
    (out.get(e.from) ?? out.set(e.from, []).get(e.from)!).push(`${e.kind}|${e.to}`);
    (inc.get(e.to) ?? inc.set(e.to, []).get(e.to)!).push(`${e.kind}|${e.from}`);
  }
  const rows: TraceRow[] = [];
  for (const story of g.nodes.filter((n) => n.kind === "story")) {
    const ops = (inc.get(story.id) ?? []).filter((x) => x.startsWith("implements|")).map((x) => byId.get(x.split("|")[1])!).filter(Boolean);
    const tasks = (out.get(story.id) ?? []).filter((x) => x.startsWith("contains|")).map((x) => byId.get(x.split("|")[1])!).filter((n) => n?.kind === "task");
    const elems = new Map<string, GraphNode>();
    let hours = 0;
    for (const t of tasks) {
      hours += Number(t.props?.hours ?? 0) || 0;
      for (const x of out.get(t.id) ?? []) {
        if (!x.startsWith("realizes|")) continue;
        const n = byId.get(x.split("|")[1]);
        if (n && SYSTEM_KINDS.has(n.kind)) elems.set(n.id, n);
      }
    }
    rows.push({
      story, operations: ops, elements: [...elems.values()], tasks: tasks.length,
      hours: Math.round(hours * 10) / 10,
      gap: ops.length === 0 || tasks.length === 0,
    });
  }
  return rows.sort((a, b) => Number(b.gap) - Number(a.gap) || a.story.id.localeCompare(b.story.id));
}

export const CLASS_LABEL: Record<FindingClass, string> = {
  prd_violation: "Нарушение PRD",
  hallucination: "Без источника",
  cross_view: "Схемы противоречат",
  integrity: "Целостность",
  business_design_gap: "Бизнес ↔ дизайн",
  design_wbs_gap: "Дизайн ↔ WBS",
  control_gap: "Мера не задана",
  instability: "Нестабильно",
  implementation_drift: "Дизайн ↔ код",
  ds_review: "DS-часть",
};

export const SEVERITY_LABEL: Record<Severity, string> = { critical: "критично", high: "высокий", medium: "средний", low: "низкий" };
