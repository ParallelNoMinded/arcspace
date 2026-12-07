/**
 * Клиентское хранилище WBS проекта.
 *
 * Компоненты WBS перенесены из project-estimator (Доля), где каждая операция —
 * отдельный REST-вызов (/api/phases, /api/tasks/reorder, /api/risks, ...).
 * В arcspace WBS хранится одним JSON в saved_projects.result и пишется целиком
 * через PUT /api/projects/{id}/wbs-flat. Этот модуль воспроизводит семантику
 * эндпоинтов Доли (вставка со сдвигом соседей, каскадное удаление, reorder с
 * переносом между родителями, «Копия — …», риски узлов) поверх плоских данных
 * и автоматически сохраняет их — последовательно, схлопывая частые правки.
 */

import type { WBSFlatData, WBSPhase as FlatPhase, WBSEpic as FlatEpic, WBSStory as FlatStory, WBSTask as FlatTask, WBSRisk as FlatRisk } from "../../types";
import * as wbsFlatApi from "../../services/wbsFlatApi";
import { DEFAULT_ROLES, ROLE_MAP } from "../../domain/roles";
import { calculateProjectSummary } from "@/domain/wbs/calculations";
import type { Role, Risk, WBSTree, WBSPhase, WBSEpic, WBSStory, WBSTask, ComplexityLabel } from "@/domain/wbs/types";
import type { EstimateMode } from "@/domain/wbs/estimate";
import { isAiTask, tasksForMode, type TaskTrack } from "@/domain/wbs/tracks";

export type NodeType = "phase" | "epic" | "story" | "task";

type Flat = Required<WBSFlatData>;

/** Ставка задачи без роли — как в прежнем расчёте arcspace. */
const UNASSIGNED_RATE = 3000;

export const ROLES: Role[] = DEFAULT_ROLES.map((r) => ({
  id: r.id,
  name: r.name,
  labelRu: r.labelRu,
  defaultRate: r.defaultRate,
  unit: "hour",
  isActive: true,
}));

const ROLE_BY_ID = new Map(ROLES.map((r) => [r.id, r]));

export function resolveRole(t: Pick<FlatTask, "roleId" | "roleName">): Role {
  const byId = t.roleId ? ROLE_BY_ID.get(t.roleId) : undefined;
  if (byId) return byId;
  const byName = t.roleName ? ROLE_MAP.get(t.roleName) : undefined;
  if (byName) return ROLE_BY_ID.get(byName.id)!;
  return {
    id: t.roleId || "",
    name: t.roleName || "Без роли",
    labelRu: t.roleName || "Без роли",
    defaultRate: UNASSIGNED_RATE,
    unit: "hour",
    isActive: false,
  };
}

// ─── State ────────────────────────────────────────────────────────────────────

export type SaveStatus = "idle" | "saving" | "saved" | "error";

interface Entry {
  data: Flat | null;
  loading: Promise<Flat> | null;
  dirty: boolean;
  saving: Promise<void> | null;
  status: SaveStatus;
  error: string | null;
  /**
   * Счётчик подмен данных извне (загрузка с сервера, replace после генерации
   * задач). Локальные правки (mutate) его не меняют. Виды WBS, держащие свою
   * копию дерева (Outline, Таблица), перечитывают данные при его смене.
   */
  revision: number;
  listeners: Set<() => void>;
}

const entries = new Map<string, Entry>();

function entry(projectId: string): Entry {
  let e = entries.get(projectId);
  if (!e) {
    e = { data: null, loading: null, dirty: false, saving: null, status: "idle", error: null, revision: 0, listeners: new Set() };
    entries.set(projectId, e);
  }
  return e;
}

function normalize(d: WBSFlatData): Flat {
  return {
    phases: d.phases ?? [],
    epics: d.epics ?? [],
    stories: d.stories ?? [],
    tasks: d.tasks ?? [],
    risks: d.risks ?? [],
  };
}

function notify(e: Entry) {
  for (const fn of e.listeners) fn();
}

