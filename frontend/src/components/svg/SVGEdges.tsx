import { ParsedEdge } from "../../utils/d2Parser";
import { PositionedNode } from "../../utils/layout";
import { NormItem } from "../../types";

interface SVGEdgesProps {
  parsedGraphEdges: ParsedEdge[];
  nodesLookup: { [id: string]: PositionedNode };
  isProductView: boolean;
  activeSelectedNorm: NormItem;
}

export function SVGEdges({ parsedGraphEdges, nodesLookup, isProductView, activeSelectedNorm }: SVGEdgesProps) {
  return (
    <>
      {parsedGraphEdges.map((edge, idx) => {
        const src = nodesLookup[edge.from];
        const tgt = nodesLookup[edge.to];
        if (!src || !tgt) return null;

        const dx = tgt.x - src.x;
        const dy = tgt.y - src.y;
        const cx1 = src.x + dx * 0.5;
        const cy1 = src.y;
        const cx2 = src.x + dx * 0.5;
        const cy2 = tgt.y;

        const midX = src.x + dx * 0.5;
        const midY = src.y + dy * 0.5 - 10;

        const isStraight = edge.direction === "none";
        const showStart = edge.direction === "rtl" || edge.direction === "both";
        const showEnd = edge.direction === "ltr" || edge.direction === "both";

        const strokeColor = "var(--svg-edge-stroke)";
        const activeStroke = isProductView ? "#0f766e" : "#06b6d4";

        const markerId = isProductView ? "arrow-light" : "arrow-dark";

        const isSelectedConnection =
          (activeSelectedNorm.id &&
            nodesLookup[edge.from]?.technology ===
              activeSelectedNorm.id) ||
          (activeSelectedNorm.id &&
            nodesLookup[edge.to]?.technology === activeSelectedNorm.id);

        return (
          <g key={idx} className="transition-all duration-300">
            <path
              d={isStraight
                ? `M ${src.x} ${src.y} L ${tgt.x} ${tgt.y}`
                : `M ${src.x} ${src.y} C ${cx1} ${cy1}, ${cx2} ${cy2}, ${tgt.x} ${tgt.y}`
              }
              fill="none"
              stroke={isSelectedConnection ? activeStroke : strokeColor}
              strokeWidth={isSelectedConnection ? 3 : 1.5}
              strokeDasharray={
                isSelectedConnection
                  ? "none"
                  : isProductView
                    ? "none"
                    : "5, 5"
              }
              className={isSelectedConnection ? "animate-pulse" : ""}
              markerStart={showStart ? `url(#${markerId})` : undefined}
              markerEnd={showEnd ? `url(#${markerId})` : undefined}
            />

            {edge.label && (
              <g transform={`translate(${midX},${midY})`}>
                <rect
                  className="svg-edge-label-bg"
                  x={-70}
                  y={-9}
                  width={140}
                  height={16}
                  rx={3}
                />
                <text
                  className="text-[8.5px] font-mono text-center select-none"
                  fill={isProductView ? "var(--text-secondary)" : "var(--accent)"}
                  textAnchor="middle"
                  y={2}
                >
                  {edge.label}
                </text>
              </g>
            )}
          </g>
        );
      })}
    </>
  );
}
