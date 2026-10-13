import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import type { ObservabilityComponent } from "../../types";
import { ObservabilityStatus, stackSummary } from "./ObservabilityStatus";

const comps: ObservabilityComponent[] = [
  { id: "grafana", name: "Grafana", state: "not_configured", detail: "не задана переменная GRAFANA_URL", affects: "«Обзор» и «Логи»",
    fix: "Поднимите стек наблюдаемости (docker compose ... up -d), задайте GRAFANA_URL в .env и перезапустите сервер ArcSpace" },
  { id: "tempo", name: "Tempo", state: "unreachable", detail: "TEMPO_URL=http://localhost:3200 задана, но сервис не отвечает", affects: "трейсы из Jobs", fix: "Проверьте контейнер tempo" },
  { id: "otlp", name: "Сбор трейсов и логов (OpenTelemetry)", state: "ok", detail: "трейсы и логи отправляются на localhost:4318", affects: "трейсы и логи" },
  { id: "builtin", name: "Встроенный мониторинг ArcSpace", state: "ok", detail: "в базе", affects: "Алерты, LLM, Jobs" },
];

describe("ObservabilityStatus", () => {
  it("explains each component: state, reason, impact and fix", () => {
    render(<ObservabilityStatus components={comps} />);
    expect(screen.getByText("не настроен")).toBeTruthy();
    expect(screen.getByText("не отвечает")).toBeTruthy();
    expect(screen.getByText("не задана переменная GRAFANA_URL")).toBeTruthy();
    expect(screen.getByText(/Не работает: «Обзор» и «Логи»/)).toBeTruthy();
    expect(screen.getByText(/задайте GRAFANA_URL в .env/)).toBeTruthy();
    expect(screen.getAllByText("работает")).toHaveLength(2);
  });

  it("filters components and summarizes the external stack", () => {
    render(<ObservabilityStatus components={comps} only={["otlp"]} />);
    expect(screen.queryByText("Grafana")).toBeNull();
    expect(stackSummary(comps)).toEqual({ text: "внешний стек: 1 из 3 работает", ok: false });
  });
});