/** Загрузить WBS с сервера (force — игнорировать кэш). */
export async function load(projectId: string, force = false): Promise<Flat> {
  const e = entry(projectId);
  if (e.data && !force) return e.data;
  if (e.saving) await e.saving.catch(() => {});
  if (!e.loading) {
    e.loading = wbsFlatApi.getWBSFlat(projectId)
      .then((d) => {
        e.data = normalize(d);
        e.revision += 1;
        notify(e);
        return e.data;
      })
      .finally(() => { e.loading = null; });
  }
  return e.loading;
}

/** Текущие плоские данные (для экспорта/пуша). */
export function getFlat(projectId: string): Flat {
  return entry(projectId).data ?? normalize({ phases: [], epics: [], stories: [], tasks: [] });
}

/** Заменить данные целиком без сохранения (сервер уже сохранил — например, генерация задач). */
export function replace(projectId: string, d: WBSFlatData) {
  const e = entry(projectId);
  e.data = normalize(d);
  e.revision += 1;
  notify(e);
}

/** Ревизия данных проекта: меняется при загрузке с сервера и replace, но не при правках. */
export function getRevision(projectId: string): number {
  return entry(projectId).revision;
}

export function getSaveState(projectId: string): { status: SaveStatus; error: string | null } {
  const e = entry(projectId);
  return { status: e.status, error: e.error };
}

let currentProjectId: string | null = null;

/** Проект, открытый в редакторе: id узлов ищутся сначала в нём (id вида TSK-0001 повторяются между проектами). */
export function setCurrentProject(projectId: string | null) {
  currentProjectId = projectId;
}

/** Проект, в загруженных данных которого есть узел или риск с таким id (текущий — первым). */
export function findProjectByNodeId(id: string): string | null {
  const ordered = [...entries].sort(([a], [b]) => Number(b === currentProjectId) - Number(a === currentProjectId));
  for (const [pid, e] of ordered) {
    const d = e.data;
    if (!d) continue;
    if (pid === id) return pid;
    if (d.phases.some((x) => x.id === id) || d.epics.some((x) => x.id === id) ||
        d.stories.some((x) => x.id === id) || d.tasks.some((x) => x.id === id) ||
        d.risks.some((x) => x.id === id)) return pid;
  }
  return null;
}

export function subscribe(projectId: string, fn: () => void): () => void {
  const e = entry(projectId);
  e.listeners.add(fn);
  return () => { e.listeners.delete(fn); };
}

async function flush(projectId: string, e: Entry): Promise<void> {
  e.status = "saving";
  notify(e);
  try {
    while (e.dirty) {
      e.dirty = false;
      await wbsFlatApi.putWBSFlat(projectId, e.data!);
    }
    e.status = "saved";
    e.error = null;
  } catch (err) {
    // Локальные правки остаются; следующая правка повторит запись целиком.
    e.dirty = true;
    e.status = "error";
    e.error = err instanceof Error ? err.message : String(err);
    throw err;
  } finally {
    notify(e);
  }
}

/**
 * Применить изменение и поставить сохранение в очередь. Промис резолвится после
 * записи на сервер (ошибка записи — reject, как у fetch в Доле).
 */
async function mutate<T>(projectId: string, fn: (d: Flat) => T): Promise<T> {
  const e = entry(projectId);
  await load(projectId);
  // Берём актуальные данные ПОСЛЕ await: при параллельных правках каждая
  // получает результат предыдущей (иначе все клонировали бы один старый снимок
  // и выживала только последняя правка). Дальше всё синхронно до записи e.data.
  const d = e.data!;
  const next: Flat = {
    phases: d.phases.map((x) => ({ ...x })),
    epics: d.epics.map((x) => ({ ...x })),
    stories: d.stories.map((x) => ({ ...x })),
    tasks: d.tasks.map((x) => ({ ...x })),
    risks: d.risks.map((x) => ({ ...x })),
  };
  const result = fn(next);
  e.data = next;
  e.dirty = true;
  notify(e);
  if (!e.saving) {
    e.saving = flush(projectId, e).finally(() => { e.saving = null; });
  }
  await e.saving;
  return result;
}

