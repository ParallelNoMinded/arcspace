import { describe, expect, it, vi, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";

const getProject = vi.hoisted(() => vi.fn());
vi.mock("../../services/api", () => ({ getProject }));

import { C3Toolbar } from "./C3Toolbar";

beforeEach(() => {
  getProject.mockResolvedValue({ result: { archModel: {
    containers: [{ id: "api", name: "API", kind: "service" }, { id: "web", name: "Веб", kind: "ui" }, { id: "db", name: "PostgreSQL", kind: "db" }],
    components: [{ containerId: "api" }],
    c3Container: "api",
  } } });
});

describe("C3Toolbar", () => {
  it("lists services, switches the C3 container and rebuilds components", async () => {
    const onGenerate = vi.fn();
    render(<C3Toolbar projectId="p1" onGenerate={onGenerate} />);
    const select = await screen.findByLabelText("Сервис для C3") as HTMLSelectElement;
    expect([...select.options].map((o) => o.textContent)).toEqual(["API", "Веб · компонентов нет"]);
    fireEvent.change(select, { target: { value: "web" } });
    await waitFor(() => expect(onGenerate).toHaveBeenCalledWith({ container: "web" }));
    fireEvent.click(screen.getByRole("button", { name: /Перестроить компоненты/ }));
    await waitFor(() => expect(onGenerate).toHaveBeenLastCalledWith({ container: "web", rebuildComponents: true }));
  });
});
