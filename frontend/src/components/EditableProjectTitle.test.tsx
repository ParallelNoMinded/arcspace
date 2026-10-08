import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { EditableProjectTitle } from "./EditableProjectTitle";

afterEach(cleanup);

const edit = () => fireEvent.click(screen.getByRole("button", { name: "Переименовать проект" }));
const input = () => screen.getByLabelText("Название проекта") as HTMLInputElement;

describe("EditableProjectTitle", () => {
  it("показывает полное название и сохраняет новое по Enter", async () => {
    const onRename = vi.fn(async () => {});
    render(<EditableProjectTitle title="Марс - SEQ 6: очень длинное название проекта" onRename={onRename} />);
    expect(screen.getByText("Марс - SEQ 6: очень длинное название проекта")).toBeTruthy();
    edit();
    fireEvent.change(input(), { target: { value: "  Марс — финал  " } });
    await act(async () => { fireEvent.keyDown(input(), { key: "Enter" }); });
    expect(onRename).toHaveBeenCalledWith("Марс — финал");
    expect(screen.queryByLabelText("Название проекта")).toBeNull();
  });

  it("Esc отменяет без сохранения, в том числе при уходе фокуса", () => {
    const onRename = vi.fn(async () => {});
    render(<EditableProjectTitle title="Марс" onRename={onRename} />);
    edit();
    fireEvent.change(input(), { target: { value: "Венера" } });
    fireEvent.keyDown(input(), { key: "Escape" });
    expect(onRename).not.toHaveBeenCalled();
    expect(screen.getByText("Марс")).toBeTruthy();
  });

  it("пустое название не сохраняет, ошибку сервера показывает и остаётся в редактировании", async () => {
    const onRename = vi.fn(async () => { throw new Error("HTTP 500"); });
    render(<EditableProjectTitle title="Марс" onRename={onRename} />);
    edit();
    fireEvent.change(input(), { target: { value: "   " } });
    await act(async () => { fireEvent.keyDown(input(), { key: "Enter" }); });
    expect(onRename).not.toHaveBeenCalled();
    expect(screen.getByRole("alert").textContent).toMatch(/не может быть пустым/);

    fireEvent.change(input(), { target: { value: "Венера" } });
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: "Сохранить название" })); });
    expect(screen.getByRole("alert").textContent).toMatch(/HTTP 500/);
    expect(input().value).toBe("Венера");
  });

  it("клики в закладке не переключают проект, карандаш недоступен у несохранённого", () => {
    const onTab = vi.fn();
    const { rerender } = render(<div onClick={onTab}><EditableProjectTitle compact title="Марс" onRename={vi.fn(async () => {})} /></div>);
    edit();
    fireEvent.click(input());
    expect(onTab).not.toHaveBeenCalled();
    fireEvent.keyDown(input(), { key: "Escape" });
    rerender(<div onClick={onTab}><EditableProjectTitle compact title="Марс" disabled onRename={vi.fn(async () => {})} /></div>);
    expect((screen.getByRole("button", { name: "Переименовать проект" }) as HTMLButtonElement).disabled).toBe(true);
  });
});