// ─── Read: дерево как GET /api/projects/[id]/wbs в Доле ───────────────────────

function nn<T>(v: T | undefined | null): T | null {
  return v === undefined || v === "" ? null : v;
}

function byOrder<T extends { orderIndex: number }>(a: T, b: T) {
  return a.orderIndex - b.orderIndex;
}

function toRisk(r: FlatRisk): Risk {
  return {
    id: r.id,
    scopeLevel: r.scopeLevel,
    phaseId: nn(r.phaseId),
    epicId: nn(r.epicId),
    storyId: nn(r.storyId),
    taskId: nn(r.taskId),
    type: r.type,
    title: r.title,
    description: nn(r.description),
    probability: r.probability,
    impact: r.impact,
    multiplier: r.multiplier,
    mitigationPlan: nn(r.mitigationPlan),
    createdAt: r.createdAt ?? "",
    updatedAt: r.updatedAt ?? "",
  };
}

/**
 * Дерево WBS для показа. mode — режим оценки: в «AI» видны задачи AI-трека
 * (если он сгенерирован), иначе — задачи полной разработки (domain/wbs/tracks.ts).
 */
export function buildTree(projectId: string, projectName: string, d: Flat, mode: EstimateMode = "full"): WBSTree {
  const visibleTasks = tasksForMode(d.tasks, mode);
  const risksBy = (key: "phaseId" | "epicId" | "storyId" | "taskId", id: string) =>
    d.risks.filter((r) => r[key] === id).map(toRisk);
  const taskNames = new Map(d.tasks.map((t) => [t.id, t.name]));

  const toTask = (t: FlatTask): WBSTask => ({
    id: t.id,
    storyId: t.storyId,
    name: t.name,
    description: nn(t.description),
    acceptanceCriteria: nn(t.acceptanceCriteria),
    constraints: nn(t.constraints),
    roleId: resolveRole(t).id,
    estimatedHours: t.estimatedHours ?? 0,
    dailyHours: t.dailyHours ?? 8,
    customRate: t.customRate ?? null,
    riskMultiplier: t.riskMultiplier ?? 1,
    startDate: nn(t.startDate),
    endDate: nn(t.endDate),
    predecessorTaskId: nn(t.predecessorTaskId),
    predecessor: t.predecessorTaskId && taskNames.has(t.predecessorTaskId)
      ? { id: t.predecessorTaskId, name: taskNames.get(t.predecessorTaskId)! }
      : null,
    orderIndex: t.orderIndex,
    normId: nn(t.normId),
    normTitle: nn(t.normTitle),
    // У задачи AI-трека её часы и есть AI-оценка.
    aiHours: isAiTask(t) ? (t.aiHours ?? t.estimatedHours ?? null) : (t.aiHours ?? null),
    track: t.track ?? null,
    mlRef: nn(t.mlRef),
    mlBasis: t.mlBasis ?? null,
    normScale: t.normScale ?? null,
    estimateRationale: nn(t.estimateRationale),
    normRisk: t.normRisk ?? null,
    estimateDetails: t.estimateDetails ?? null,
    role: resolveRole(t),
    risks: risksBy("taskId", t.id),
  });

  const toStory = (s: FlatStory): WBSStory => ({
    id: s.id,
    epicId: s.epicId,
    name: s.name,
    description: nn(s.description),
    acceptanceCriteria: nn(s.acceptanceCriteria),
    constraints: nn(s.constraints),
    complexityLabel: (nn(s.complexityLabel) as ComplexityLabel | null),
    orderIndex: s.orderIndex,
    tasks: visibleTasks.filter((t) => t.storyId === s.id).sort(byOrder).map(toTask),
    risks: risksBy("storyId", s.id),
  });

  const toEpic = (e: FlatEpic): WBSEpic => ({
    id: e.id,
    phaseId: e.phaseId,
    name: e.name,
    description: nn(e.description),
    businessValue: nn(e.businessValue),
    assumptions: nn(e.assumptions),
    orderIndex: e.orderIndex,
    stories: d.stories.filter((s) => s.epicId === e.id).sort(byOrder).map(toStory),
    risks: risksBy("epicId", e.id),
  });

  const toPhase = (p: FlatPhase): WBSPhase => ({
    id: p.id,
    projectId,
    name: p.name,
    description: nn(p.description),
    startDate: nn(p.startDate),
    endDate: nn(p.endDate),
    orderIndex: p.orderIndex,
    epics: d.epics.filter((e) => e.phaseId === p.id).sort(byOrder).map(toEpic),
    risks: risksBy("phaseId", p.id),
  });

  const project = {
    id: projectId,
    name: projectName,
    currency: "RUB",
    phases: [...d.phases].sort(byOrder).map(toPhase),
    risks: d.risks.filter((r) => r.scopeLevel === "project").map(toRisk),
  };
  return { project, summary: calculateProjectSummary(project) };
}

