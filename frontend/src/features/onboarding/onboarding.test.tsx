import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { OnboardingTour } from "./OnboardingTour";
import { OnboardingHost } from "./OnboardingHost";
import { INTRO_TOUR, LANDING_TOUR_ROUTE, PROJECT_TOUR_ROUTE, SECTION_TOURS, routeSection } from "./tours";
import { setDashboardSection } from "./sectionStore";
import { openOnboarding } from "../../services/onboardingApi";
import type { SectionTab } from "../../types";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  setDashboardSection(null);
});

const steps = INTRO_TOUR.steps.slice(0, 3);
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
    const guide = INTRO_TOUR.steps.find((s) => s.id === "guide")!;
    render(<OnboardingTour steps={[guide]} forced onFinish={() => {}} onClose={() => {}} />);
    const ring = screen.getByTestId("onboarding-tour").querySelector(".ring-2") as HTMLElement;
    expect(ring.style.top).toBe("4px");
    expect(ring.style.width).toBe("48px");
    el.remove();
  });
});

describe("tours", () => {
  it("у каждого тура уникальные шаги и текст", () => {
    for (const t of [INTRO_TOUR, ...Object.values(SECTION_TOURS)]) {
      expect(t.steps.length, t.id).toBeGreaterThan(0);
      expect(new Set(t.steps.map((s) => s.id)).size, t.id).toBe(t.steps.length);
      for (const s of t.steps) expect(s.body.join("").length, `${t.id}/${s.id}`).toBeGreaterThan(20);
    }
    expect(Object.entries(SECTION_TOURS).every(([k, t]) => k === t.id)).toBe(true);
    expect(new Set(LANDING_TOUR_ROUTE.map((d) => d.tour)).size).toBe(LANDING_TOUR_ROUTE.length);
    for (const destination of LANDING_TOUR_ROUTE) expect(SECTION_TOURS[destination.tour]).toBeTruthy();
    for (const destination of PROJECT_TOUR_ROUTE) expect(SECTION_TOURS[destination.tour]).toBeTruthy();
    for (const adminTour of ["calibration", "monitoring", "model-presets", "admin-feedback"]) {
      expect(SECTION_TOURS[adminTour]).toBeUndefined();
      expect(LANDING_TOUR_ROUTE.some((destination) => destination.tour === adminTour)).toBe(false);
    }
    expect(routeSection("/projects")).toBe("projects");
    expect(routeSection("/model-presets")).toBeNull();
    expect(routeSection("/admin/feedback")).toBeNull();
    expect(routeSection("/guide")).toBeNull();
  });
});

