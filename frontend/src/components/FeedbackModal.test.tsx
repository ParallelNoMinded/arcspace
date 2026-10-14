import { describe, it, expect, vi, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, cleanup } from "@testing-library/react";
import { FeedbackModal } from "./FeedbackModal";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("FeedbackModal", () => {
  it("отправляет тип, текст, страницу и проект", async () => {
    window.history.pushState({}, "", "/p/abc?tab=wbs");
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(JSON.stringify({ id: "1" }), { status: 201 }),
    );
    const onOpenMine = vi.fn();
    render(<FeedbackModal onClose={() => {}} onOpenMine={onOpenMine} projectId="abc" projectTitle="Демо" />);

    const send = screen.getByRole("button", { name: "Отправить" }) as HTMLButtonElement;
    expect(send.disabled).toBe(true);
    fireEvent.click(screen.getByRole("radio", { name: "Ошибка" }));
    fireEvent.change(screen.getByLabelText("Текст обращения"), { target: { value: " Падает экспорт " } });
    expect(screen.getByText("Проект: Демо")).toBeTruthy();
    fireEvent.click(send);

    await screen.findByText(/Спасибо/);
    // После отправки видно, где искать обращение.
    fireEvent.click(screen.getByRole("button", { name: "Мои обращения" }));
    expect(onOpenMine).toHaveBeenCalled();
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/feedback");
    expect(JSON.parse(String(init?.body))).toEqual({
      kind: "bug", text: "Падает экспорт", page: "/p/abc?tab=wbs", projectId: "abc", projectTitle: "Демо",
    });
  });

  it("показывает ошибку сервера и оставляет форму", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(JSON.stringify({ error: "скриншот больше 3 МБ" }), { status: 400 }),
    );
    render(<FeedbackModal onClose={() => {}} />);
    fireEvent.change(screen.getByLabelText("Текст обращения"), { target: { value: "идея" } });
    fireEvent.click(screen.getByRole("button", { name: "Отправить" }));
    await waitFor(() => expect(screen.getByText("скриншот больше 3 МБ")).toBeTruthy());
    expect(screen.getByRole("button", { name: "Отправить" })).toBeTruthy();
  });
});
