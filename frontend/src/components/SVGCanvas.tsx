import React, { useState, useEffect, useCallback } from "react";
import { HelpCircle, X, ZoomIn, ZoomOut, Download, RefreshCw } from "lucide-react";
import { ParsedEdge } from "../utils/d2Parser";
import { PositionedNode } from "../utils/layout";
import { NormItem } from "../types";
import { RegenerateModal } from "./RegenerateModal";
import { sanitizeSvg } from "../utils/sanitize";
import { SVGContainers } from "./svg/SVGContainers";
import { SVGEdges } from "./svg/SVGEdges";
import { SVGNodes } from "./svg/SVGNodes";

interface SVGCanvasProps {
  layoutNodes: (PositionedNode & { technology?: string; shape?: string })[];
  nodesLookup: { [id: string]: PositionedNode };
  parsedGraphEdges: ParsedEdge[];
  isProductView: boolean;
  draggingNodeId: string | null;
  selectedNormId: string;
  activeSelectedNorm: NormItem;
  showHelp: boolean;
  svgContainerRef: React.RefObject<SVGSVGElement | null>;
  onNodeMouseDown: (nodeId: string, e: React.MouseEvent<SVGGElement>, node: { x: number; y: number }) => void;
  onSVGMouseMove: (e: React.MouseEvent<SVGSVGElement>) => void;
  onSVGMouseUpOrLeave: () => void;
  onSelectNode: (technology: string) => void;
  onToggleHelp: () => void;
  onCloseHelp: () => void;
  backendSvg: string;
  onRegenerateFeedback?: (feedback: string) => void;
  isRegenerating?: boolean;
}

