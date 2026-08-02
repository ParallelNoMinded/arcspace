import { describe, it, expect } from "vitest";
import { fixMojibake } from "./fixMojibake";

describe("fixMojibake", () => {
  it("восстанавливает CP866-mojibake (UTF-8 -> CP866)", () => {
    expect(fixMojibake("╨д╨░╨╖╨░ ╨╜╨╡╨┤╨╡╨╗╨╕")).toBe("Фаза недели");
    expect(fixMojibake("╨Ъ╨╛╨╜╤Д╨╕╨│╤Г╤А╨░╤В╨╛╤А")).toBe("Конфигуратор");
    expect(fixMojibake("╨Р╨▓╤В╨╛╨╝╨░╤В╨╕╨╖╨░╤Ж╨╕╤П")).toBe("Автоматизация");
  });

  it("восстанавливает en-dash и смешанные строки", () => {
    expect(fixMojibake("╨д╨░╨╖╨░ 0 (1тАУ2 ╨╜╨╡╨┤╨╡╨╗╨╕): ╨┐╨╛╨╗╤Г╤З╨╜╨╕╨╡ ╨┤╨░╨╜╨╜╤Л╤Е ╨╛╤В ╨║╨╗╨╕╨╡╨╜╤В╨░")).toBe(
      "Фаза 0 (1–2 недели): получние данных от клиента"
    );
    expect(fixMojibake("1тАУ2")).toBe("1–2");
  });

  it("не трогает нормальные строки", () => {
    expect(fixMojibake("Привет")).toBe("Привет");
    expect(fixMojibake("Hello world 123")).toBe("Hello world 123");
    expect(fixMojibake("Фаза 0 (1–2 недели)")).toBe("Фаза 0 (1–2 недели)");
    expect(fixMojibake("")).toBe("");
  });
});
