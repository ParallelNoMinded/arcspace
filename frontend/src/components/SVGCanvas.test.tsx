import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { SVGCanvas } from "./SVGCanvas";

const svg = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 50"><text x="10" y="25">ArcSpace</text></svg>';
const draggableSvg = '<svg xmlns="http://www.w3.org/2000/svg"><g id="service" transform="translate(10, 20)"><rect width="40" height="20" /></g></svg>';

describe("SVGCanvas", () => {
  it("opens the current diagram in a fullscreen modal and closes it", () => {
    render(<SVGCanvas backendSvg={svg} activeC4Tab="c2" />);

    fireEvent.click(screen.getByRole("button", { name: "Открыть схему во весь экран" }));
    expect(screen.getByRole("dialog", { name: "Схема во весь экран" })).toHaveTextContent("Схема C2");
    expect(screen.getByRole("dialog").querySelector("svg")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Закрыть полноэкранный просмотр" }));
    expect(screen.queryByRole("dialog", { name: "Схема во весь экран" })).toBeNull();
  });

  it("closes the fullscreen modal by Escape", () => {
    render(<SVGCanvas backendSvg={svg} />);

    fireEvent.click(screen.getByRole("button", { name: "Открыть схему во весь экран" }));
    fireEvent.keyDown(window, { key: "Escape" });

    expect(screen.queryByRole("dialog", { name: "Схема во весь экран" })).toBeNull();
  });

  it("does not move SVG nodes when dragging", () => {
    const { container } = render(<SVGCanvas backendSvg={draggableSvg} />);
    const node = container.querySelector("g#service")!;

    fireEvent.mouseDown(node, { clientX: 10, clientY: 20 });
    fireEvent.mouseMove(window, { clientX: 100, clientY: 120 });
    fireEvent.mouseUp(window);

    expect(node).toHaveAttribute("transform", "translate(10, 20)");
  });
});
