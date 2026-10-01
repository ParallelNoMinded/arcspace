/**
 * CRUD-операции над WBS-узлами из Outline-вьюхи.
 * В Доле — тонкий слой над /api/{phases|epics|stories|tasks}; в arcspace —
 * над клиентским wbs-store (те же семантики, сохранение через PUT wbs-flat).
 */

import * as store from "../wbs-store";
import type { OutlineNodeType } from "./outline-tree";

export async function updateNode(
  projectId: string,
  type: OutlineNodeType,
  id: string,
  patch: Record<string, unknown>,
): Promise<void> {
  await store.updateNode(projectId, type, id, patch);
}

export async function deleteNode(projectId: string, type: OutlineNodeType, id: string): Promise<void> {
  await store.deleteNode(projectId, type, id);
}

export interface CreateNodePayload {
  /** Тип создаваемого узла. */
  type: OutlineNodeType;
  /** Контекст: id родителя нужного уровня. */
  projectId: string;
  phaseId?: string; // для epic
  epicId?: string; // для story
  storyId?: string; // для task
  /** Имя по умолчанию. */
  name: string;
  /**
   * Сортировка — куда вставить. Если не задано (undefined) — append (max+1).
   * Если число — соседи с orderIndex >= переданного сдвигаются (см. DOL-4).
   */
  orderIndex?: number;
  /** Только для task — обязательная роль и часы. */
  roleId?: string;
  estimatedHours?: number;
}

export async function createNode(payload: CreateNodePayload): Promise<{ id: string }> {
  const parentId =
    payload.type === "epic" ? payload.phaseId :
    payload.type === "story" ? payload.epicId :
    payload.type === "task" ? payload.storyId : null;
  const fields: Record<string, unknown> = {};
  if (payload.type === "task") {
    fields.roleId = payload.roleId;
    fields.estimatedHours = payload.estimatedHours ?? 1;
  }
  return store.createNode(payload.projectId, payload.type, {
    parentId: parentId ?? null,
    name: payload.name,
    orderIndex: payload.orderIndex,
    ...fields,
  });
}