export function SVGCanvas({
  layoutNodes,
  nodesLookup,
  parsedGraphEdges,
  isProductView,
  draggingNodeId,
  selectedNormId,
  activeSelectedNorm,
  showHelp,
  svgContainerRef,
  onNodeMouseDown,
  onSVGMouseMove,
  onSVGMouseUpOrLeave,
  onSelectNode,
  onToggleHelp,
  onCloseHelp,
  backendSvg,
  onRegenerateFeedback,
  isRegenerating = false,
}: SVGCanvasProps) {
  const [zoom, setZoom] = useState(1);
  const [useBackendSvg, setUseBackendSvg] = useState(false);
  const [showRegenerate, setShowRegenerate] = useState(false);

  useEffect(() => {
    setUseBackendSvg(!!backendSvg && backendSvg.trim().length > 0);
  }, [backendSvg]);

  const handleWheel = useCallback((e: WheelEvent) => {
    e.preventDefault();
    setZoom((z) => Math.max(0.3, Math.min(3, z + e.deltaY * 0.002)));
  }, []);

  useEffect(() => {
    const el = svgContainerRef.current;
    if (!el) return;
    el.addEventListener("wheel", handleWheel, { passive: false });
    return () => el.removeEventListener("wheel", handleWheel);
  }, [svgContainerRef, handleWheel]);

  const nodesWithPos = layoutNodes.filter((n) => n.x !== undefined && n.y !== undefined);
  let vbMinX = 0, vbMinY = 0, vbW = 800, vbH = 360;
  if (nodesWithPos.length > 0) {
    const allX = nodesWithPos.map((n) => n.x);
    const allY = nodesWithPos.map((n) => n.y);
    const childrenPadding = layoutNodes
      .filter((n) => n.children && n.children.length > 0)
      .flatMap((n) => (n.children || []).map((c) => [c.x ?? 0, c.y ?? 0] as const))
      .flat();
    if (childrenPadding.length > 0) {
      for (let i = 0; i < childrenPadding.length; i += 2) {
        allX.push(childrenPadding[i]);
        allY.push(childrenPadding[i + 1]);
      }
    }
    vbMinX = Math.min(...allX) - 120;
    vbMinY = Math.min(...allY) - 80;
    const vbMaxX = Math.max(...allX) + 120;
    const vbMaxY = Math.max(...allY) + 80;
    vbW = Math.max(vbMaxX - vbMinX, 400);
    vbH = Math.max(vbMaxY - vbMinY, 300);
  }
  const cx = vbMinX + vbW / 2;
  const cy = vbMinY + vbH / 2;
  const inv = 1 / zoom;
  const viewBox = `${cx - (vbW * inv) / 2} ${cy - (vbH * inv) / 2} ${vbW * inv} ${vbH * inv}`;

  const exportSvg = useCallback(() => {
    let svgEl: Element | null = null;
    if (useBackendSvg) {
      const container = document.getElementById('svg_backend_container');
      svgEl = container ? container.querySelector('svg') : null;
    } else {
      svgEl = document.getElementById('svg_canvas');
    }
    if (!svgEl) return;
    const svgData = new XMLSerializer().serializeToString(svgEl);
    const blob = new Blob([svgData], { type: 'image/svg+xml;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = 'diagram.svg';
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);
  }, []);

  const exportPng = useCallback(async () => {
    let svgEl: Element | null = null;
    if (useBackendSvg) {
      const container = document.getElementById('svg_backend_container');
      svgEl = container ? container.querySelector('svg') : null;
    } else {
      svgEl = document.getElementById('svg_canvas');
    }
    if (!svgEl) return;
    const svgData = new XMLSerializer().serializeToString(svgEl);
    const img = new Image();
    const blob = new Blob([svgData], { type: 'image/svg+xml;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    img.src = url;
    try {
      await img.decode();
      const canvas = document.createElement('canvas');
      canvas.width = img.naturalWidth * 2;
      canvas.height = img.naturalHeight * 2;
      const ctx = canvas.getContext('2d')!;
      ctx.scale(2, 2);
      ctx.drawImage(img, 0, 0);
      canvas.toBlob((b) => {
        if (!b) return;
        const pngUrl = URL.createObjectURL(b);
        const a = document.createElement('a');
        a.href = pngUrl;
        a.download = 'diagram.png';
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(pngUrl);
      }, 'image/png');
    } catch (err) {
      console.warn("PNG export failed, falling back to SVG", err);
      exportSvg();
    }
    URL.revokeObjectURL(url);
    }, [exportSvg, useBackendSvg]);

  return (
    <div className="flex-1 flex flex-col relative bg-[var(--svg-global-bg)] min-h-[300px]">
      <div
        className="absolute inset-0"
        style={{
          backgroundColor: "color-mix(in srgb, var(--svg-global-bg) 60%, transparent)",
          backgroundImage: "radial-gradient(var(--border-color) 0.75px, transparent 0.75px)",
          backgroundSize: "16px 16px",
        }}
      ></div>

      <div className="h-7 bg-panel/90 border-b border-panel flex justify-between items-center px-4 z-10">
        <span className="text-[9px] font-mono text-secondary">
          ПОТОКОВЫЙ SVG ВЕРИФИКАТОР (ПЕРЕТАСКИВАЙТЕ УЗЛЫ МЫШКОЙ):
        </span>
        <div className="flex items-center gap-2">
          <div className="flex items-center gap-1 mr-2">
            <button onClick={() => setZoom((z) => Math.max(0.3, z * 0.8))} className="text-muted hover:text-primary p-0.5">
              <ZoomOut className="w-3 h-3" />
            </button>
            <span className="text-[9px] font-mono text-muted w-8 text-center">{Math.round(zoom * 100)}%</span>
            <button onClick={() => setZoom((z) => Math.min(3, z * 1.25))} className="text-muted hover:text-primary p-0.5">
              <ZoomIn className="w-3 h-3" />
            </button>
          </div>
          <button
            onClick={exportSvg}
            title="Экспорт SVG"
            className="text-muted hover:text-accent p-0.5 transition-colors"
          >
            <Download className="w-3 h-3" />
          </button>
          <button
            onClick={exportPng}
            title="Экспорт PNG"
            className="text-[9px] text-muted hover:text-accent font-mono transition-colors px-1.5 py-0.5 border border-subtle rounded"
          >
            PNG
          </button>
          {onRegenerateFeedback && (
            <button
              onClick={() => setShowRegenerate(true)}
              title="Перегенерировать схему"
              className="text-[9px] text-muted hover:text-accent font-mono transition-colors px-1.5 py-0.5 border border-subtle rounded flex items-center gap-1"
            >
              <RefreshCw className="w-2.5 h-2.5" />
              Regen
            </button>
          )}
          <button
            onClick={onToggleHelp}
            className="text-[10px] text-muted hover:text-primary flex items-center gap-1 font-mono transition-colors"
          >
            <HelpCircle className="w-3 h-3" /> Справка
          </button>
          <div className="w-2 h-2 rounded-full bg-green-400 animate-pulse"></div>
          <span className="text-[9px] font-mono text-muted uppercase">
            {useBackendSvg ? "Backend ELK-Engine" : "Client Parser (Fallback)"}
          </span>
        </div>
      </div>

      <div className="flex-1 relative flex items-center justify-center p-3 overflow-hidden">
        {useBackendSvg ? (
          <div
            id="svg_backend_container"
            className="w-full h-full min-h-[500px] overflow-auto select-none transition-all duration-300 rounded-lg bg-[var(--bg-canvas)] shadow-inner"
            dangerouslySetInnerHTML={{ __html: sanitizeSvg(backendSvg) }}
          />
        ) : layoutNodes.length === 0 ? (
          <div className="text-center z-10 py-10">
            <p className="text-xs text-secondary">
              Нет распознанных узлов. Напишите спецификацию в D2-редакторе.
            </p>
          </div>
        ) : (
          <svg
            ref={svgContainerRef}
            id="svg_canvas"
            viewBox={viewBox}
            width={vbW}
            height={vbH}
            className="w-full h-full min-h-[500px] select-none transition-all duration-300 rounded-lg bg-[var(--bg-canvas)]"
            onMouseMove={onSVGMouseMove}
            onMouseUp={onSVGMouseUpOrLeave}
            onMouseLeave={onSVGMouseUpOrLeave}
          >
            <defs>
              <marker
                id="arrow-dark"
                viewBox="0 0 10 10"
                refX="22"
                refY="5"
                markerWidth="6"
                markerHeight="6"
                orient="auto-start-reverse"
              >
                <path d="M 0 1 L 10 5 L 0 9 z" fill="#0ea5e9" />
              </marker>
              <marker
                id="arrow-light"
                viewBox="0 0 10 10"
                refX="22"
                refY="5"
                markerWidth="6"
                markerHeight="6"
                orient="auto-start-reverse"
              >
                <path d="M 0 1 L 10 5 L 0 9 z" fill="#475569" />
              </marker>
            </defs>

            <SVGEdges
              parsedGraphEdges={parsedGraphEdges}
              nodesLookup={nodesLookup}
              isProductView={isProductView}
              activeSelectedNorm={activeSelectedNorm}
            />

            <SVGContainers
              layoutNodes={layoutNodes}
              isProductView={isProductView}
            />

            <SVGNodes
              layoutNodes={layoutNodes}
              selectedNormId={selectedNormId}
              draggingNodeId={draggingNodeId}
              isProductView={isProductView}
              onNodeMouseDown={onNodeMouseDown}
              onSelectNode={onSelectNode}
            />
          </svg>
        )}
      </div>

      {showHelp && (
        <div className="absolute inset-x-0 bottom-0 bg-[var(--svg-help-bg)] border-t border-panel p-4 z-20 font-mono text-xs text-secondary">
          <div className="flex justify-between items-center mb-2">
            <span className="text-cyan-400 font-bold">
              Справка по синтаксису D2:
            </span>
            <button onClick={onCloseHelp} className="hover:text-white">
              <X className="w-4 h-4" />
            </button>
          </div>
          <p className="mb-2 leading-relaxed">
            Вы можете добавлять узлы и связи. Чтобы система рассчитала WBS-проект
            для узла, добавьте свойство{" "}
            <code className="text-teal-400">technology: "ID"</code>.
          </p>
          <pre className="p-2 bg-[var(--svg-help-bg)] rounded border border-panel text-[10px] leading-relaxed">
{`db_node: Хранилище PostgreSQL {
  shape: cylinder
  technology: "SEC-OP-08"
}`}
          </pre>
        </div>
      )}

      <RegenerateModal
        open={showRegenerate}
        onClose={() => setShowRegenerate(false)}
        onRegenerate={(feedback) => {
          setShowRegenerate(false);
          onRegenerateFeedback?.(feedback);
        }}
        isRegenerating={isRegenerating ?? false}
      />
    </div>
  );
}
