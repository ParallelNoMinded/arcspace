import { describe, expect, it } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { EstimateHours } from "./EstimatePopover";

const info = {
  estimatedHours: 12,
  aiHours: 1.5,
  normId: "NORM-42",
  normTitle: "CRUD-экран",
  normScale: 1.5,
  estimateRationale: "Норматив CRUD-экрана × 1.5: две связанные сущности.",
  normRisk: null,
};

describe("EstimateHours — «Обоснование оценки»", () => {
  it("клик по часам открывает окно с оценками, нормативом и обоснованием; Esc закрывает", () => {
    render(<EstimateHours info={info} mode="full" label="Задача" />);
    const trigger = screen.getByRole("button", { name: /Задача: 12 ч/ });
    expect(trigger).toHaveTextContent("12ч");

    fireEvent.click(trigger);
    const dialog = screen.getByRole("dialog", { name: "Обоснование оценки" });
    expect(dialog).toHaveTextContent("Норматив CRUD-экрана × 1.5: две связанные сущности.");
    expect(dialog).toHaveTextContent("CRUD-экран");
    expect(dialog).toHaveTextContent("NORM-42");
    expect(dialog).toHaveTextContent("× 1,5");
    expect(dialog).toHaveTextContent("12 ч");
    expect(dialog).toHaveTextContent("1,5 ч");
    expect(trigger).toHaveAttribute("aria-expanded", "true");

    fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(trigger).toHaveAttribute("aria-expanded", "false");
  });

  it("задача без норматива: пометка риска, часы не в итогах; клик вне окна закрывает", () => {
    render(
      <EstimateHours
        info={{ ...info, normId: null, normTitle: null, normScale: null, normRisk: "pending", estimateRationale: "Интеграция с СЭД — нет норматива" }}
        mode="ai"
      />,
    );
    const trigger = screen.getByRole("button");
    expect(trigger).toHaveTextContent("1,5ч");
    expect(trigger.className).toContain("wbs-est-pending");
    fireEvent.click(trigger);
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("Риск: нет норматива");
    expect(dialog).toHaveTextContent("Норматива нет");
    expect(dialog).toHaveTextContent("Интеграция с СЭД — нет норматива");
    expect(dialog).toHaveTextContent("Не входит в итоги");

    fireEvent.mouseDown(document.body);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("режим AI без aiHours (старый проект): полная оценка со звёздочкой", () => {
    render(<EstimateHours info={{ ...info, aiHours: null }} mode="ai" />);
    const trigger = screen.getByRole("button");
    expect(trigger).toHaveTextContent("12ч*");
    fireEvent.click(trigger);
    expect(screen.getByRole("dialog")).toHaveTextContent("AI-оценки нет");
  });
  it("структурированное обоснование: формула норматива, разбивка, факторы, границы, AI-часть, уверенность", () => {
    render(
      <EstimateHours
        info={{
          ...info,
          estimateDetails: {
            breakdown: [
              { work: "Модель и миграции", hours: 3 },
              { work: "CRUD-экран и фильтры", hours: 6 },
              { work: "Тесты", hours: 3 },
            ],
            drivers: ["+ две связанные сущности", "− без экспорта"],
            assumptions: "Включены unit-тесты; не включены права доступа",
            aiRationale: "Формы и тесты генерируются, связи проверяются вручную",
            confidence: "medium",
            breakdownAdjusted: true,
          },
        }}
        mode="full"
        label="Задача"
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /Задача: 12 ч/ }));
    const dialog = screen.getByRole("dialog", { name: "Обоснование оценки" });
    // 12 ч / 1.5 = 8 ч базового норматива.
    expect(dialog).toHaveTextContent("8 ч × 1,5 = 12 ч");
    expect(dialog).toHaveTextContent("уверенность: средняя");
    expect(screen.getByRole("list", { name: "Декомпозиция оценки" }).querySelectorAll("li")).toHaveLength(3);
    expect(dialog).toHaveTextContent("CRUD-экран и фильтры");
    expect(dialog).toHaveTextContent("разбивка приведена к оценке по нормативу");
    expect(dialog).toHaveTextContent("две связанные сущности");
    expect(screen.getByLabelText("увеличивает")).toBeTruthy();
    expect(screen.getByLabelText("уменьшает")).toBeTruthy();
    expect(dialog).toHaveTextContent("Включены unit-тесты; не включены права доступа");
    expect(dialog).toHaveTextContent("Формы и тесты генерируются");
    expect(dialog).not.toHaveTextContent("Подробной декомпозиции нет");
  });

  it("старая задача без подробностей — подсказка перегенерировать", () => {
    render(<EstimateHours info={info} mode="full" label="Задача" />);
    fireEvent.click(screen.getByRole("button", { name: /Задача: 12 ч/ }));
    expect(screen.getByRole("dialog", { name: "Обоснование оценки" })).toHaveTextContent("Подробной декомпозиции нет");
  });
});
