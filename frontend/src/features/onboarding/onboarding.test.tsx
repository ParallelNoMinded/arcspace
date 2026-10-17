import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { OnboardingTour } from "./OnboardingTour";
import { OnboardingHost } from "./OnboardingHost";
import { TOUR_STEPS } from "./steps";
import { openOnboarding } from "../../services/onboardingApi";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const steps = TOUR_STEPS.slice(0, 3);
const next = () => fireEvent.click(screen.getByRole("button", { name: /Далее/ }));

describe("OnboardingTour", () => {
  it("первый проход нельзя закрыть: ни крестика, ни Esc; завершается на последнем шаге", async () => {
    const onFinish = vi.fn();
    const onClose = vi.fn();
    render(<OnboardingTour steps={steps} forced onFinish={onFinish} onClose={onClose} />);
    expect(screen.getByRole("dialog", { name: `Обучение: ${steps[0].title}` })).toBeTruthy();
    expect(screen.getByText("Обязательно при первом входе")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Закрыть обучение" })).toBeNull();
    fireEvent.keyDown(window, { key: "Escape" });
    expect(onClose).not.toHaveBeenCalled();

    next();
    expect(screen.getByText(/шаг 2 из 3/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /Назад/ }));
    expect(screen.getByText(/шаг 1 из 3/)).toBeTruthy();
    next();
    next();
    expect(screen.queryByRole("button", { name: /Далее/ })).toBeNull();
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: /Завершить обучение/ })); });
    expect(onFinish).toHaveBeenCalledTimes(1);
  });

  it("ошибка сохранения — сообщение и «Повторить»", async () => {
    const onFinish = vi.fn().mockRejectedValueOnce(new Error("HTTP 500")).mockResolvedValueOnce(undefined);
    render(<OnboardingTour steps={steps.slice(0, 1)} forced onFinish={onFinish} onClose={() => {}} />);
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: /Завершить обучение/ })); });
    expect(screen.getByRole("alert").textContent).toContain("HTTP 500");
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: /Повторить/ })); });
    expect(onFinish).toHaveBeenCalledTimes(2);
  });

  it("повторный проход закрывается крестиком и Esc", () => {
    const onClose = vi.fn();
    render(<OnboardingTour steps={steps} forced={false} onFinish={() => {}} onClose={onClose} />);
    fireEvent.click(screen.getByRole("button", { name: "Закрыть обучение" }));
    fireEvent.keyDown(window, { key: "Escape" });
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it("подсвечивает элемент шага, если он есть на странице", () => {
    const el = document.createElement("div");
    el.id = "guide_btn";
    el.getBoundingClientRect = () => ({ top: 10, left: 900, width: 36, height: 36, right: 936, bottom: 46, x: 900, y: 10, toJSON: () => ({}) });
    document.body.appendChild(el);
    const guide = TOUR_STEPS.find((s) => s.id === "guide")!;
    render(<OnboardingTour steps={[guide]} forced onFinish={() => {}} onClose={() => {}} />);
    const ring = screen.getByTestId("onboarding-tour").querySelector(".ring-2") as HTMLElement;
    expect(ring.style.top).toBe("4px");
    expect(ring.style.width).toBe("48px");
    el.remove();
  });
});

describe("OnboardingHost", () => {
  const mockApi = (completed: boolean) => {
    const calls: string[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      calls.push(`${init?.method ?? "GET"} ${String(input)} ${init?.body ?? ""}`.trim());
      if (init?.method === "POST") return new Response(JSON.stringify({ completed: true, version: 1, current: 1 }));
      return new Response(JSON.stringify({ completed, version: completed ? 1 : 0, current: 1 }));
    });
    return calls;
  };

  it("не пройдено — тур принудительно; завершение отмечается в API", async () => {
    const calls = mockApi(false);
    const showStart = vi.fn();
    window.addEventListener("arcspace:show-start", showStart);
    render(<OnboardingHost />);
    await screen.findByTestId("onboarding-tour");
    expect(showStart).toHaveBeenCalled();
    window.removeEventListener("arcspace:show-start", showStart);
    expect(screen.queryByRole("button", { name: "Закрыть обучение" })).toBeNull();
    for (let i = 1; i < TOUR_STEPS.length; i++) next();
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: /Завершить обучение/ })); });
    expect(calls).toContain('POST /api/me/onboarding {"version":1}');
    await waitFor(() => expect(screen.queryByTestId("onboarding-tour")).toBeNull());
  });

  it("пройдено — тура нет; «Пройти обучение» открывает закрываемый тур без записи в API", async () => {
    const calls = mockApi(true);
    render(<OnboardingHost />);
    await waitFor(() => expect(calls).toContain("GET /api/me/onboarding"));
    expect(screen.queryByTestId("onboarding-tour")).toBeNull();
    act(() => openOnboarding());
    expect(await screen.findByTestId("onboarding-tour")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Закрыть обучение" }));
    expect(screen.queryByTestId("onboarding-tour")).toBeNull();
    expect(calls.some((c) => c.startsWith("POST"))).toBe(false);
  });

  it("API недоступен — работу не блокирует", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response("{}", { status: 401 }));
    render(<OnboardingHost />);
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByTestId("onboarding-tour")).toBeNull();
  });
});
