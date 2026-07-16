const plantumlBlockRe = /^(rectangle|person|cloud|actor|usecase|component|database)\s+"([^"]*)"\s+as\s+(\S+)/;
const plantumlShapeRe = /^(rectangle|person|cloud|actor|usecase|component|database)\s+([^\s]+)\s+as\s+(\S+)/;
const shapeMap: Record<string, string> = {
  rectangle: "rectangle",
  person: "person",
  cloud: "cloud",
  actor: "person",
  usecase: "rectangle",
  component: "rectangle",
  database: "cylinder",
};

export function normalizeD2Code(code: string): string {
  if (!code) return code;

  const lines = code.split("\n");
  const result: string[] = [];

  for (const line of lines) {
    const trimmed = line.trimStart();

    // 1. PlantUML: rectangle "Label" as id → id: "Label"
    const plantumlMatch = trimmed.match(plantumlBlockRe);
    if (plantumlMatch) {
      const shape = plantumlMatch[1];
      const label = plantumlMatch[2];
      const id = plantumlMatch[3];
      const indent = line.slice(0, line.length - trimmed.length);
      const d2Shape = shapeMap[shape] || "rectangle";
      result.push(`${indent}${id}: "${label}" { shape: ${d2Shape} }`);
      continue;
    }

    // 2. PlantUML: rectangle Name as id (без кавычек в метке)
    const plantumlNoQuote = trimmed.match(plantumlShapeRe);
    if (plantumlNoQuote) {
      const shape = plantumlNoQuote[1];
      const name = plantumlNoQuote[2];
      const id = plantumlNoQuote[3];
      const indent = line.slice(0, line.length - trimmed.length);
      const d2Shape = shapeMap[shape] || "rectangle";
      result.push(`${indent}${id}: "${name}" { shape: ${d2Shape} }`);
      continue;
    }

    // 3. subgraph → D2 container (from previous version)
    const subgraphWithLabel = trimmed.match(/^subgraph\s+(\S+)\s+"([^"]*)"\s*\{$/);
    if (subgraphWithLabel) {
      const name = subgraphWithLabel[1];
      const label = subgraphWithLabel[2];
      const indent = line.slice(0, line.indexOf(trimmed));
      result.push(`${indent}${name}: "${label}" {`);
      continue;
    }

    const subgraphWithoutLabel = trimmed.match(/^subgraph\s+(\S+)\s*\{$/);
    if (subgraphWithoutLabel) {
      const name = subgraphWithoutLabel[1];
      const indent = line.slice(0, line.indexOf(trimmed));
      result.push(`${indent}${name}: "${name}" {`);
      continue;
    }

    if (trimmed.trim() === "end") {
      continue;
    }

    const graphDir = trimmed.match(/^graph\s+(TD|LR|RL|BT)$/);
    if (graphDir) {
      const indent = line.slice(0, line.indexOf(trimmed));
      result.push(`${indent}direction: right`);
      continue;
    }

    result.push(line);
  }

  // 4. Brace balancer: auto-close unclosed blocks
  const joined = result.join("\n");
  let open = 0;
  let match: RegExpExecArray | null;
  const re = /\{|\}/g;
  while ((match = re.exec(joined)) !== null) {
    if (match[0] === "{") open++;
    else open--;
  }
  if (open > 0) {
    return joined + "\n" + "}".repeat(open);
  }

  return joined;
}