export async function getTree(projectId: string, projectName: string, force = false, mode: EstimateMode = "full"): Promise<WBSTree> {
  return buildTree(projectId, projectName, await load(projectId, force), mode);
}

// Трек, в который попадают новые задачи (по режиму, открытому в редакторе WBS).
const createTracks = new Map<string, TaskTrack>();

export function setCreateTrack(projectId: string, track: TaskTrack) {
  createTracks.set(projectId, track);
}

export function getCreateTrack(projectId: string): TaskTrack {
  return createTracks.get(projectId) ?? "full";
}

/** У задачи AI-трека estimatedHours и aiHours — одно и то же число. */
function syncTrackHours(t: FlatTask, patch: Record<string, unknown>) {
  if (!isAiTask(t)) return;
  if ("estimatedHours" in patch && typeof t.estimatedHours === "number") t.aiHours = t.estimatedHours;
  else if ("aiHours" in patch && typeof t.aiHours === "number") t.estimatedHours = t.aiHours;
}

// ─── Write: create / update / delete / reorder / clone ───────────────────────

const PARENT_KEY = { phase: null, epic: "phaseId", story: "epicId", task: "storyId" } as const;

function listOf(d: Flat, type: NodeType): Array<FlatPhase | FlatEpic | FlatStory | FlatTask> {
  return type === "phase" ? d.phases : type === "epic" ? d.epics : type === "story" ? d.stories : d.tasks;
}

function siblings(d: Flat, type: NodeType, parentId: string | null) {
  const key = PARENT_KEY[type];
  return listOf(d, type).filter((x) => key === null || (x as unknown as Record<string, string>)[key] === parentId);
}

/** resolveAndShiftOrderIndex из Доли: без orderIndex — в конец, с ним — сдвиг соседей. */
function resolveOrderIndex(d: Flat, type: NodeType, parentId: string | null, requested?: number): number {
  const sibs = siblings(d, type, parentId);
  if (requested === undefined) {
    return sibs.reduce((m, x) => Math.max(m, x.orderIndex), -1) + 1;
  }
  for (const s of sibs) if (s.orderIndex >= requested) s.orderIndex += 1;
  return requested;
}

/** Применить patch в стиле Доли: null/"" — очистить поле. */
function applyPatch<T extends object>(target: T, patch: Record<string, unknown>) {
  const t = target as Record<string, unknown>;
  for (const [k, v] of Object.entries(patch)) {
    if (v === null || v === undefined || v === "") delete t[k];
    else t[k] = v;
  }
}

/** Поля задачи из Доли → плоская задача arcspace (roleId + roleName для экспорта/пуша). */
function taskPatch(patch: Record<string, unknown>): Record<string, unknown> {
  const out = { ...patch };
  if ("roleId" in patch) {
    const role = ROLE_BY_ID.get(String(patch.roleId ?? ""));
    out.roleName = role ? role.name : null;
  }
  return out;
}

