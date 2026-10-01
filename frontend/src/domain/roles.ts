import type { Role } from "../types";

export const DEFAULT_ROLES: Role[] = [
  { id: "pm", name: "Продакт-менеджер", labelRu: "Продакт-менеджер", defaultRate: 6600 },
  { id: "analyst", name: "Аналитик", labelRu: "Аналитик", defaultRate: 5300 },
  { id: "architect", name: "Архитектор", labelRu: "Архитектор", defaultRate: 7300 },
  { id: "tl", name: "Тим лид", labelRu: "Тим лид", defaultRate: 6600 },
  { id: "backend", name: "Бэкенд-разработчик", labelRu: "Бэкенд-разработчик", defaultRate: 5300 },
  { id: "frontend", name: "Фронтенд-разработчик", labelRu: "Фронтенд-разработчик", defaultRate: 5300 },
  { id: "ml", name: "ML-инженер", labelRu: "ML-инженер", defaultRate: 5300 },
  { id: "designer", name: "Дизайнер", labelRu: "Дизайнер", defaultRate: 5300 },
  { id: "devops", name: "DevOps-инженер", labelRu: "DevOps-инженер", defaultRate: 5300 },
  { id: "qa", name: "QA-инженер", labelRu: "QA-инженер", defaultRate: 4000 },
];

export const ROLE_MAP = new Map(DEFAULT_ROLES.map(r => [r.name, r]));
