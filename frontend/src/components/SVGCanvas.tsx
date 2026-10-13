import { useState, useEffect, useCallback, useRef } from "react";
import { HelpCircle, X, ZoomIn, ZoomOut, RefreshCw, LoaderCircle } from "lucide-react";
import { C4Tab } from "../types";
import { RegenerateModal } from "./RegenerateModal";
import type { ModelChoice } from "../domain/modelPick";
import { NodeEditModal } from "./NodeEditModal";
import { EdgeEditModal } from "./EdgeEditModal";
import { sanitizeSvg } from "../utils/sanitize";

interface SVGCanvasProps {
  backendSvg: string;
  renderError?: string | null;
  onRegenerateFeedback?: (feedback: string, fresh?: boolean, choice?: ModelChoice) => void;
  onRegenerateTab?: (tab: C4Tab, feedback?: string, fresh?: boolean, choice?: ModelChoice) => void;
  onRollbackTab?: (tab: C4Tab) => void;
  canRollback?: boolean;
  onResetDefault?: () => void;
  activeC4Tab?: C4Tab;
  isRegenerating?: boolean;
  isRendering?: boolean;
}

export function SVGCanvas({
  backendSvg,
  renderError,
  onRegenerateFeedback,
  onRegenerateTab,
  onRollbackTab,
  canRollback = false,
  onResetDefault,
  activeC4Tab,
  isRegenerating = false,
  isRendering = false,
}: SVGCanvasProps) {
  const [zoom, setZoom] = useState(1);
  const [showHelp, setShowHelp] = useState(false);
  const [showRegenerate, setShowRegenerate] = useState(false);
  const [straightEdges, setStraightEdges] = useState(false);
  const [nodeEdits, setNodeEdits] = useState<Record<string, { label: string; technology: string }>>({});
  const [editingNode, setEditingNode] = useState<{ id: string; label: string; technology: string } | null>(null);
  const [edgeEdits, setEdgeEdits] = useState<Record<string, string>>({});
  const [editingEdge, setEditingEdge] = useState<{ id: string; label: string } | null>(null);
  const backendContainerRef = useRef<HTMLDivElement>(null);

  const hasSvg = !!backendSvg && backendSvg.trim().length > 0;

  const handleWheel = useCallback((e: WheelEvent) => {
    if (e.ctrlKey || e.metaKey) {
      e.preventDefault();
      setZoom((z) => Math.max(0.3, Math.min(3, z + e.deltaY * 0.002)));
    }
  }, []);

  useEffect(() => {
    const el = backendContainerRef.current;
    if (!el) return;
    el.addEventListener("wheel", handleWheel, { passive: false });
    return () => el.removeEventListener("wheel", handleWheel);
  }, [handleWheel]);

  // Node drag with edge following (backend SVG DOM)
  useEffect(() => {
    if (!hasSvg) return;
    if (activeC4Tab === "sequence") return; // Disable drag for sequence diagrams
    const container = document.getElementById('svg_backend_container');
    if (!container) return;

    interface EdgeItem {
      el: Element; attr: string;
      x1: number; y1: number; x2: number; y2: number;
      connStart: boolean; connEnd: boolean;
    }

    let drag: { id: string; origTx: number; origTy: number; startX: number; startY: number; edges: EdgeItem[] } | null = null;

    const inRect = (px: number, py: number, r: DOMRect, m: number) =>
      px >= r.left - m && px <= r.right + m && py >= r.top - m && py <= r.bottom + m;

    const collectEdges = (nodeG: Element): EdgeItem[] => {
      let bbox: DOMRect;
      try { bbox = (nodeG as SVGGraphicsElement).getBBox(); } catch { return []; }
      const margin = 12;
      const elms = container.querySelectorAll('path, polyline, line');
      const result: EdgeItem[] = [];
      for (const el of elms) {
        if (el.closest('g[id]')) continue;
        const tag = el.tagName.toLowerCase();
        let x1 = 0, y1 = 0, x2 = 0, y2 = 0, attr = '';
        if (tag === 'path') {
          attr = el.getAttribute('d') || '';
          const m = /^M\s+([-\d.eE+]+)[,\s]+([-\d.eE+]+)/.exec(attr);
          if (!m) continue;
          x1 = parseFloat(m[1]); y1 = parseFloat(m[2]);
          const parts = attr.trim().split(/\s+/);
          const last = parts[parts.length - 1];
          const sl = parts[parts.length - 2];
          if (last && sl && !isNaN(parseFloat(sl)) && !isNaN(parseFloat(last))) {
            x2 = parseFloat(sl); y2 = parseFloat(last);
          } else continue;
        } else if (tag === 'polyline') {
          attr = el.getAttribute('points') || '';
          const pts = attr.trim().split(/\s+/);
          if (pts.length < 2) continue;
          const f = pts[0].split(','); x1 = parseFloat(f[0]); y1 = parseFloat(f[1]);
          const l = pts[pts.length - 1].split(','); x2 = parseFloat(l[0]); y2 = parseFloat(l[1]);
        } else if (tag === 'line') {
          attr = '';
          x1 = parseFloat(el.getAttribute('x1') || '0'); y1 = parseFloat(el.getAttribute('y1') || '0');
          x2 = parseFloat(el.getAttribute('x2') || '0'); y2 = parseFloat(el.getAttribute('y2') || '0');
        } else continue;
        const sIn = inRect(x1, y1, bbox, margin);
        const eIn = inRect(x2, y2, bbox, margin);
        if (sIn && eIn) continue;
        if (sIn || eIn) {
          result.push({ el, attr, x1, y1, x2, y2, connStart: sIn, connEnd: eIn });
        }
      }
      return result;
    };

    const rewritePath = (d: string, x1: number, y1: number, x2: number, y2: number): string =>
      d.replace(/^M\s+[-\d.eE+]+[,\s]+[-\d.eE+]+/, `M ${x1.toFixed(1)} ${y1.toFixed(1)}`)
       .replace(/([-\d.eE+]+)[,\s]+([-\d.eE+]+)\s*$/, `${x2.toFixed(1)} ${y2.toFixed(1)}`);

    const rewritePoints = (pts: string, x1: number, y1: number, x2: number, y2: number): string => {
      const arr = pts.trim().split(/\s+/);
      arr[0] = `${x1.toFixed(1)},${y1.toFixed(1)}`;
      arr[arr.length - 1] = `${x2.toFixed(1)},${y2.toFixed(1)}`;
      return arr.join(' ');
    };

    const onMouseDown = (e: MouseEvent) => {
      const g = (e.target as Element).closest('g[id]');
      if (!g) return;
      const hasShape = g.querySelector('rect, ellipse, polygon, path');
      if (!hasShape) return;
      const id = g.getAttribute('id') || '';
      const txMatch = g.getAttribute('transform')?.match(/translate\(([^,]+),([^)]+)\)/);
      const origTx = txMatch ? parseFloat(txMatch[1]) : 0;
      const origTy = txMatch ? parseFloat(txMatch[2]) : 0;
      const edges = collectEdges(g);
      drag = { id, origTx, origTy, startX: e.clientX - origTx, startY: e.clientY - origTy, edges };
      g.setAttribute('cursor', 'grabbing');
    };

    const onMouseMove = (e: MouseEvent) => {
      if (!drag) return;
      const g = container.querySelector(`g[id="${drag.id}"]`);
      if (!g) return;
      const dx = e.clientX - drag.startX - drag.origTx;
      const dy = e.clientY - drag.startY - drag.origTy;
      g.setAttribute('transform', `translate(${drag.origTx + dx}, ${drag.origTy + dy})`);
      for (const edge of drag.edges) {
        const el = edge.el;
        const tag = el.tagName.toLowerCase();
        let nx1 = edge.x1, ny1 = edge.y1, nx2 = edge.x2, ny2 = edge.y2;
        if (edge.connStart) { nx1 += dx; ny1 += dy; }
        if (edge.connEnd) { nx2 += dx; ny2 += dy; }
        if (tag === 'path') {
          el.setAttribute('d', rewritePath(edge.attr, nx1, ny1, nx2, ny2));
        } else if (tag === 'polyline') {
          el.setAttribute('points', rewritePoints(edge.attr, nx1, ny1, nx2, ny2));
        } else if (tag === 'line') {
          el.setAttribute('x1', String(nx1)); el.setAttribute('y1', String(ny1));
          el.setAttribute('x2', String(nx2)); el.setAttribute('y2', String(ny2));
        }
      }
    };

    const onMouseUp = () => { drag = null; };

    container.addEventListener('mousedown', onMouseDown);
    window.addEventListener('mousemove', onMouseMove);
    window.addEventListener('mouseup', onMouseUp);
    return () => {
      container.removeEventListener('mousedown', onMouseDown);
      window.removeEventListener('mousemove', onMouseMove);
      window.removeEventListener('mouseup', onMouseUp);
    };
  }, [hasSvg, activeC4Tab]);

  // Double-click to edit node label
  useEffect(() => {
    if (!hasSvg) return;
    if (activeC4Tab === "sequence") return;
    const container = document.getElementById('svg_backend_container');
    if (!container) return;

    const onDblClick = (e: MouseEvent) => {
      const g = (e.target as Element).closest('g[id]');
      if (!g) return;
      const hasShape = g.querySelector('rect, ellipse, polygon, path');
      if (!hasShape) return;
      const id = g.getAttribute('id') || '';
      const textEl = g.querySelector('text');
      const currentLabel = textEl?.textContent || id;
      const edit = nodeEdits[id];
      setEditingNode({ id, label: edit?.label || currentLabel, technology: edit?.technology || '' });
    };
    container.addEventListener('dblclick', onDblClick);
    return () => container.removeEventListener('dblclick', onDblClick);
  }, [hasSvg, nodeEdits, activeC4Tab]);

  // Apply label edits to DOM
  useEffect(() => {
    if (!hasSvg) return;
    for (const [id, edit] of Object.entries(nodeEdits)) {
      const g = document.querySelector(`#svg_backend_container g[id="${id}"]`);
      if (!g) continue;
      const textEl = g.querySelector('text');
      if (textEl && edit.label) {
        const existing = textEl.textContent || '';
        if (existing !== edit.label) {
          textEl.textContent = edit.label;
        }
      }
    }
  }, [hasSvg, nodeEdits, backendSvg]);

  // Double-click edge to edit label
  useEffect(() => {
    if (!hasSvg) return;
    if (activeC4Tab === "sequence") return;
    const container = document.getElementById('svg_backend_container');
    if (!container) return;

    const onEdgeDblClick = (e: MouseEvent) => {
      const el = (e.target as Element).closest('path[d], polyline, line');
      if (!el) return;
      const g = el.closest('g');
      if (!g || g.closest('g[id]')) return;
      const textEl = g.querySelector('text');
      const currentLabel = textEl?.textContent || '';
      const d = el.getAttribute('d');
      const pts = el.getAttribute('points');
      const x1 = el.getAttribute('x1');
      const y1 = el.getAttribute('y1');
      const edgeId = d || pts || (x1 && y1 ? x1 + y1 : '') || '';
      const hash = edgeId.length > 32 ? edgeId.slice(0, 32) : edgeId;
      setEditingEdge({ id: hash, label: edgeEdits[hash] || currentLabel });
    };
    container.addEventListener('dblclick', onEdgeDblClick);
    return () => container.removeEventListener('dblclick', onEdgeDblClick);
  }, [hasSvg, edgeEdits, activeC4Tab]);

  // Apply edge label edits to DOM on re-render
  useEffect(() => {
    if (!hasSvg) return;
    const container = document.getElementById('svg_backend_container');
    if (!container) return;
    for (const [hash, label] of Object.entries(edgeEdits)) {
      const paths = container.querySelectorAll('path, polyline, line');
      for (const p of paths) {
        if (p.closest('g[id]')) continue;
        const d = p.getAttribute('d');
        const pts = p.getAttribute('points');
        const x1 = p.getAttribute('x1');
        const y1 = p.getAttribute('y1');
        const ph = (d || pts || (x1 && y1 ? x1 + y1 : '') || '').slice(0, 32);
        if (ph !== hash) continue;
        const g = p.closest('g');
        if (!g) continue;
        const textEl = g.querySelector('text');
        if (textEl) textEl.textContent = label;
        break;
      }
    }
  }, [hasSvg, edgeEdits, backendSvg]);

  // Straight edges toggle
  useEffect(() => {
    if (!hasSvg) return;
    const container = document.getElementById('svg_backend_container');
    if (!container) return;
    const paths = container.querySelectorAll('g:not([id]) > path[d]');
    for (const p of paths) {
      const orig = p.getAttribute('data-orig-d');
      if (straightEdges) {
        if (!orig) p.setAttribute('data-orig-d', p.getAttribute('d') || '');
        const d = p.getAttribute('data-orig-d') || p.getAttribute('d') || '';
        p.setAttribute('d', d.replace(/C\s+[-\d.eE+]+[,\s]+[-\d.eE+]+[,\s]+[-\d.eE+]+[,\s]+[-\d.eE+]+[,\s]+[-\d.eE+]+[,\s]+[-\d.eE+]+/g, 'L'));
      } else {
        const orig = p.getAttribute('data-orig-d');
        if (orig) p.setAttribute('d', orig);
      }
    }
  }, [hasSvg, straightEdges]);

  const exportSvg = useCallback(() => {
    const container = document.getElementById('svg_backend_container');
    const svgEl = container ? container.querySelector('svg') : null;
    if (!svgEl) return;
    const clone = svgEl.cloneNode(true) as Element;
    if (!clone.hasAttribute('xmlns')) clone.setAttribute('xmlns', 'http://www.w3.org/2000/svg');
    const vb = clone.getAttribute('viewBox');
    let w = 800, h = 600;
    if (vb) {
      const parts = vb.split(/\s+/).map(Number);
      if (parts.length === 4) { w = parts[2]; h = parts[3]; }
    }
    clone.setAttribute('width', `${w}px`);
    clone.setAttribute('height', `${h}px`);
    const data = new XMLSerializer().serializeToString(clone);
    const blob = new Blob([data], { type: 'image/svg+xml;charset=utf-8' });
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
    const container = document.getElementById('svg_backend_container');
    const svgEl = container ? container.querySelector('svg') : null;
    if (!svgEl) return;
    const clone = svgEl.cloneNode(true) as Element;
    if (!clone.hasAttribute('xmlns')) clone.setAttribute('xmlns', 'http://www.w3.org/2000/svg');
    const vb = clone.getAttribute('viewBox');
    let w = 800, h = 600;
    if (vb) {
      const parts = vb.split(/\s+/).map(Number);
      if (parts.length === 4) { w = parts[2]; h = parts[3]; }
    }
    clone.setAttribute('width', `${w}px`);
    clone.setAttribute('height', `${h}px`);
    const data = new XMLSerializer().serializeToString(clone);
    const img = new Image();
    const blob = new Blob([data], { type: 'image/svg+xml;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    img.src = url;
    try {
      await img.decode();
      const imgW = img.naturalWidth || w;
      const imgH = img.naturalHeight || h;
      const scale = 2;
      const canvas = document.createElement('canvas');
      canvas.width = imgW * scale;
      canvas.height = imgH * scale;
      const ctx = canvas.getContext('2d')!;
      ctx.scale(scale, scale);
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
  }, [exportSvg]);

  const handleNodeSave = useCallback((id: string, label: string, technology: string) => {
    setNodeEdits(prev => ({ ...prev, [id]: { label, technology } }));
    setEditingNode(null);
  }, []);

  const handleEdgeSave = useCallback((id: string, label: string) => {
    setEdgeEdits(prev => ({ ...prev, [id]: label }));
    setEditingEdge(null);
  }, []);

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

      {renderError && (
        <div className="bg-red-950/40 border-b border-red-900/40 px-4 py-2">
          <p className="text-[12.5px] font-mono text-red-400">{renderError}</p>
        </div>
      )}
      <div className="h-7 bg-panel/90 border-b border-panel flex justify-end items-center px-4 z-10">
        <div className="flex items-center gap-2">
          <div className="flex items-center gap-1 mr-2">
            <button onClick={() => setZoom((z) => Math.max(0.3, z * 0.8))} className="text-muted hover:text-primary p-0.5">
              <ZoomOut className="w-3 h-3" />
            </button>
            <span className="text-[11.25px] font-mono text-muted w-8 text-center">{Math.round(zoom * 100)}%</span>
            <button onClick={() => setZoom((z) => Math.min(3, z * 1.25))} className="text-muted hover:text-primary p-0.5">
              <ZoomIn className="w-3 h-3" />
            </button>
          </div>
          <button
            onClick={() => setStraightEdges(s => !s)}
            className={`text-[12.5px] font-mono transition-colors px-2 py-1 border rounded ${straightEdges ? "text-accent border-accent" : "text-muted border-subtle hover:text-primary"}`}
            title={straightEdges ? "Прямые линии (вкл)" : "Прямые линии (выкл)"}
          >
            ──
          </button>
          <button
              onClick={exportSvg}
              title="Экспорт SVG"
              className="text-[12.5px] text-muted hover:text-accent font-mono transition-colors px-2 py-1 border border-subtle rounded"
            >
              SVG
            </button>
          <button
            onClick={exportPng}
            title="Экспорт PNG"
             className="text-[12.5px] text-muted hover:text-accent font-mono transition-colors px-2 py-1 border border-subtle rounded"
           >
             PNG
           </button>
            {(onRegenerateTab || onRegenerateFeedback) && (
              <button
                onClick={() => setShowRegenerate(true)}
                disabled={isRegenerating}
                title="Перегенерировать схему"
                className="text-[12.5px] text-muted hover:text-accent font-mono transition-colors px-2 py-1 border border-subtle rounded flex items-center gap-1 disabled:opacity-50 disabled:cursor-not-allowed"
              >
                <RefreshCw className={`w-2.5 h-2.5 ${isRegenerating ? "animate-spin" : ""}`} />
                {isRegenerating ? "..." : "Regen"}
              </button>
            )}
          {onRollbackTab && canRollback && activeC4Tab && (
            <button
              onClick={() => onRollbackTab(activeC4Tab)}
              disabled={isRegenerating}
              title="Откатить к предыдущей версии схемы"
              className="text-[12.5px] text-muted hover:text-accent font-mono transition-colors px-2 py-1 border border-subtle rounded flex items-center gap-1 disabled:opacity-50 disabled:cursor-not-allowed"
            >
              Откатить
            </button>
          )}
          <button
            onClick={() => setShowHelp(s => !s)}
            className="text-[12.5px] text-muted hover:text-primary flex items-center gap-1 font-mono transition-colors"
          >
            <HelpCircle className="w-3 h-3" /> Справка
          </button>
          {onResetDefault && (
            <button
              onClick={onResetDefault}
              className="text-[12.5px] text-muted hover:text-accent font-mono px-2 py-1 border border-subtle rounded transition-colors"
              title="Сбросить к стандартной схеме"
            >
              Сброс
            </button>
          )}
          <div className="w-2 h-2 rounded-full bg-green-400 animate-pulse"></div>
          <span className="text-[11.25px] font-mono text-muted uppercase">
            PlantUML Engine
          </span>
        </div>
      </div>

      <div className="flex-1 relative flex items-start justify-center p-3 overflow-auto">
        {isRendering ? (
          <div className="text-center z-10 py-10 max-w-lg mx-auto">
            <LoaderCircle className="w-8 h-8 animate-spin text-accent mx-auto mb-3" />
            <p className="text-xs text-secondary">Рендеринг PlantUML...</p>
          </div>
        ) : hasSvg ? (
          <div
            id="svg_backend_container"
            ref={backendContainerRef}
            className="w-full h-full min-h-[500px] overflow-auto select-none rounded-lg bg-[var(--bg-canvas)] shadow-inner"
          >
            <div
              style={{
                width: `${zoom * 100}%`,
                height: `${zoom * 100}%`,
              }}
              dangerouslySetInnerHTML={{ __html: sanitizeSvg(backendSvg) }}
            />
          </div>
        ) : renderError ? (
          <div className="text-center z-10 py-10 max-w-lg mx-auto">
            <p className="text-[13.75px] font-mono text-red-400 mb-2">Синтаксическая ошибка в PlantUML коде:</p>
            <pre className="text-[12.5px] font-mono text-red-300/80 bg-red-950/30 border border-red-900/40 rounded p-3 text-left whitespace-pre-wrap break-all leading-relaxed">{renderError}</pre>
            <p className="text-[12.5px] font-mono text-muted mt-3">Проверьте синтаксис PlantUML в редакторе слева.</p>
            <p className="text-[12.5px] font-mono text-muted mt-1">Убедитесь что код начинается с @startuml и заканчивается @enduml.</p>
            {onResetDefault && (
              <button onClick={onResetDefault} className="mt-3 text-[12.5px] font-mono text-accent border border-accent/30 rounded px-3 py-1 hover:bg-accent/10 transition-colors">
                Сбросить к стандартной схеме
              </button>
            )}
          </div>
        ) : (
          <div className="text-center z-10 py-10 max-w-lg mx-auto">
            <LoaderCircle className="w-6 h-6 animate-spin text-accent mx-auto mb-3" />
            <p className="text-xs text-secondary">Ожидание рендеринга PlantUML C4...</p>
          </div>
        )}
      </div>

      {showHelp && (
        <div className="absolute inset-x-0 bottom-0 bg-[var(--svg-help-bg)] border-t border-panel p-4 z-20 font-mono text-xs text-secondary">
          <div className="flex justify-between items-center mb-2">
            <span className="text-cyan-400 font-bold">
              Справка по синтаксису PlantUML C4:
            </span>
            <button onClick={() => setShowHelp(false)} className="hover:text-white">
              <X className="w-4 h-4" />
            </button>
          </div>
          <p className="mb-2 leading-relaxed">
            Вы можете добавлять узлы и связи. Чтобы система рассчитала WBS-проект
            для узла, добавьте технологию в комментарий{" "}
            <code className="text-teal-400">/' technology: "ID" '/</code>.
          </p>
          <pre className="p-2 bg-[var(--svg-help-bg)] rounded border border-panel text-[12.5px] leading-relaxed">
{`Container(pg, "PostgreSQL", "PostgreSQL 16", "Хранилище данных") { 
  /' technology: "SEC-OP-08" '/
}`}
          </pre>
        </div>
      )}

      <NodeEditModal
        open={editingNode !== null}
        nodeId={editingNode?.id || ''}
        initialLabel={editingNode?.label || ''}
        initialTechnology={editingNode?.technology || ''}
        onClose={() => setEditingNode(null)}
        onSave={handleNodeSave}
      />

      <EdgeEditModal
        open={editingEdge !== null}
        edgeId={editingEdge?.id || ''}
        initialLabel={editingEdge?.label || ''}
        onClose={() => setEditingEdge(null)}
        onSave={handleEdgeSave}
      />

      <RegenerateModal
        open={showRegenerate}
        onClose={() => setShowRegenerate(false)}
        onRegenerate={(feedback, fresh, choice) => {
          setShowRegenerate(false);
          // Все вкладки, включая C1/C2, — одним путём: задача схемы на сервере.
          if (activeC4Tab && onRegenerateTab) {
            onRegenerateTab(activeC4Tab, feedback, fresh, choice);
          } else {
            onRegenerateFeedback?.(feedback, fresh, choice);
          }
        }}
        isRegenerating={isRegenerating ?? false}
        initialError={renderError}
      />
    </div>
  );
}