describe("OnboardingHost", () => {
  const mockApi = (tours: Record<string, number>, role = "developer") => {
    const calls: string[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      calls.push(`${init?.method ?? "GET"} ${String(input)} ${init?.body ?? ""}`.trim());
      if (init?.method === "POST") return new Response("{}");
      if (String(input) === "/api/me") return new Response(JSON.stringify({ email: "user@example.com", role }));
      const marks = Object.fromEntries(Object.entries(tours).map(([k, v]) => [k, { version: v, completedAt: "2026-10-16T00:00:00Z" }]));
      return new Response(JSON.stringify({ tours: marks }));
    });
    return calls;
  };
  const renderAt = (path: string, onNavigateSection?: (section: SectionTab) => void) =>
    render(<MemoryRouter initialEntries={[path]}><OnboardingHost onNavigateSection={onNavigateSection} /></MemoryRouter>);
  const finishTour = async (button: RegExp) => {
    while (screen.queryByRole("button", { name: /Далее/ })) next();
    await act(async () => { fireEvent.click(screen.getByRole("button", { name: button })); });
  };

  it("первый вход — общий тур, затем автоматический маршрут по пунктам страницы PRD", async () => {
    const calls = mockApi({});
    const showStart = vi.fn();
    const navigateSection = vi.fn();
    window.addEventListener("arcspace:show-start", showStart);
    setDashboardSection("schemas");
    renderAt("/p/abc", navigateSection);
    await screen.findByRole("dialog", { name: `Обучение: ${INTRO_TOUR.steps[0].title}` });
    await waitFor(() => expect(showStart).toHaveBeenCalled());
    window.removeEventListener("arcspace:show-start", showStart);
    expect(screen.queryByRole("button", { name: "Закрыть обучение" })).toBeNull();
    await finishTour(/Завершить обучение/);
    expect(calls).toContain(`POST /api/me/tours {"tour":"intro","version":${INTRO_TOUR.version}}`);

    // Сначала внешний маршрут, затем следующий внутренний раздел дашборда.
    await screen.findByRole("dialog", { name: "Раздел: Расчёт → Friction" });
    expect(screen.getByText("Один раз при первом заходе")).toBeTruthy();
    await finishTour(/Понятно/);
    expect(calls).toContain(`POST /api/me/tours {"tour":"friction","version":${SECTION_TOURS.friction.version}}`);
    expect(navigateSection).toHaveBeenCalledWith("norms");
    await screen.findByRole("dialog", { name: "Раздел: Расчёт → Нормативы" });
  });

  it("последний раздел маршрута закрывает обучение и возвращает к PRD", async () => {
    const passedLanding = Object.fromEntries(
      LANDING_TOUR_ROUTE.slice(0, -1).map((destination) => [destination.tour, SECTION_TOURS[destination.tour].version]),
    );
    mockApi({ ...passedLanding, intro: INTRO_TOUR.version - 1 });
    renderAt("/");
    await screen.findByRole("dialog", { name: `Обучение: ${INTRO_TOUR.steps[0].title}` });
    await finishTour(/Завершить обучение/);
    await screen.findByRole("dialog", { name: "Раздел: Проекты" });
    await finishTour(/Понятно/);
    await waitFor(() => expect(screen.queryByTestId("onboarding-tour")).toBeNull());
  });

  it("разделы дашборда обучают при первом фактическом заходе и не повторяются", async () => {
    mockApi({ intro: INTRO_TOUR.version });
    setDashboardSection("schemas");
    renderAt("/workspace");
    await screen.findByRole("dialog", { name: "Раздел: Архитектура → Схемы" });
    await finishTour(/Понятно/);
    act(() => setDashboardSection("wbs"));
    await screen.findByRole("dialog", { name: "Раздел: Расчёт → WBS" });
    await finishTour(/Понятно/);
    act(() => setDashboardSection("schemas"));
    await new Promise((r) => setTimeout(r, 10));
    expect(screen.queryByTestId("onboarding-tour")).toBeNull();
  });

  it("первый вход в готовый проект проводит маршрут его разделов", async () => {
    const projectId = "11111111-1111-1111-1111-111111111111";
    const calls = mockApi({ intro: INTRO_TOUR.version });
    const navigateSection = vi.fn();
    renderAt(`/p/${projectId}`, navigateSection);
    await screen.findByRole("dialog", { name: "Раздел: Архитектура → Схемы" });
    await finishTour(/Понятно/);
    expect(calls).toContain(`POST /api/me/tours {"tour":"schemas","version":${SECTION_TOURS.schemas.version}}`);
    expect(navigateSection).toHaveBeenCalledWith("control");
    await screen.findByRole("dialog", { name: "Раздел: Контроль архитектуры" });
  });

  it("пройденный маршрут не запускается в другом проекте", async () => {
    mockApi({ intro: INTRO_TOUR.version, schemas: SECTION_TOURS.schemas.version, control: SECTION_TOURS.control.version, wbs: SECTION_TOURS.wbs.version, risks: SECTION_TOURS.risks.version, docs: SECTION_TOURS.docs.version });
    renderAt("/p/22222222-2222-2222-2222-222222222222");
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByTestId("onboarding-tour")).toBeNull();
  });

  it("раздел вне дашборда — по адресу; пройденный не показывается", async () => {
    mockApi({ intro: INTRO_TOUR.version, projects: SECTION_TOURS.projects.version });
    const { unmount } = renderAt("/friction");
    await screen.findByRole("dialog", { name: "Раздел: Расчёт → Friction" });
    unmount();
    renderAt("/projects");
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByTestId("onboarding-tour")).toBeNull();
  });

  it("всё пройдено — тура нет; «Пройти обучение» открывает закрываемый тур без записи в API", async () => {
    const calls = mockApi({ intro: INTRO_TOUR.version });
    renderAt("/");
    await waitFor(() => expect(calls).toContain("GET /api/me/tours"));
    expect(screen.queryByTestId("onboarding-tour")).toBeNull();
    act(() => openOnboarding());
    expect(await screen.findByTestId("onboarding-tour")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Закрыть обучение" }));
    expect(screen.queryByTestId("onboarding-tour")).toBeNull();
    expect(calls.some((c) => c.startsWith("POST"))).toBe(false);
  });

  it("API недоступен — работу не блокирует", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response("{}", { status: 401 }));
    renderAt("/");
    await new Promise((r) => setTimeout(r, 20));
    expect(screen.queryByTestId("onboarding-tour")).toBeNull();
  });
});
