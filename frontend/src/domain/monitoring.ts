// Типы мониторинга: статус observability-стека и последние AI-задачи.
// Вынесено из src/types.ts (E1: сведение типов в domain/).

/** Компонент наблюдаемости (сервер: monitoring_status.go). */
export interface ObservabilityComponent {
  id: string;
  name: string;
  state: "ok" | "not_configured" | "unreachable";
  detail: string;
  affects: string;
  fix?: string;
}

export interface MonitoringStatus {
  grafana: boolean;
  phoenix: boolean;
  tempo: boolean;
  urls: { grafana: string; phoenix: string; tempo: string };
  /** Состояние компонентов: работает / не настроен / не отвечает, что затронуто и как починить. */
  components?: ObservabilityComponent[];
}

export interface RecentJob {
  id: string;
  type: string;
  author: string;
  status: "queued" | "running" | "done" | "failed" | "canceled";
  position?: number;
  error?: string;
  projectId?: string;
  projectName?: string;
  traceId?: string;
}
