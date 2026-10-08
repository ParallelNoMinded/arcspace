import { describe, expect, it } from "vitest";
import { hasAiTrack, taskTrack, tasksForMode, trackForMode } from "./tracks";

const full: { id: string; track?: "ai" } = { id: "TSK-1" };
const ai = { id: "AIT-1", track: "ai" as const };

describe("треки задач", () => {
  it("режим AI показывает AI-набор, если он есть, иначе полный", () => {
    expect(trackForMode([full], "ai")).toBe("full");
    expect(trackForMode([full, ai], "ai")).toBe("ai");
    expect(trackForMode([full, ai], "full")).toBe("full");
    expect(tasksForMode([full, ai], "ai")).toEqual([ai]);
    expect(tasksForMode([full, ai], "full")).toEqual([full]);
    expect(tasksForMode([full], "ai")).toEqual([full]);
    expect(hasAiTrack([full])).toBe(false);
    expect(taskTrack({ track: null })).toBe("full");
  });
});
