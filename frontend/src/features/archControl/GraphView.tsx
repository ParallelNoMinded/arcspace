import { Fragment, useEffect, useMemo, useRef, useState } from "react";
import cytoscape, { type Core, type ElementDefinition } from "cytoscape";
import type { Graph, GraphLayer, GraphNode, NodeKind } from "./types";

const LAYER: Record<NodeKind, GraphLayer> = {
  system: "system", actor: "system", external: "system", container: "system", component: "system", store: "system",
  table: "system", operation: "system", platform: "system", env: "system", zone: "system", nodepool: "system",
  security: "system", telemetry: "system", pipeline: "system",
  requirement: "business", phase: "business", epic: "business", story: "business", task: "business",
  constraint: "causal", decision: "causal", assumption: "causal", risk: "causal", norm: "causal",
};

// Слой «Бизнес» показывает и операции с элементами системы, к которым ведут
// истории и задачи; «Причинность» — и элементы, которые решения породили.
const LAYER_EXTRA: Record<GraphLayer, NodeKind[]> = {
  system: [],
  business: ["operation", "container", "store", "table"],
  causal: ["container", "store", "zone", "security", "pipeline"],
};

const SOURCE_LABEL: Record<string, string> = {
  prd: "PRD", decision: "решение", norm: "норматив", assumption: "допущение", architect: "архитектор", inferred: "выведено моделью", "": "без источника",
};

const KIND_LABEL: Partial<Record<NodeKind, string>> = {
  container: "Контейнер", component: "Компонент", store: "Хранилище", table: "Таблица", operation: "Операция API",
  platform: "Платформа", env: "Среда", zone: "Контур", security: "Безопасность", telemetry: "Наблюдаемость",
  pipeline: "Пайплайн", requirement: "Раздел PRD", phase: "Фаза", epic: "Эпик", story: "История", task: "Задача",
  constraint: "Ограничение", decision: "Решение", assumption: "Пробел", risk: "Риск", norm: "Норматив",
  actor: "Актор", external: "Внешняя система", system: "Система", nodepool: "Пул узлов",
};

function css(name: string, fallback: string) {
  const v = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return v || fallback;
}

function elementsFor(g: Graph, layer: GraphLayer): ElementDefinition[] {
  const keep = new Set<string>();
  const extra = new Set(LAYER_EXTRA[layer]);
  for (const n of g.nodes) {
    if (LAYER[n.kind] === layer) keep.add(n.id);
  }
  // Дополнительные виды — только если связаны с узлами слоя.
  for (const e of g.edges) {
    for (const [a, b] of [[e.from, e.to], [e.to, e.from]] as const) {
      const other = g.nodes.find((n) => n.id === b);
      if (keep.has(a) && other && extra.has(other.kind) && LAYER[other.kind] !== layer) keep.add(b);
    }
  }
  if (layer === "business") {
    for (const n of g.nodes) if (n.kind === "requirement" && !g.edges.some((e) => e.to === n.id || e.from === n.id)) keep.delete(n.id);
  }
  const nodes: ElementDefinition[] = g.nodes.filter((n) => keep.has(n.id)).map((n) => ({
    data: { id: n.id, label: n.label.length > 48 ? n.label.slice(0, 46) + "…" : n.label, kind: n.kind, source: n.provenance?.source ?? "", status: n.status ?? "" },
  }));
  const edges: ElementDefinition[] = g.edges.filter((e) => keep.has(e.from) && keep.has(e.to)).map((e, i) => ({
    data: { id: `e${i}`, source: e.from, target: e.to, kind: e.kind, label: e.props?.protocol || (e.kind === "contains" ? "" : e.kind) },
  }));
  return [...nodes, ...edges];
}