export interface CreatePayload {
  parentId: string | null;
  name: string;
  orderIndex?: number;
  [field: string]: unknown;
}

export function createNode(projectId: string, type: NodeType, payload: CreatePayload): Promise<{ id: string }> {
  return mutate(projectId, (d) => {
    const { parentId, orderIndex, ...fields } = payload;
    const id = crypto.randomUUID();
    const oi = resolveOrderIndex(d, type, parentId, orderIndex);
    if (type === "phase") {
      const p: FlatPhase = { id, projectId, name: payload.name, orderIndex: oi };
      applyPatch(p, fields);
      d.phases.push(p);
    } else if (type === "epic") {
      const e: FlatEpic = { id, phaseId: parentId!, name: payload.name, orderIndex: oi };
      applyPatch(e, fields);
      d.epics.push(e);
    } else if (type === "story") {
      const s: FlatStory = { id, epicId: parentId!, name: payload.name, orderIndex: oi };
      applyPatch(s, fields);
      d.stories.push(s);
    } else {
      const t: FlatTask = { id, storyId: parentId!, name: payload.name, estimatedHours: 1, riskMultiplier: 1, orderIndex: oi };
      if (!("track" in fields) && getCreateTrack(projectId) === "ai") t.track = "ai";
      applyPatch(t, taskPatch(fields));
      syncTrackHours(t, { estimatedHours: t.estimatedHours });
      d.tasks.push(t);
    }
    return { id };
  });
}

export function updateNode(projectId: string, type: NodeType, id: string, patch: Record<string, unknown>): Promise<void> {
  return mutate(projectId, (d) => {
    const item = listOf(d, type).find((x) => x.id === id);
    if (!item) throw new Error(`${type} ${id} не найден`);
    applyPatch(item, type === "task" ? taskPatch(patch) : patch);
    if (type === "task") syncTrackHours(item as FlatTask, patch);
  });
}

/** Один и тот же patch для нескольких узлов — одной правкой (параллельные updateNode теряют изменения). */
export function updateNodes(projectId: string, type: NodeType, ids: string[], patch: Record<string, unknown>): Promise<void> {
  return mutate(projectId, (d) => {
    const set = new Set(ids);
    for (const item of listOf(d, type)) {
      if (!set.has(item.id)) continue;
      applyPatch(item, type === "task" ? taskPatch(patch) : patch);
      if (type === "task") syncTrackHours(item as FlatTask, patch);
    }
  });
}

function collectSubtree(d: Flat, type: NodeType, id: string) {
  const phaseIds = new Set(type === "phase" ? [id] : []);
  const epicIds = new Set(type === "epic" ? [id] : d.epics.filter((e) => phaseIds.has(e.phaseId)).map((e) => e.id));
  const storyIds = new Set(type === "story" ? [id] : d.stories.filter((s) => epicIds.has(s.epicId)).map((s) => s.id));
  const taskIds = new Set(type === "task" ? [id] : d.tasks.filter((t) => storyIds.has(t.storyId)).map((t) => t.id));
  return { phaseIds, epicIds, storyIds, taskIds };
}

export function deleteNode(projectId: string, type: NodeType, id: string): Promise<void> {
  return mutate(projectId, (d) => {
    const { phaseIds, epicIds, storyIds, taskIds } = collectSubtree(d, type, id);
    d.phases = d.phases.filter((x) => !phaseIds.has(x.id));
    d.epics = d.epics.filter((x) => !epicIds.has(x.id));
    d.stories = d.stories.filter((x) => !storyIds.has(x.id));
    d.tasks = d.tasks
      .filter((x) => !taskIds.has(x.id))
      .map((t) => (t.predecessorTaskId && taskIds.has(t.predecessorTaskId) ? { ...t, predecessorTaskId: undefined } : t));
    d.risks = d.risks.filter((r) =>
      !(r.phaseId && phaseIds.has(r.phaseId)) &&
      !(r.epicId && epicIds.has(r.epicId)) &&
      !(r.storyId && storyIds.has(r.storyId)) &&
      !(r.taskId && taskIds.has(r.taskId)));
  });
}

