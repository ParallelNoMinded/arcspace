import { describe, expect, it } from "vitest";
import { mlDocProposal } from "./AgentDialog";

describe("mlDocProposal", () => {
  it("takes the whole document up to the last fence, keeping inner code blocks", () => {
    const text = "Поправил latency.\n```markdown\n# 01\n```json\n{}\n```\nТекст [F1]\n```\nГотово.";
    const p = mlDocProposal(text)!;
    expect(p.markdown).toBe("# 01\n```json\n{}\n```\nТекст [F1]");
    expect(p.rest).toBe("Поправил latency.\n\nГотово.");
  });
  it("ignores replies without a markdown block and unclosed blocks", () => {
    expect(mlDocProposal("Просто совет без документа")).toBeNull();
    expect(mlDocProposal("```markdown\n# 01 без закрытия")).toBeNull();
    expect(mlDocProposal("```puml\n@startuml\n```")).toBeNull();
  });
});
