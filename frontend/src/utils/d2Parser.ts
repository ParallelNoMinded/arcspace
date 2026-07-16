export interface ParsedNode {
  id: string;
  label: string;
  technology?: string;
  shape?: string;
  parentId: string | null;
  children: ParsedNode[];
  x?: number;
  y?: number;
}

export type EdgeDirection = 'ltr' | 'rtl' | 'both' | 'none';

export interface ParsedEdge {
  from: string;
  to: string;
  label?: string;
  direction?: EdgeDirection;
}

export interface ParseResult {
  nodes: ParsedNode[];
  edges: ParsedEdge[];
}

const NODE_ID = "[a-zA-Z0-9_.\\/-]+";
const D2_DIRECTIVES = new Set([
  "direction", "shape", "style", "stroke", "fill", "opacity",
  "font-size", "font-color", "bold", "italic", "underline",
  "near", "top", "bottom", "left", "right", "width", "height",
  "border-radius", "shadow", "3d", "multiple", "tooltip", "link",
  "icon", "class", "classes", "constraint", "grid", "columns",
  "rows", "gap", "padding", "label", "font", "animated",
]);

function buildTree(nodesMap: Map<string, ParsedNode>): ParsedNode[] {
  const roots: ParsedNode[] = [];
  const visited = new Set<string>();

  function walk(id: string): ParsedNode {
    if (visited.has(id)) return nodesMap.get(id)!;
    visited.add(id);
    const node = nodesMap.get(id)!;
    for (const child of node.children) {
      if (child.parentId === id) {
        walk(child.id);
      }
    }
    return node;
  }

  for (const node of nodesMap.values()) {
    if (!node.parentId) {
      roots.push(walk(node.id));
    } else {
      const parent = nodesMap.get(node.parentId);
      if (parent && !parent.children.includes(node)) {
        parent.children.push(node);
      }
    }
  }
  return roots;
}