/** Удалить несколько узлов одного типа (с поддеревьями) одной правкой (параллельные deleteNode теряют изменения). */
export function deleteNodes(projectId: string, type: NodeType, ids: string[]): Promise<void> {
  return mutate(projectId, (d) => {
    const sets = ids.map((id) => collectSubtree(d, type, id));
    const has = (key: "phaseIds" | "epicIds" | "storyIds" | "taskIds", id: string | undefined) =>
      !!id && sets.some((x) => x[key].has(id));
    d.phases = d.phases.filter((x) => !has("phaseIds", x.id));
    d.epics = d.epics.filter((x) => !has("epicIds", x.id));
    d.stories = d.stories.filter((x) => !has("storyIds", x.id));
    d.tasks = d.tasks
      .filter((x) => !has("taskIds", x.id))
      .map((t) => (has("taskIds", t.predecessorTaskId) ? { ...t, predecessorTaskId: undefined } : t));
    d.risks = d.risks.filter((r) =>
      !has("phaseIds", r.phaseId) && !has("epicIds", r.epicId) &&
      !has("storyIds", r.storyId) && !has("taskIds", r.taskId));
  });
}

/** POST /api/{type}/reorder: orderIndex = позиция в ids, опционально новый родитель. */
export function reorder(projectId: string, type: NodeType, ids: string[], newParentId?: string): Promise<void> {
  return mutate(projectId, (d) => {
    const list = listOf(d, type);
    const key = PARENT_KEY[type];
    ids.forEach((id, idx) => {
      const item = list.find((x) => x.id === id) as unknown as Record<string, unknown> | undefined;
      if (!item) return;
      item.orderIndex = idx;
      if (newParentId && key) item[key] = newParentId;
    });
  });
}

// Копирование поддерева: читаем из src, пишем в dst (для clone — один и тот же объект).
function cloneRisks(src: Flat, dst: Flat, key: "phaseId" | "epicId" | "storyId" | "taskId", fromId: string, toId: string) {
  const now = new Date().toISOString();
  for (const r of src.risks.filter((x) => x[key] === fromId)) {
    dst.risks.push({ ...r, id: crypto.randomUUID(), [key]: toId, createdAt: now, updatedAt: now });
  }
}

function cloneTask(src: Flat, dst: Flat, t: FlatTask, storyId: string, orderIndex: number, name = t.name) {
  const id = crypto.randomUUID();
  dst.tasks.push({ ...t, id, storyId, name, orderIndex, predecessorTaskId: undefined, startDate: undefined, endDate: undefined });
  cloneRisks(src, dst, "taskId", t.id, id);
}

function cloneStory(src: Flat, dst: Flat, s: FlatStory, epicId: string, orderIndex: number, name = s.name) {
  const id = crypto.randomUUID();
  dst.stories.push({ ...s, id, epicId, name, orderIndex });
  cloneRisks(src, dst, "storyId", s.id, id);
  src.tasks.filter((t) => t.storyId === s.id).sort(byOrder).forEach((t, i) => cloneTask(src, dst, t, id, i));
}

function cloneEpic(src: Flat, dst: Flat, e: FlatEpic, phaseId: string, orderIndex: number, name = e.name) {
  const id = crypto.randomUUID();
  dst.epics.push({ ...e, id, phaseId, name, orderIndex });
  cloneRisks(src, dst, "epicId", e.id, id);
  src.stories.filter((s) => s.epicId === e.id).sort(byOrder).forEach((s, i) => cloneStory(src, dst, s, id, i));
}

function clonePhase(src: Flat, dst: Flat, p: FlatPhase, projectId: string, orderIndex: number, name = p.name) {
  const id = crypto.randomUUID();
  dst.phases.push({ ...p, id, projectId, name, orderIndex });
  cloneRisks(src, dst, "phaseId", p.id, id);
  src.epics.filter((e) => e.phaseId === p.id).sort(byOrder).forEach((e, i) => cloneEpic(src, dst, e, id, i));
}

