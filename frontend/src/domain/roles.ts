import type { Role } from "../types";

export const DEFAULT_ROLES: Role[] = [
  { id: "backend", name: "backend", labelRu: "Backend-разработчик", defaultRate: 3000 },
  { id: "frontend", name: "frontend", labelRu: "Frontend-разработчик", defaultRate: 3000 },
  { id: "fullstack", name: "fullstack", labelRu: "Fullstack-разработчик", defaultRate: 3500 },
  { id: "devops", name: "devops", labelRu: "DevOps-инженер", defaultRate: 3500 },
  { id: "ml", name: "ml", labelRu: "ML-инженер", defaultRate: 4000 },
  { id: "analyst", name: "analyst", labelRu: "Системный аналитик", defaultRate: 3000 },
  { id: "pm", name: "pm", labelRu: "Project Manager", defaultRate: 3500 },
  { id: "qa", name: "qa", labelRu: "QA-инженер", defaultRate: 2500 },
  { id: "designer", name: "designer", labelRu: "Дизайнер", defaultRate: 2500 },
];

export const ROLE_MAP = new Map(DEFAULT_ROLES.map(r => [r.name, r]));
