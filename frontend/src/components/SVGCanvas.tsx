import { useState, useEffect, useCallback, useRef } from "react";
import { HelpCircle, Maximize2, X, ZoomIn, ZoomOut, RefreshCw, LoaderCircle } from "lucide-react";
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
  /** projectId — для загрузки Mermaid и alt-text с сервера. */
  projectId?: string;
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
  projectId,
}: SVGCanvasProps) {
  const [zoom, setZoom] = useState(1);
  const [showHelp, setShowHelp] = useState(false);
  const [showRegenerate, setShowRegenerate] = useState(false);
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [straightEdges, setStraightEdges] = useState(false);
  const [nodeEdits, setNodeEdits] = useState<Record<string, { label: string; technology: string }>>({});
  const [editingNode, setEditingNode] = useState<{ id: string; label: string; technology: string } | null>(null);
  const [edgeEdits, setEdgeEdits] = useState<Record<string, string>>({});
  const [editingEdge, setEditingEdge] = useState<{ id: string; label: string } | null>(null);
  const [mermaidText, setMermaidText] = useState<string | null>(null);
  const [altText, setAltText] = useState<string | null>(null);
  const [textLoading, setTextLoading] = useState(false);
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

  useEffect(() => {
    if (!isFullscreen) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setIsFullscreen(false);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [isFullscreen]);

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

  // Загрузка Mermaid-кода и alt-text активной вкладки с сервера.
  const loadTabText = useCallback(async (kind: "mermaid" | "alttext") => {
    if (!projectId || !activeC4Tab) return;
    setTextLoading(true);
    try {
      const res = await fetch(`/api/projects/${projectId}/${kind}/${activeC4Tab}`);
      if (!res.ok) {
        const msg = `Схема недоступна (${res.status})`;
        if (kind === "mermaid") setMermaidText(msg);
        else setAltText(msg);
        return;
      }
      const text = await res.text();
      if (kind === "mermaid") setMermaidText(text);
      else setAltText(text);
    } catch {
      const msg = "Не удалось загрузить";
      if (kind === "mermaid") setMermaidText(msg);
      else setAltText(msg);
    } finally {
      setTextLoading(false);
    }
  }, [projectId, activeC4Tab]);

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
          {hasSvg && (
            <button
              type="button"
              onClick={() => setIsFullscreen(true)}
              title="Открыть схему во весь экран"
              aria-label="Открыть схему во весь экран"
              className="text-[12.5px] text-muted hover:text-accent font-mono transition-colors px-2 py-1 border border-subtle rounded flex items-center gap-1"
            >
              <Maximize2 className="w-3 h-3" />
              Во весь экран
            </button>
          )}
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
          {projectId && activeC4Tab && (
            <>
              <button
                onClick={() => loadTabText("mermaid")}
                disabled={textLoading}
                title="Mermaid-код схемы"
                className="text-[12.5px] text-muted hover:text-accent font-mono transition-colors px-2 py-1 border border-subtle rounded disabled:opacity-50"
              >
                Mermaid
              </button>
              <button
                onClick={() => loadTabText("alttext")}
                disabled={textLoading}
                title="Словесное описание схемы (alt-text)"
                className="text-[12.5px] text-muted hover:text-accent font-mono transition-colors px-2 py-1 border border-subtle rounded disabled:opacity-50"
              >
                Alt
              </button>
            </>
          )}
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

      {(mermaidText !== null || altText !== null) && (
        <div className="absolute inset-x-0 bottom-0 bg-[var(--svg-help-bg)] border-t border-panel p-4 z-20 font-mono text-xs text-secondary max-h-[50%] overflow-auto">
          <div className="flex justify-between items-center mb-2">
            <span className="text-cyan-400 font-bold">
              {mermaidText !== null ? "Mermaid-код схемы" : "Словесное описание схемы"}
            </span>
            <button
              onClick={() => { setMermaidText(null); setAltText(null); }}
              className="hover:text-white"
              aria-label="Закрыть"
            >
              <X className="w-4 h-4" />
            </button>
          </div>
          <pre className="p-2 bg-[var(--svg-help-bg)] rounded border border-panel text-[12.5px] leading-relaxed whitespace-pre-wrap break-words">
            {mermaidText !== null ? mermaidText : altText}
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

      {isFullscreen && (
        <div
          className="fixed inset-0 z-[70] flex bg-overlay backdrop-blur-sm p-4"
          role="dialog"
          aria-modal="true"
          aria-label="Схема во весь экран"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget) setIsFullscreen(false);
          }}
        >
          <div className="relative flex h-full w-full flex-col overflow-hidden rounded-lg border border-panel bg-[var(--svg-global-bg)] shadow-2xl">
            <button
              type="button"
              onClick={() => setIsFullscreen(false)}
              className="absolute right-4 top-4 z-10 rounded border border-subtle bg-panel/90 p-2 text-muted transition-colors hover:text-accent"
              aria-label="Закрыть полноэкранный просмотр"
              title="Закрыть"
            >
              <X className="h-5 w-5" />
            </button>
            <div className="border-b border-panel px-5 py-3 pr-16 font-mono text-xs text-secondary">
              {activeC4Tab ? `Схема ${activeC4Tab.toUpperCase()}` : "Схема"}
            </div>
            <div className="flex-1 overflow-auto p-5">
              <div
                className="flex min-h-full min-w-full items-center justify-center [&_svg]:h-auto [&_svg]:max-w-none [&_svg]:shrink-0"
                dangerouslySetInnerHTML={{ __html: sanitizeSvg(backendSvg) }}
              />
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
