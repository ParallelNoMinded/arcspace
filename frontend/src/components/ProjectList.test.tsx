import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";

vi.mock("../services/api", () => ({
  listProjects: vi.fn(async () => [
    { id: "p1", title: "CRM для риелторов", author: "anna@raftds.com", requirements: "", created_at: "2026-09-01", updated_at: "2026-09-02", archived: false, favorite: false },
    { id: "p2", title: "Ёлочный маркетплейс", author: "", requirements: "PRD.md", created_at: "2026-09-01", updated_at: "2026-09-03", archived: false, favorite: false },
    { id: "p3", title: "Интеграция с 1С", author: "", requirements: "", created_at: "2026-09-01", updated_at: "2026-09-04", archived: false, favorite: false },
  ]),
  deleteProject: vi.fn(async () => {}),
  copyProject: vi.fn(async () => ({ id: "p4", title: "Копия — Интеграция с 1С" })),
}));

import { ProjectList } from "./ProjectList";
import * as api from "../services/api";

afterEach(() => { cleanup(); vi.restoreAllMocks(); });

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

  it("переключает серверные разделы проектов", async () => {
    render(<ProjectList onOpenProject={() => {}} />);
    await screen.findByText("Интеграция с 1С");
    fireEvent.click(screen.getByRole("tab", { name: "Мои" }));
    await waitFor(() => expect(api.listProjects).toHaveBeenLastCalledWith("mine"));
    fireEvent.click(screen.getByRole("tab", { name: "Избранные" }));
    await waitFor(() => expect(api.listProjects).toHaveBeenLastCalledWith("favorites"));
    fireEvent.click(screen.getByRole("tab", { name: "Архив" }));
    await waitFor(() => expect(api.listProjects).toHaveBeenLastCalledWith("archived"));
  });

  it("копирует проект: копия первой в списке, уведомление с «Открыть»", async () => {
    const onOpen = vi.fn();
    render(<ProjectList onOpenProject={onOpen} />);
    await screen.findByText("Интеграция с 1С");
    // Сервер после копирования отдаёт список уже с копией (автор — текущий пользователь).
    const before = await api.listProjects();
    vi.mocked(api.listProjects).mockResolvedValueOnce([
      { id: "p4", title: "Копия — Интеграция с 1С", author: "me@raftds.com", requirements: "", created_at: "2026-10-08", updated_at: "2026-10-08", archived: false, favorite: false },
      ...before,
    ]);
    fireEvent.click(screen.getByRole("button", { name: "Действия с проектом Интеграция с 1С" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: "Создать копию" }));
    expect(api.copyProject).toHaveBeenCalledWith("p3");
    const status = await screen.findByRole("status");
    expect(status.textContent).toContain("Создана копия «Копия — Интеграция с 1С»");
    await waitFor(() => expect(screen.getByTestId("project-count").textContent).toBe("4"));
    const items = screen.getAllByTestId(/^project-item-/);
    expect(items[0].getAttribute("data-testid")).toBe("project-item-p4");
    fireEvent.click(within(status).getByText("Открыть"));
    expect(onOpen).toHaveBeenCalledWith("p4");
  });

  it("удаляет только после подтверждения", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    render(<ProjectList onOpenProject={() => {}} />);
    await screen.findByText("Интеграция с 1С");
    fireEvent.click(screen.getByRole("button", { name: "Действия с проектом Интеграция с 1С" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: "Удалить" }));
    expect(confirm).toHaveBeenCalled();
    expect(api.deleteProject).not.toHaveBeenCalled();
    confirm.mockReturnValue(true);
    await act(async () => {
      fireEvent.click(screen.getByRole("menuitem", { name: "Удалить" }));
    });
    expect(api.deleteProject).toHaveBeenCalledWith("p3");
    expect(screen.queryByText("Интеграция с 1С")).toBeNull();
  });

  it("фильтрует по автору и сортирует без нового запроса к серверу", async () => {
    render(<ProjectList onOpenProject={() => {}} />);
    await screen.findByText("Интеграция с 1С");

    fireEvent.change(screen.getByLabelText("Фильтр по автору"), { target: { value: "anna@raftds.com" } });
    await waitFor(() => expect(screen.getByTestId("project-count").textContent).toBe("1 из 3"));
    expect(screen.getByText("CRM для риелторов")).toBeTruthy();

    fireEvent.change(screen.getByLabelText("Фильтр по автору"), { target: { value: "all" } });
    fireEvent.change(screen.getByLabelText("Сортировка проектов"), { target: { value: "title" } });
    const ids = screen.getAllByTestId(/^project-item-/).map((item) => item.dataset.testid);
    expect(ids).toEqual(["project-item-p2", "project-item-p3", "project-item-p1"]);
  });

  it("открывает проект из контекстного меню", async () => {
    const onOpen = vi.fn();
    render(<ProjectList onOpenProject={onOpen} />);
    await screen.findByText("Интеграция с 1С");
    fireEvent.click(screen.getByRole("button", { name: "Действия с проектом Интеграция с 1С" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: "Открыть проект" }));
    expect(onOpen).toHaveBeenCalledWith("p3");
  });
});
