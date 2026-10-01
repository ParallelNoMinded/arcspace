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
  // Роли, которые есть в Доле (project-estimator, prisma/seed.ts) со ставками Доли.
  { id: "senior_architect", name: "Старший архитектор", labelRu: "Старший архитектор", defaultRate: 9000 },
  { id: "senior_backend", name: "Старший бэкенд-разработчик", labelRu: "Старший бэкенд-разработчик", defaultRate: 7000 },
  { id: "senior_frontend", name: "Старший фронтенд-разработчик", labelRu: "Старший фронтенд-разработчик", defaultRate: 6500 },
  { id: "head_pm", name: "Head of PMs", labelRu: "Head of PMs", defaultRate: 8000 },
  // Управленческие роли Доли — ставка 0.
  { id: "ceo", name: "CEO", labelRu: "CEO", defaultRate: 0 },
  { id: "head_division", name: "Head of Division", labelRu: "Head of Division", defaultRate: 0 },
  { id: "head_delivery", name: "Head of Delivery", labelRu: "Head of Delivery", defaultRate: 0 },
  { id: "head_architect", name: "Head of Architect", labelRu: "Head of Architect", defaultRate: 0 },
  { id: "head_bdm", name: "Head of BDMs", labelRu: "Head of BDMs", defaultRate: 0 },
  { id: "bdm", name: "BDM", labelRu: "BDM", defaultRate: 0 },
  { id: "finance", name: "Финансы", labelRu: "Финансы", defaultRate: 0 },
  { id: "board", name: "Board", labelRu: "Board", defaultRate: 0 },
];

export const ROLE_MAP = new Map(DEFAULT_ROLES.map(r => [r.name, r]));