function snapshot(d: Flat): Flat {
  return { phases: [...d.phases], epics: [...d.epics], stories: [...d.stories], tasks: [...d.tasks], risks: [...d.risks] };
}

/** POST /api/{type}/{id}/clone: «Копия — {name}» в конец родителя. */
export function cloneNode(projectId: string, type: NodeType, id: string): Promise<void> {
  return mutate(projectId, (d) => {
    const src = snapshot(d);
    const item = listOf(src, type).find((x) => x.id === id);
    if (!item) throw new Error("Not found");
    const name = `Копия — ${item.name}`;
    const parentKey = PARENT_KEY[type];
    const parentId = parentKey ? (item as unknown as Record<string, string>)[parentKey] : null;
    const oi = siblings(src, type, parentId).reduce((m, x) => Math.max(m, x.orderIndex), 0) + 1;
    if (type === "phase") clonePhase(src, d, item as FlatPhase, projectId, oi, name);
    else if (type === "epic") cloneEpic(src, d, item as FlatEpic, parentId!, oi, name);
    else if (type === "story") cloneStory(src, d, item as FlatStory, parentId!, oi, name);
    else cloneTask(src, d, item as FlatTask, parentId!, oi, name);
  });
}

/**
 * POST /api/phases/{id}/clone-to { targetProjectId } и
 * POST /api/epics/{id}/clone-to { targetPhaseId } — копия в другой проект (в конец).
 */
export async function cloneTo(
  sourceProjectId: string,
  type: "phase" | "epic",
  id: string,
  targetProjectId: string,
  targetPhaseId?: string,
): Promise<void> {
  const src = snapshot(await load(sourceProjectId));
  await load(targetProjectId, true);
  await mutate(targetProjectId, (d) => {
    if (type === "phase") {
      const p = src.phases.find((x) => x.id === id);
      if (!p) throw new Error("Not found");
      clonePhase(src, d, p, targetProjectId, d.phases.reduce((m, x) => Math.max(m, x.orderIndex), -1) + 1);
    } else {
      const e = src.epics.find((x) => x.id === id);
      if (!e || !targetPhaseId) throw new Error("Not found");
      const oi = d.epics.filter((x) => x.phaseId === targetPhaseId).reduce((m, x) => Math.max(m, x.orderIndex), -1) + 1;
      cloneEpic(src, d, e, targetPhaseId, oi);
    }
  });
}

// ─── Risks: /api/risks ────────────────────────────────────────────────────────

export async function listRisks(projectId: string): Promise<Risk[]> {
  const d = await load(projectId);
  return d.risks.map(toRisk);
}

export type RiskInput = Omit<Risk, "id" | "createdAt" | "updatedAt">;

function riskToFlat(r: Partial<RiskInput>): Partial<FlatRisk> {
  const out: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(r)) out[k] = v === null ? undefined : v;
  return out as Partial<FlatRisk>;
}

export function createRisk(projectId: string, input: RiskInput): Promise<Risk> {
  return mutate(projectId, (d) => {
    const now = new Date().toISOString();
    const r = { ...(riskToFlat(input) as FlatRisk), id: crypto.randomUUID(), createdAt: now, updatedAt: now };
    d.risks.push(r);
    return toRisk(r);
  });
}

export function updateRisk(projectId: string, id: string, patch: Partial<RiskInput>): Promise<Risk> {
  return mutate(projectId, (d) => {
    const r = d.risks.find((x) => x.id === id);
    if (!r) throw new Error("Риск не найден");
    Object.assign(r, riskToFlat(patch), { updatedAt: new Date().toISOString() });
    return toRisk(r);
  });
}

export function deleteRisk(projectId: string, id: string): Promise<void> {
  return mutate(projectId, (d) => {
    d.risks = d.risks.filter((x) => x.id !== id);
  });
}
