import { PositionedNode } from "../../utils/layout";
import { splitLabel } from "./svg-utils";

type ExtendedNode = PositionedNode & { technology?: string; shape?: string };

interface SVGNodesProps {
  layoutNodes: ExtendedNode[];
  selectedNormId: string;
  draggingNodeId: string | null;
  isProductView: boolean;
  onNodeMouseDown: (nodeId: string, e: React.MouseEvent<SVGGElement>, node: { x: number; y: number }) => void;
  onSelectNode: (technology: string) => void;
}

export function SVGNodes({
  layoutNodes, selectedNormId, draggingNodeId,
  isProductView, onNodeMouseDown, onSelectNode,
}: SVGNodesProps) {
  return (
    <>
      {layoutNodes.map((node) => {
        const isSelected =
          selectedNormId && node.technology === selectedNormId;
        const isSec = node.technology?.startsWith("SEC-OP");
        const isRag = node.technology?.startsWith("RAG-OP");
        const isRisk = node.technology === "RISK" || node.technology === "risk";
        const isDragging = draggingNodeId === node.id;

        let containerBg = "svg-node-fill";
        let strokeBorderColor = "var(--svg-node-stroke)";
        let textFill = "var(--svg-node-text)";

        if (isRisk) {
          containerBg = "fill-[#2d0f0f]";
          strokeBorderColor = "#ef4444";
          textFill = "#fca5a5";
        } else if (isSelected) {
          if (isProductView) {
            containerBg = "fill-teal-50";
            strokeBorderColor = "#0f766e";
          } else {
            containerBg = "fill-[#0f1d3a]";
            strokeBorderColor = "#06b6d4";
          }
        } else if (!isProductView) {
          if (isSec) strokeBorderColor = "#1e2c60";
          if (isRag) strokeBorderColor = "#103c30";
        }

        return (
          <g
            key={node.id}
            transform={`translate(${node.x},${node.y})`}
            onMouseDown={(e) => onNodeMouseDown(node.id, e, node)}
            className={`cursor-move group transition-all duration-150 ${isDragging ? "scale-105 opacity-90" : ""}`}
            onClick={() => {
              if (node.technology) {
                onSelectNode(node.technology);
              }
            }}
          >
            {isSelected && !isProductView && (
              <circle
                r={45}
                className="fill-cyan-500/10 filter blur-md animate-pulse"
              />
            )}

            {node.shape === "person" ? (
              <path
                d="M -23 15 L -23 12 C -23 6, -15 3, 0 3 C 15 3, 23 6, 23 12 L 23 15 Z M 0 -15 C -8 -15, -8 -3, 0 -3 C 8 -3, 8 -15, 0 -15 Z"
                className={`${containerBg} stroke-2 transition-colors duration-350`}
                stroke={strokeBorderColor}
              />
            ) : node.shape === "cylinder" ? (
              <g>
                <path
                  d="M -30,-15 L -30,15 A 30,10 0 0,0 30,15 L 30,-15 A 30,10 0 0,0 -30,-15 Z"
                  className={`${containerBg} stroke-2 transition-colors duration-350`}
                  stroke={strokeBorderColor}
                />
                <ellipse
                  cx={0}
                  cy={-15}
                  rx={30}
                  ry={10}
                  className="fill-[var(--bg-elevated)] stroke-2 transition-colors"
                  stroke={strokeBorderColor}
                />
              </g>
            ) : node.shape === "hexagon" || isRisk ? (
              <g>
                <polygon
                  points={(() => {
                    const r = 30;
                    const pts = [];
                    for (let i = 0; i < 6; i++) {
                      const a = (Math.PI / 3) * i - Math.PI / 6;
                      pts.push(`${(r * Math.cos(a)).toFixed(1)},${(r * Math.sin(a)).toFixed(1)}`);
                    }
                    return pts.join(" ");
                  })()}
                  className={`${isProductView ? "fill-orange-50" : "fill-[#2d0f0f]"} stroke-2 transition-colors duration-350`}
                  stroke={isProductView ? "#dc2626" : "#ef4444"}
                />
              </g>
            ) : (
              <rect
                x={-60}
                y={-22}
                width={120}
                height={44}
                rx={node.shape === "oval" ? 22 : 6}
                className={`${containerBg} stroke-2 transition-colors duration-350`}
                stroke={strokeBorderColor}
              />
            )}

            {(() => {
              const lines = splitLabel(node.label);
              const baseY = node.shape === "person" ? 26 : node.shape === "cylinder" ? 4 : 2;
              const lineH = 11;
              const startY = baseY - ((lines.length - 1) * lineH) / 2;
              return (
                <text
                  textAnchor="middle"
                  className="text-[10px] font-sans pointer-events-none font-bold select-none"
                  fill={textFill}
                >
                  {lines.map((ln, li) => (
                    <tspan key={li} x={0} dy={li === 0 ? startY : lineH}>
                      {ln.toUpperCase()}
                    </tspan>
                  ))}
                </text>
              );
            })()}

            {node.technology && !isProductView && (
              <g
                transform={`translate(0, ${node.shape === "person" ? -25 : node.shape === "cylinder" ? -28 : node.shape === "hexagon" || isRisk ? -36 : -22})`}
              >
                <rect
                  x={-28}
                  y={-7}
                  width={56}
                  height={13}
                  rx={4}
                  className={`stroke-[1px] ${isRisk ? "fill-red-950/90 stroke-red-500/40" : isSec ? "fill-blue-950/90 stroke-blue-500/40" : "fill-emerald-950/90 stroke-emerald-500/40"}`}
                />
                <text
                  className="text-[8px] font-mono text-center font-bold"
                  textAnchor="middle"
                  y={2}
                  fill={isRisk ? "#ef4444" : isSec ? "#60a5fa" : "#34d399"}
                >
                  {isRisk ? "RISK" : node.technology}
                </text>
              </g>
            )}
          </g>
        );
      })}
    </>
  );
}
