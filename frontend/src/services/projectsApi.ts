import { request } from "./http";
import type { AnalysisData } from "../types";

// Проекты: список, карточка, сохранение, копия, удаление.

export interface ProjectListItem {
  id: string;
  author: string;
  /** Имя архитектора с формы запуска анализа (author — email). */
  architect?: string;
  title: string;
  requirements: string;
  created_at: string;
  updated_at: string;
  archived: boolean;
  favorite: boolean;
  /** Компактный подтверждённый сервером статус артефактов для карточки списка. */
  summary?: {
    prdReady: boolean;
    diagramsReady: number;
    diagramsTotal: number;
    wbsReady: boolean;
    openRisks: number;
    backgroundJob?: "queued" | "running";
    backgroundType?: string;
    mlDelivery?: "unchecked" | "stale" | "estimate" | "approved";
  };
}

export interface ProjectFull extends ProjectListItem {
  result: AnalysisData | null;
}

export async function listProjects(scope: "all" | "mine" | "favorites" | "archived" = "all"): Promise<ProjectListItem[]> {
  return request<ProjectListItem[]>(`/api/projects?scope=${scope}`);
}

export async function setProjectFavorite(id: string, value: boolean): Promise<void> {
  await request(`/api/projects/${id}/favorite`, { method: "PUT", body: JSON.stringify({ value }) });
}

export async function setProjectArchived(id: string, value: boolean): Promise<void> {
  await request(`/api/projects/${id}/archive`, { method: "PUT", body: JSON.stringify({ value }) });
}

export async function saveProject(title: string, requirements: string, result?: AnalysisData | null, architect?: string): Promise<{ id: string }> {
  return request<{ id: string }>("/api/projects", {
    method: "POST",
    body: JSON.stringify({ title, requirements, result, architect }),
  });
}

export async function getProject(id: string): Promise<ProjectFull> {
  return request<ProjectFull>(`/api/projects/${id}`);
}

export async function updateProject(id: string, title: string, requirements: string, result?: AnalysisData | null): Promise<void> {
  await request(`/api/projects/${id}`, {
    method: "PUT",
    body: JSON.stringify({ title, requirements, result }),
  });
}

// Копия проекта на сервере: требования, анализ, схемы и WBS; без связей с Долей
// и GitLab. Название — «Копия — …», автор — текущий пользователь.
export async function copyProject(id: string): Promise<{ id: string; title: string }> {
  return request<{ id: string; title: string }>(`/api/projects/${id}/copy`, { method: "POST" });
}

export async function deleteProject(id: string): Promise<void> {
  await request(`/api/projects/${id}`, {
    method: "DELETE",
  });
}
