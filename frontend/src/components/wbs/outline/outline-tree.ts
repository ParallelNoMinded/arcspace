/**
 * Pure tree-операции для Outline-вьюхи WBS.
 *
 * Иерархия: phase → epic → story → task. Каждый узел хранит свой тип и id,
 * а также type-specific поля (одни и те же для удобства плоского рендера —
 * unused поля просто остаются undefined).
 *
 * Файл намеренно не импортирует React и не делает HTTP-вызовов: он годится
 * к unit-тестированию изолированно. Все mutation-операции возвращают новый
 * объект (immutable updates).
 */

import type { WBSPhase, WBSEpic, WBSStory, WBSTask } from "@/domain/wbs/types";

export type OutlineNodeType = "phase" | "epic" | "story" | "task";

export interface OutlineNode {
  id: string;
  type: OutlineNodeType;
  parentId: string | null;
  name: string;
  description?: string | null;
  // phase
  startDate?: string | null;
  endDate?: string | null;
  // epic
  businessValue?: string | null;
  assumptions?: string | null;
  // story / task
  acceptanceCriteria?: string | null;
  constraints?: string | null;
  // story
  complexityLabel?: string | null;
  // task
  roleId?: string | null;
  roleName?: string | null;
  estimatedHours?: number | null;
  dailyHours?: number | null;
  customRate?: number | null;
  // metadata
  riskCount?: number;
  orderIndex: number;
  children: OutlineNode[];
}

/** Для рендера — плоский список с глубиной. */
export interface FlatRow {
  node: OutlineNode;
  depth: number;
  /** Visible-индекс среди раскрытых строк (для arrow-навигации). */
  index: number;
}

const TYPE_DEPTH: Record<OutlineNodeType, number> = {
  phase: 0,
  epic: 1,
  story: 2,
  task: 3,
};

const TYPE_BY_DEPTH: OutlineNodeType[] = ["phase", "epic", "story", "task"];

export function depthOf(type: OutlineNodeType): number {
  return TYPE_DEPTH[type];
}

export function typeAtDepth(depth: number): OutlineNodeType | null {
  return TYPE_BY_DEPTH[depth] ?? null;
}

export function childTypeOf(type: OutlineNodeType): OutlineNodeType | null {
  return typeAtDepth(depthOf(type) + 1);
}

export function parentTypeOf(type: OutlineNodeType): OutlineNodeType | null {
  return typeAtDepth(depthOf(type) - 1);
}

/** Из ответа `/api/projects/[id]/wbs` строит плоское дерево OutlineNode'ов. */
export function buildOutline(phases: WBSPhase[]): OutlineNode[] {
  return [...phases]
    .sort((a, b) => a.orderIndex - b.orderIndex)
    .map((p) => phaseToNode(p));
}

function phaseToNode(p: WBSPhase): OutlineNode {
  return {
    id: p.id,
    type: "phase",
    parentId: null,
    name: p.name,
    description: p.description ?? null,
    startDate: p.startDate ? toISODate(p.startDate) : null,
    endDate: p.endDate ? toISODate(p.endDate) : null,
    riskCount: p.risks?.length ?? 0,
    orderIndex: p.orderIndex,
    children: [...(p.epics ?? [])]
      .sort((a, b) => a.orderIndex - b.orderIndex)
      .map((e) => epicToNode(e, p.id)),
  };
}

function epicToNode(e: WBSEpic, parentId: string): OutlineNode {
  return {
    id: e.id,
    type: "epic",
    parentId,
    name: e.name,
    description: e.description ?? null,
    businessValue: e.businessValue ?? null,
    assumptions: e.assumptions ?? null,
    riskCount: e.risks?.length ?? 0,
    orderIndex: e.orderIndex,
    children: [...(e.stories ?? [])]
      .sort((a, b) => a.orderIndex - b.orderIndex)
      .map((s) => storyToNode(s, e.id)),
  };
}

function storyToNode(s: WBSStory, parentId: string): OutlineNode {
  return {
    id: s.id,
    type: "story",
    parentId,
    name: s.name,
    description: s.description ?? null,
    acceptanceCriteria: s.acceptanceCriteria ?? null,
    constraints: s.constraints ?? null,
    complexityLabel: s.complexityLabel ?? null,
    riskCount: s.risks?.length ?? 0,
    orderIndex: s.orderIndex,
    children: [...(s.tasks ?? [])]
      .sort((a, b) => a.orderIndex - b.orderIndex)
      .map((t) => taskToNode(t, s.id)),
  };
}

function taskToNode(t: WBSTask, parentId: string): OutlineNode {
  return {
    id: t.id,
    type: "task",
    parentId,
    name: t.name,
    description: t.description ?? null,
    acceptanceCriteria: t.acceptanceCriteria ?? null,
    constraints: t.constraints ?? null,
    roleId: (t as unknown as { roleId?: string }).roleId ?? t.role?.id ?? null,
    roleName: t.role?.labelRu ?? t.role?.name ?? null,
    estimatedHours: t.estimatedHours ?? null,
    dailyHours: t.dailyHours ?? null,
    customRate: t.customRate ?? null,
    riskCount: t.risks?.length ?? 0,
    orderIndex: t.orderIndex,
    children: [],
  };
}

function toISODate(v: Date | string): string {
  const d = typeof v === "string" ? new Date(v) : v;
  return d.toISOString().slice(0, 10);
}

/**
 * Разворачивает дерево в плоский список для рендера, учитывая раскрытые узлы.
 * Узлы, parent которых свернут, пропускаются.
 */
export function flattenForRender(roots: OutlineNode[], expanded: Set<string>): FlatRow[] {
  const out: FlatRow[] = [];
  const walk = (nodes: OutlineNode[], depth: number) => {
    for (const n of nodes) {
      out.push({ node: n, depth, index: out.length });
      if (n.children.length > 0 && expanded.has(n.id)) {
        walk(n.children, depth + 1);
      }
    }
  };
  walk(roots, 0);
  return out;
}

/** Найти узел по id (рекурсивно). */
export function findNode(roots: OutlineNode[], id: string): OutlineNode | null {
  for (const n of roots) {
    if (n.id === id) return n;
    const found = findNode(n.children, id);
    if (found) return found;
  }
  return null;
}

/** Вернуть путь от корня до узла (включительно). */
export function pathTo(roots: OutlineNode[], id: string): OutlineNode[] | null {
  for (const n of roots) {
    if (n.id === id) return [n];
    const sub = pathTo(n.children, id);
    if (sub) return [n, ...sub];
  }
  return null;
}

/** Все ID узлов в поддереве (включая сам). Для bulk-collapse. */
export function collectIds(node: OutlineNode): string[] {
  const ids = [node.id];
  for (const c of node.children) ids.push(...collectIds(c));
  return ids;
}

/** Все ID всех узлов с детьми — для expand-all. */
export function allExpandableIds(roots: OutlineNode[]): string[] {
  const ids: string[] = [];
  const walk = (nodes: OutlineNode[]) => {
    for (const n of nodes) {
      if (n.children.length > 0) {
        ids.push(n.id);
        walk(n.children);
      }
    }
  };
  walk(roots);
  return ids;
}
