/**
 * wbsFetch — замена fetch() для перенесённых из Доли компонентов WBS.
 *
 * Принимает те же URL и тела, что REST-эндпоинты project-estimator
 * (/api/phases, /api/epics/{id}/clone, /api/tasks/reorder, /api/roles, ...),
 * и выполняет их через wbs-store поверх плоской WBS arcspace. Проект
 * определяется по id узла/родителя среди загруженных проектов.
 */

import * as store from "./wbs-store";
import { listProjects } from "../../services/api";
import type { NodeType } from "./wbs-store";

const TYPE_BY_SEGMENT: Record<string, NodeType> = {
  phases: "phase",
  epics: "epic",
  stories: "story",
  tasks: "task",
};

// Поля, которые принимают PUT/POST эндпоинты Доли (zod-схемы), без служебных.
const FIELDS: Record<NodeType, string[]> = {
  phase: ["name", "description", "startDate", "endDate"],
  epic: ["name", "description", "businessValue", "assumptions"],
  story: ["name", "description", "acceptanceCriteria", "constraints", "complexityLabel"],
  task: [
    "name", "description", "acceptanceCriteria", "constraints", "roleId", "estimatedHours",
    "dailyHours", "customRate", "riskMultiplier", "startDate", "endDate", "predecessorTaskId",
    "normId", "normTitle", "aiHours", "normScale", "estimateRationale", "normRisk", "estimateDetails", "track",
  ],
};

const PARENT_FIELD: Record<NodeType, string> = {
  phase: "projectId",
  epic: "phaseId",
  story: "epicId",
  task: "storyId",
};

function pick(type: NodeType, body: Record<string, unknown>): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const k of FIELDS[type]) if (k in body) out[k] = body[k];
  return out;
}

function json(data: unknown, status = 200): Response {
  return new Response(status === 204 ? null : JSON.stringify(data), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

/** Найти проект, в котором есть узел (или родитель) с данным id. */
function projectOf(id: string): string {
  const pid = store.findProjectByNodeId(id);
  if (!pid) throw new HttpError(404, "Not found");
  return pid;
}

class HttpError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

async function route(method: string, path: string, query: URLSearchParams, body: Record<string, unknown>): Promise<Response> {
  const parts = path.replace(/^\/api\//, "").split("/").filter(Boolean);

  if (parts[0] === "roles" && method === "GET") {
    return json(store.ROLES.filter((r) => r.isActive));
  }

  if (parts[0] === "projects" && parts.length === 1 && method === "GET") {
    const projects = await listProjects();
    return json(projects.map((p) => ({ id: p.id, name: p.title || p.requirements.slice(0, 80) || p.id, status: "active" })));
  }

  if (parts[0] === "projects" && parts[2] === "wbs" && method === "GET") {
    // ?mode=ai — дерево с задачами AI-трека (domain/wbs/tracks.ts).
    return json(await store.getTree(parts[1], "", false, query.get("mode") === "ai" ? "ai" : "full"));
  }

  if (parts[0] === "risks") {
    if (method === "GET") return json(await store.listRisks(query.get("projectId") ?? ""));
    if (method === "POST") {
      const scopeId = (body.taskId ?? body.storyId ?? body.epicId ?? body.phaseId) as string;
      return json(await store.createRisk(projectOf(scopeId), body as unknown as store.RiskInput), 201);
    }
    const id = parts[1];
    if (method === "PUT") return json(await store.updateRisk(projectOf(id), id, body));
    if (method === "DELETE") {
      await store.deleteRisk(projectOf(id), id);
      return json(null, 204);
    }
  }

  const type = TYPE_BY_SEGMENT[parts[0]];
  if (type) {
    // POST /api/{type}
    if (parts.length === 1 && method === "POST") {
      const parentId = body[PARENT_FIELD[type]] as string;
      const projectId = type === "phase" ? parentId : projectOf(parentId);
      const created = await store.createNode(projectId, type, {
        parentId: type === "phase" ? null : parentId,
        name: String(body.name ?? ""),
        orderIndex: typeof body.orderIndex === "number" ? body.orderIndex : undefined,
        ...pick(type, body),
      });
      return json(created, 201);
    }
    // POST /api/{type}/reorder
    if (parts[1] === "reorder" && method === "POST") {
      const ids = (body.ids as string[]) ?? [];
      if (ids.length === 0) return json({ ok: true });
      const newParent = (body.newPhaseId ?? body.newEpicId ?? body.newStoryId) as string | undefined;
      const projectId = type === "phase" ? String(body.projectId) : projectOf(ids[0]);
      await store.reorder(projectId, type, ids, newParent);
      return json({ ok: true });
    }
    const id = parts[1];
    // POST /api/{type}/{id}/clone
    if (parts[2] === "clone" && method === "POST") {
      await store.cloneNode(projectOf(id), type, id);
      return json({ ok: true });
    }
    // POST /api/phases/{id}/clone-to { targetProjectId } | /api/epics/{id}/clone-to { targetPhaseId }
    if (parts[2] === "clone-to" && method === "POST" && (type === "phase" || type === "epic")) {
      const source = projectOf(id);
      if (type === "phase") {
        await store.cloneTo(source, "phase", id, String(body.targetProjectId));
      } else {
        // В Доле фаза-цель однозначна по id; в arcspace id повторяются между
        // проектами, поэтому CopyToProjectDialog передаёт и targetProjectId.
        const targetPhaseId = String(body.targetPhaseId);
        const targetProjectId = body.targetProjectId ? String(body.targetProjectId) : projectOf(targetPhaseId);
        await store.cloneTo(source, "epic", id, targetProjectId, targetPhaseId);
      }
      return json({ ok: true });
    }
    if (parts.length === 2 && method === "PUT") {
      await store.updateNode(projectOf(id), type, id, pick(type, body));
      return json({ id });
    }
    if (parts.length === 2 && method === "DELETE") {
      await store.deleteNode(projectOf(id), type, id);
      return json(null, 204);
    }
  }

  throw new HttpError(404, `Unknown WBS route: ${method} ${path}`);
}

export async function wbsFetch(input: string, init?: RequestInit): Promise<Response> {
  const url = new URL(input, "http://local");
  const method = (init?.method ?? "GET").toUpperCase();
  let body: Record<string, unknown> = {};
  if (typeof init?.body === "string" && init.body) body = JSON.parse(init.body);
  try {
    return await route(method, url.pathname, url.searchParams, body);
  } catch (e) {
    const status = e instanceof HttpError ? e.status : 500;
    return json({ error: e instanceof Error ? e.message : String(e) }, status);
  }
}
