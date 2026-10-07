import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";

vi.mock("../services/api", () => ({
  listProjects: vi.fn(async () => [
    { id: "p1", title: "CRM для риелторов", author: "anna@raftds.com", requirements: "", created_at: "2026-09-01", updated_at: "2026-09-02" },
    { id: "p2", title: "Ёлочный маркетплейс", author: "", requirements: "PRD.md", created_at: "2026-09-01", updated_at: "2026-09-03" },
    { id: "p3", title: "Интеграция с 1С", author: "", requirements: "", created_at: "2026-09-01", updated_at: "2026-09-04" },
  ]),
  deleteProject: vi.fn(async () => {}),
}));

import { ProjectList } from "./ProjectList";

afterEach(cleanup);

describe("ProjectList", () => {
  it("фильтрует проекты по названию без учёта регистра и ё", async () => {
    render(<ProjectList onOpenProject={() => {}} />);
    await screen.findByText("Интеграция с 1С");
    const search = screen.getByLabelText("Поиск по названию проекта");

    fireEvent.change(search, { target: { value: "crm" } });
    expect(screen.getByTestId("project-count").textContent).toBe("1 из 3");
    expect(screen.queryByText("Интеграция с 1С")).toBeNull();
    expect(screen.getByText("CRM").tagName).toBe("MARK");

    fireEvent.change(search, { target: { value: "елочн" } });
    expect(screen.getByTestId("project-count").textContent).toBe("1 из 3");

    fireEvent.change(search, { target: { value: "нет такого" } });
    expect(screen.getByText(/Нет проектов с «нет такого»/)).toBeTruthy();

    fireEvent.keyDown(search, { key: "Escape" });
    expect(screen.getByTestId("project-count").textContent).toBe("3");
  });

  it("открывает проект по клику", async () => {
    const onOpen = vi.fn();
    render(<ProjectList onOpenProject={onOpen} />);
    fireEvent.click(await screen.findByText("Интеграция с 1С"));
    expect(onOpen).toHaveBeenCalledWith("p3");
  });
});