export const customParseD2 = (codeStr: string): ParseResult => {
  const nodesMap = new Map<string, ParsedNode>();
  const edgesList: ParsedEdge[] = [];

  const lines = codeStr.split("\n");
  const blockStack: string[] = [];

  const knownPropRe = new RegExp(`^(${NODE_ID})\\.(technology|shape)\\s*:\\s*(.+)$`);
  const blockDefRe = new RegExp(`^(${NODE_ID})\\s*:\\s*([^{]+)\\{$`);
  const blockDefNoOpenRe = new RegExp(`^(${NODE_ID})\\s*:\\s*([^{]+)$`);
  const connRe = new RegExp(`^(${NODE_ID})\\s*(<-|->|<->|--)\\s*(${NODE_ID})(?:\\s*:\\s*(.+))?$`);
  const nestedRe = /^(technology|shape)\s*:\s*(.+)$/;

  function getOrCreateNode(id: string): ParsedNode {
    if (!nodesMap.has(id)) {
      const parentId = blockStack.length > 0 ? blockStack[blockStack.length - 1] : null;
      nodesMap.set(id, { id, label: id, parentId, children: [] });
    }
    return nodesMap.get(id)!;
  }

  lines.forEach((line) => {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("#")) return;

    if (trimmed === "}") {
      if (blockStack.length > 0) blockStack.pop();
      return;
    }

    if (trimmed.includes("{") && !trimmed.startsWith("}")) {
      const blockDefMatch = trimmed.match(blockDefRe);
      if (blockDefMatch) {
        const id = blockDefMatch[1];
        const lbl = blockDefMatch[2].replace(/^["']|["']$/g, "").trim();
        const node = getOrCreateNode(id);
        node.label = lbl;
        blockStack.push(id);
        return;
      }

      const braceIdx = trimmed.indexOf("{");
      const closeIdx = trimmed.lastIndexOf("}");
      if (braceIdx > 0 && closeIdx > braceIdx) {
        const beforeBrace = trimmed.substring(0, braceIdx).trim();
        const inlineContent = trimmed.substring(braceIdx + 1, closeIdx).trim();
        const colonIdx = beforeBrace.indexOf(":");
        if (colonIdx > 0) {
          const id = beforeBrace.substring(0, colonIdx).trim();
          const lbl = beforeBrace.substring(colonIdx + 1).trim().replace(/^["']|["']$/g, "");
          const node = getOrCreateNode(id);
          node.label = lbl;
          const props = inlineContent.split(";");
          for (const prop of props) {
            const propTrimmed = prop.trim();
            if (!propTrimmed) continue;
            const propMatch = propTrimmed.match(nestedRe);
            if (propMatch) {
              const key = propMatch[1] as "technology" | "shape";
              const val = propMatch[2].replace(/^["']|["']$/g, "").trim();
              if (key === "technology") node.technology = val;
              else if (key === "shape") node.shape = val;
            }
          }
        }
        return;
      }
    }

    if (trimmed.includes("->") || trimmed.includes("<-") || trimmed.includes("<->") || trimmed.includes("--")) {
      const connMatch = trimmed.match(connRe);
      if (connMatch) {
        const fromId = connMatch[1];
        const arrow = connMatch[2];
        const toId = connMatch[3];
        let edgeLabel = connMatch[4] || "";
        edgeLabel = edgeLabel.replace(/^["']|["']$/g, "").trim();
        const direction = arrow === "->" ? "ltr" as const
          : arrow === "<-" ? "rtl" as const
          : arrow === "<->" ? "both" as const
          : "none";
        edgesList.push({ from: fromId, to: toId, label: edgeLabel, direction });
        getOrCreateNode(fromId);
        getOrCreateNode(toId);
      }
      return;
    }

    const inlinePropMatch = trimmed.match(knownPropRe);
    if (inlinePropMatch) {
      const nId = inlinePropMatch[1];
      const key = inlinePropMatch[2] as "technology" | "shape";
      const val = inlinePropMatch[3].replace(/^["']|["']$/g, "").trim();
      const node = getOrCreateNode(nId);
      if (key === "technology") node.technology = val;
      else if (key === "shape") node.shape = val;
      return;
    }

    if (blockStack.length > 0 && !trimmed.includes("{")) {
      const nestedMatch = trimmed.match(nestedRe);
      if (nestedMatch) {
        const key = nestedMatch[1];
        const val = nestedMatch[2].replace(/^["']|["']$/g, "").trim();
        const currentId = blockStack[blockStack.length - 1];
        const node = getOrCreateNode(currentId);
        if (key === "technology") node.technology = val;
        else if (key === "shape") node.shape = val;
        return;
      }
    }

    if (!trimmed.includes("{")) {
      const simpleDefMatch = trimmed.match(blockDefNoOpenRe);
      if (simpleDefMatch) {
        const id = simpleDefMatch[1];
        const lbl = simpleDefMatch[2].replace(/^["']|["']$/g, "").trim();
        if (D2_DIRECTIVES.has(id)) return;
        const node = getOrCreateNode(id);
        node.label = lbl;
        return;
      }
    }

    const dirCheck = /^[a-zA-Z]/.test(trimmed);
    if (dirCheck && /^[a-zA-Z0-9_.\s-]+:/.test(trimmed) && !trimmed.includes("{")) {
      const parts = trimmed.split(":");
      const id = parts[0].trim();
      if (D2_DIRECTIVES.has(id)) return;
      if (parts.length >= 2 && id.match(new RegExp(`^${NODE_ID}$`))) {
        const lbl = parts.slice(1).join(":").replace(/^["']|["']$/g, "").trim();
        getOrCreateNode(id).label = lbl;
      }
    }
  });

  const roots = buildTree(nodesMap);

  return {
    nodes: roots,
    edges: edgesList,
  };
};

export function flattenTree(nodes: ParsedNode[]): ParsedNode[] {
  const result: ParsedNode[] = [];
  function walk(list: ParsedNode[]) {
    for (const n of list) {
      result.push(n);
      if (n.children.length > 0) walk(n.children);
    }
  }
  walk(nodes);
  return result;
}