export function impactOf(g: Graph, id: string): GraphNode[] {
  const out = new Map<string, string[]>();
  for (const e of g.edges) (out.get(e.from) ?? out.set(e.from, []).get(e.from)!).push(e.to);
  const seen = new Set([id]);
  const queue = [id];
  while (queue.length) {
    for (const nxt of out.get(queue.shift()!) ?? []) {
      if (!seen.has(nxt)) { seen.add(nxt); queue.push(nxt); }
    }
  }
  seen.delete(id);
  return g.nodes.filter((n) => seen.has(n.id));
}

export function GraphView({ graph }: { graph: Graph }) {
  const box = useRef<HTMLDivElement>(null);
  const cy = useRef<Core | null>(null);
  const [layer, setLayer] = useState<GraphLayer>("system");
  const [selected, setSelected] = useState<GraphNode | null>(null);
  const els = useMemo(() => elementsFor(graph, layer), [graph, layer]);

  useEffect(() => {
    if (!box.current) return;
    const ink = css("--text-primary", "#e3e9ee");
    const muted = css("--text-secondary", "#93a2af");
    const line = css("--border-color", "#2a3641");
    const surface = css("--bg-elevated", "#1b252e");
    const ok = css("--success", "#3ecf8e");
    const accent = css("--accent", "#4f8cff");
    const warn = css("--warning", "#e0a23c");
    const danger = css("--danger", "#ef5b5b");
    const inst = cytoscape({
      container: box.current,
      elements: els,
      wheelSensitivity: 0.25,
      minZoom: 0.2,
      maxZoom: 2.5,
      layout: layer === "system" ? { name: "cose", animate: false, nodeRepulsion: () => 9000, idealEdgeLength: () => 90 } : { name: "breadthfirst", directed: true, spacingFactor: 1.1 },
      style: [
        { selector: "node", style: { label: "data(label)", "font-size": 10, color: ink, "text-wrap": "wrap", "text-max-width": "110px", "text-valign": "center", "text-halign": "center", shape: "round-rectangle", width: 124, height: 40, "background-color": surface, "border-width": 2, "border-color": muted } },
        { selector: 'node[source = "prd"]', style: { "border-color": ok } },
        { selector: 'node[source = "decision"], node[source = "architect"]', style: { "border-color": accent } },
        { selector: 'node[source = "norm"]', style: { "border-color": accent, "border-style": "double", "border-width": 4 } },
        { selector: 'node[source = "inferred"], node[source = ""]', style: { "border-color": danger, "border-style": "dashed" } },
        { selector: 'node[kind = "assumption"]', style: { "border-color": warn, "border-style": "dotted" } },
        { selector: 'node[kind = "decision"]', style: { shape: "diamond", width: 130, height: 64 } },
        { selector: 'node[kind = "constraint"]', style: { shape: "hexagon" } },
        { selector: 'node[status = "locked"]', style: { "border-width": 3 } },
        { selector: "edge", style: { width: 1.4, "line-color": line, "target-arrow-color": line, "target-arrow-shape": "triangle", "curve-style": "bezier", label: "data(label)", "font-size": 8, color: muted, "text-background-color": surface, "text-background-opacity": 1, "text-background-padding": "2px" } },
        { selector: ":selected", style: { "border-color": accent, "border-width": 4 } },
        { selector: ".dim", style: { opacity: 0.15 } },
      ],
    });
    inst.on("tap", "node", (ev) => {
      const id = ev.target.id();
      inst.elements().addClass("dim");
      ev.target.closedNeighborhood().removeClass("dim");
      setSelected(graph.nodes.find((n) => n.id === id) ?? null);
    });
    inst.on("tap", (ev) => { if (ev.target === inst) { inst.elements().removeClass("dim"); setSelected(null); } });
    cy.current = inst;
    return () => { inst.destroy(); cy.current = null; };
  }, [els, layer, graph]);

  const impact = selected ? impactOf(graph, selected.id) : [];
  const counts = { system: 0, business: 0, causal: 0 } as Record<GraphLayer, number>;
  for (const n of graph.nodes) counts[LAYER[n.kind]]++;

  return (
    <div className="grid gap-4 lg:grid-cols-[1fr_320px]">
      <section className="rounded-lg border border-panel bg-panel min-w-0">
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 border-b border-[var(--border-subtle)]">
          <div className="flex rounded-md border border-[var(--border-color)] p-0.5" role="group" aria-label="Слой графа">
            {([["system", "Системный"], ["business", "Бизнес"], ["causal", "Причинность"]] as [GraphLayer, string][]).map(([k, l]) => (
              <button key={k} type="button" aria-pressed={layer === k} onClick={() => { setLayer(k); setSelected(null); }} className={`h-7 px-2.5 rounded text-[12px] cursor-pointer ${layer === k ? "bg-[var(--accent)]/15 text-[var(--accent)]" : "text-secondary"}`}>{l} <span className="font-mono text-muted">{counts[k]}</span></button>
            ))}
          </div>
          <div className="flex flex-wrap gap-3 text-[11.5px] text-secondary">
            <span><i className="inline-block w-3 h-3 rounded-sm border-2 border-[var(--success)] align-[-2px] mr-1" />из PRD</span>
            <span><i className="inline-block w-3 h-3 rounded-sm border-2 border-[var(--accent)] align-[-2px] mr-1" />из решения</span>
            <span><i className="inline-block w-3 h-3 rounded-sm border-2 border-dashed border-[var(--danger)] align-[-2px] mr-1" />без источника</span>
            <span><i className="inline-block w-3 h-3 rounded-sm border-2 border-dotted border-[var(--warning)] align-[-2px] mr-1" />пробел</span>
          </div>
        </div>
        <div ref={box} className="h-[560px]" aria-label="Граф проекта" />
        {els.length === 0 && <p className="px-4 pb-4 text-[13px] text-muted">В этом слое пока нет узлов.</p>}
      </section>
      <aside className="rounded-lg border border-panel bg-panel p-4 space-y-3 min-w-0">
        {!selected ? (
          <p className="text-[12.5px] text-secondary">Выберите узел: покажу источник, свойства и всё, что изменится вместе с ним.</p>
        ) : (
          <>
            <div>
              <div className="text-[10.5px] font-mono uppercase tracking-wider text-muted">{KIND_LABEL[selected.kind] ?? selected.kind}</div>
              <h3 className="text-[15px] font-semibold text-heading break-words">{selected.label}</h3>
            </div>
            <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-[12.5px]">
              <dt className="text-muted">Источник</dt>
              <dd className="text-primary">{SOURCE_LABEL[selected.provenance?.source ?? ""]}{selected.provenance?.ref && <span className="ml-1.5 font-mono text-[11px] text-[var(--accent)]">{selected.provenance.ref}</span>}</dd>
              {selected.status && (<><dt className="text-muted">Статус</dt><dd className="text-primary">{selected.status}</dd></>)}
              {Object.entries(selected.props ?? {}).filter(([, v]) => v).map(([k, v]) => (
                <Fragment key={k}><dt className="text-muted">{k}</dt><dd className="text-primary break-words">{v}</dd></Fragment>
              ))}
            </dl>
            {(!selected.provenance?.source || selected.provenance.source === "inferred") && LAYER[selected.kind] === "system" && (
              <p className="text-[12px] text-danger">Элемент не опирается ни на PRD, ни на решение. В базу он не попадёт, пока архитектор не примет решение.</p>
            )}
            <div>
              <div className="text-[10.5px] font-mono uppercase tracking-wider text-muted mb-1">Влияние · {impact.length}</div>
              <ul className="text-[12px] text-primary space-y-0.5 max-h-60 overflow-y-auto">
                {impact.slice(0, 60).map((n) => <li key={n.id}><span className="text-muted">{KIND_LABEL[n.kind] ?? n.kind}:</span> {n.label}</li>)}
                {impact.length === 0 && <li className="text-muted">Изменение этого узла ничего не затрагивает.</li>}
              </ul>
            </div>
          </>
        )}
      </aside>
    </div>
  );
}
