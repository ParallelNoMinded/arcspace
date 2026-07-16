import { PositionedNode } from "../../utils/layout";
import { detectBoundaryType } from "./svg-utils";

interface SVGContainersProps {
  layoutNodes: (PositionedNode & { technology?: string; shape?: string })[];
  isProductView: boolean;
}

function renderContainer(
  container: PositionedNode & { technology?: string; shape?: string },
  layoutNodes: SVGContainersProps["layoutNodes"],
  productView: boolean,
): React.ReactNode {
  const children = container.children || [];
  const allChildIds = new Set<string>();

  function collectChildIds(nodes: (typeof children)[0][]) {
    for (const c of nodes) {
      allChildIds.add(c.id);
      if (c.children && c.children.length > 0) collectChildIds(c.children);
    }
  }
  collectChildIds(children);

  const childPositions: { x: number; y: number }[] = [];
  for (const c of layoutNodes) {
    if (allChildIds.has(c.id)) {
      childPositions.push({ x: c.x ?? 0, y: c.y ?? 0 });
    }
  }
  if (childPositions.length === 0) return null;

  const minX = Math.min(...childPositions.map((p) => p.x - 80));
  const maxX = Math.max(...childPositions.map((p) => p.x + 80));
  const minY = Math.min(...childPositions.map((p) => p.y - 30));
  const maxY = Math.max(...childPositions.map((p) => p.y + 30));
  const pad = 50;
  const cx = (minX + maxX) / 2;
  const cy = (minY + maxY) / 2;
  const cw = maxX - minX + pad * 2;
  const ch = maxY - minY + pad * 2;

  const boundaryType = detectBoundaryType(container.label);

  let fillClass = 'svg-container-fill';
  let strokeClass = 'svg-container-stroke';
  let strokeWidth = 1.5;
  let dashArray = '6 3';
  let textColor = 'var(--text-secondary)';

  if (boundaryType === 'k8s') {
    fillClass = productView ? 'fill-blue-50/40' : 'fill-[#0c1929]/70';
    strokeClass = productView ? 'stroke-blue-400' : 'stroke-blue-700/60';
    strokeWidth = 2;
    dashArray = 'none';
    textColor = productView ? '#1e40af' : '#93c5fd';
  } else if (boundaryType === 'monitoring') {
    fillClass = productView ? 'fill-emerald-50/40' : 'fill-[#0a1f18]/70';
    strokeClass = productView ? 'stroke-emerald-400' : 'stroke-emerald-700/60';
    strokeWidth = 2;
    dashArray = '8 4';
    textColor = productView ? '#065f46' : '#6ee7b7';
  } else if (boundaryType === 'vm') {
    fillClass = productView ? 'fill-orange-50/40' : 'fill-[#1f140a]/70';
    strokeClass = productView ? 'stroke-orange-400' : 'stroke-orange-700/60';
    strokeWidth = 2;
    dashArray = '4 4';
    textColor = productView ? '#9a3412' : '#fdba74';
  }

  const headerH = 24;

  const nestedContainers = layoutNodes
    .filter((n) => n.children && n.children.length > 0 && allChildIds.has(n.id))
    .map((nc) => renderContainer(nc, layoutNodes, productView));

  return (
    <g key={`container-${container.id}`}>
      <rect
        x={cx - cw / 2}
        y={cy - ch / 2}
        width={cw}
        height={ch}
        rx={8}
        className={`${fillClass} ${strokeClass}`}
        strokeWidth={strokeWidth}
        strokeDasharray={dashArray}
      />
      <rect
        x={cx - cw / 2}
        y={cy - ch / 2}
        width={cw}
        height={headerH}
        rx={8}
        fill="var(--svg-container-header)"
        style={{ opacity: 0.9 }}
      />
      <rect
        x={cx - cw / 2}
        y={cy - ch / 2 + headerH - 1}
        width={cw}
        height={1}
        fill="var(--border-color)"
      />
      <text
        x={cx - cw / 2 + 12}
        y={cy - ch / 2 + headerH / 2 + 1}
        textAnchor="start"
        dominantBaseline="middle"
        className="text-[10px] font-sans font-bold select-none uppercase tracking-wider"
        fill={textColor}
      >
        {container.label}
      </text>
      {nestedContainers}
    </g>
  );
}

export function SVGContainers({ layoutNodes, isProductView }: SVGContainersProps) {
  return (
    <>
      {layoutNodes
        .filter((n) => n.children && n.children.length > 0 && !n.parentId)
        .map((container) => renderContainer(container, layoutNodes, isProductView))}
    </>
  );
}
