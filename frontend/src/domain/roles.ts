import type { Role } from "../types";

// Ставки — как в Доле (project-estimator, prisma/seed.ts → Role.defaultRate).
export const DEFAULT_ROLES: Role[] = [
  { id: "pm", name: "Продакт-менеджер", labelRu: "Продакт-менеджер", defaultRate: 5000 },
  { id: "analyst", name: "Аналитик", labelRu: "Аналитик", defaultRate: 4000 },
  { id: "architect", name: "Архитектор", labelRu: "Архитектор", defaultRate: 7000 },
  { id: "tl", name: "Тим лид", labelRu: "Тим лид", defaultRate: 8000 },
  { id: "backend", name: "Бэкенд-разработчик", labelRu: "Бэкенд-разработчик", defaultRate: 5500 },
  { id: "frontend", name: "Фронтенд-разработчик", labelRu: "Фронтенд-разработчик", defaultRate: 5000 },
  { id: "ml", name: "ML-инженер", labelRu: "ML-инженер", defaultRate: 8000 },
  { id: "designer", name: "Дизайнер", labelRu: "Дизайнер", defaultRate: 4500 },
  { id: "devops", name: "DevOps-инженер", labelRu: "DevOps-инженер", defaultRate: 6000 },
  { id: "qa", name: "QA-инженер", labelRu: "QA-инженер", defaultRate: 3500 },
];

export const ROLE_MAP = new Map(DEFAULT_ROLES.map(r => [r.name, r]));
