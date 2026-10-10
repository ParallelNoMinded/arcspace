import { describe, it, expect, beforeEach } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { ThemeProvider } from "../context/ThemeContext";
import { Landing } from "./Landing";

beforeEach(() => {
  Object.defineProperty(window, "matchMedia", {
    value: () => ({ matches: false, addEventListener() {}, removeEventListener() {} }),
    writable: true,
    configurable: true,
  });
});

describe("сплэш лендинга", () => {
  it("сначала сплэш, после «Поехали!» — форма PRD", () => {
    render(
      <ThemeProvider>
        <Landing
          requirementsInput=""
          onRequirementsChange={() => {}}
          onAnalyze={() => {}}
          onNavigateSection={() => {}}
          onOpenFriction={() => {}}
          onGoToProjects={() => {}}
        />
      </ThemeProvider>,
    );
    // Формы ещё нет — только сплэш.
    expect(screen.queryByPlaceholderText(/Вставьте PRD/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Поехали!" }));
    expect(screen.getByPlaceholderText(/Вставьте PRD/)).toBeTruthy();
  });
});
