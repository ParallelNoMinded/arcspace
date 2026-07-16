import { ParsedNode, ParsedEdge } from "./d2Parser";

export interface PositionedNode extends ParsedNode {
  x: number;
  y: number;
}

export interface LayoutInput {
  nodes: ParsedNode[];
  edges: ParsedEdge[];
}

function assignLayers(
  nodes: ParsedNode[],
  edges: ParsedEdge[]
): { [id: string]: number } {
  const layers: { [id: string]: number } = {};
  nodes.forEach((n) => {
    layers[n.id] = 0;
  });

  for (let p = 0; p < 5; p++) {
    edges.forEach((edge) => {
      if (layers[edge.to] !== undefined && layers[edge.from] !== undefined) {
        if (layers[edge.to] <= layers[edge.from]) {
          layers[edge.to] = layers[edge.from] + 1;
        }
      }
    });
  }

  return layers;
}

function layoutNodesInArea(
  nodes: ParsedNode[],
  edges: ParsedEdge[],
  originX: number,
  originY: number,
  areaWidth: number,
  areaHeight: number
): PositionedNode[] {
  if (nodes.length === 0) return [];
  if (nodes.length === 1) {
    return [{ ...nodes[0], x: originX + areaWidth / 2, y: originY + areaHeight / 2 }];
  }

  const layers = assignLayers(nodes, edges);

  const columns: { [col: number]: string[] } = {};
  nodes.forEach((n) => {
    const colIdx = layers[n.id] || 0;
    if (!columns[colIdx]) columns[colIdx] = [];
    columns[colIdx].push(n.id);
  });

  const activeCols = Object.keys(columns).map(Number).sort((a, b) => a - b);
  const maxCols = activeCols.length;

  return nodes.map((node) => {
    const colIdx = layers[node.id] || 0;
    const nodesInCol = columns[colIdx] || [];
    const nodeIndex = nodesInCol.indexOf(node.id);
    const xGap = areaWidth / Math.max(1, maxCols);
    const x = originX + colIdx * xGap + (maxCols === 1 ? areaWidth / 2 - 40 : xGap / 2 - 60);
    const yGap = areaHeight / (nodesInCol.length + 1);
    const y = originY + (nodeIndex + 1) * yGap;
    return { ...node, x, y };
  });
}

export const getLayoutCoordList = (
  nodes: ParsedNode[],
  edges: ParsedEdge[],
  nodePositions: { [nodeId: string]: { x: number; y: number } }
): PositionedNode[] => {
  const rootNodes = nodes.filter((n) => !n.parentId);
  if (rootNodes.length === 0) return nodes.map((n) => ({ ...n, x: 0, y: 0 }));

  const processed = new Map<string, PositionedNode>();

  function layoutContainer(
    containerNode: ParsedNode,
    _containerEdges: ParsedEdge[],
    cx: number,
    cy: number,
    cw: number,
    ch: number
  ): void {
    if (containerNode.children && containerNode.children.length > 0) {
      const childIds = new Set(containerNode.children.map((c) => c.id));
      const childEdges = edges.filter((e) => childIds.has(e.from) && childIds.has(e.to));

      const childAreaW = Math.max(cw - 100, 120);
      const childAreaH = Math.max(ch - 80, 80);
      const childOriginX = cx - childAreaW / 2;
      const childOriginY = cy - childAreaH / 2 + 20;

      const childPositions = layoutNodesInArea(
        containerNode.children,
        childEdges,
        childOriginX,
        childOriginY,
        childAreaW,
        childAreaH
      );

      for (const cp of childPositions) {
        processed.set(cp.id, cp);
      }

      let minX = Infinity, maxX = -Infinity, minY = Infinity, maxY = -Infinity;
      for (const cp of childPositions) {
        if (cp.x < minX) minX = cp.x;
        if (cp.x > maxX) maxX = cp.x;
        if (cp.y < minY) minY = cp.y;
        if (cp.y > maxY) maxY = cp.y;
      }

      const containerX = (minX + maxX) / 2;
      const containerY = (minY + maxY) / 2;

      processed.set(containerNode.id, {
        ...containerNode,
        x: containerX,
        y: containerY,
      });
    } else {
      processed.set(containerNode.id, {
        ...containerNode,
        x: cx,
        y: cy,
      });
    }
  }

  const rootPositions = layoutNodesInArea(rootNodes, edges, 70, 40, 720, 280);

  for (const rn of rootPositions) {
    if (rn.children && rn.children.length > 0) {
      layoutContainer(rn, edges, rn.x, rn.y, 260, 160);
    } else {
      processed.set(rn.id, rn);
    }
  }

  const result = nodes.map((n) => {
    if (nodePositions[n.id]) {
      return { ...n, x: nodePositions[n.id].x, y: nodePositions[n.id].y };
    }
    const p = processed.get(n.id);
    if (p) return p;
    return { ...n, x: 0, y: 0 };
  });

  return result;
};
