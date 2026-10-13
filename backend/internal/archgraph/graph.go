// Package archgraph is the project graph: one place that links the PRD,
// the system design, the WBS and the decisions behind them by id. Diagrams,
// OpenAPI and WBS views are projections of it; drift is a diff of two of
// its revisions.
//
// The package is storage- and LLM-agnostic: builders live in callers, the
// Store interface hides persistence, so either side can be replaced without
// touching the other.
package archgraph

import (
	"sort"
)

// Kind is a node type. The three groups form the three graphs of the
// project: system design, business context, causality.
type Kind string

const (
	// System graph.
	KindSystem    Kind = "system"
	KindActor     Kind = "actor"
	KindExternal  Kind = "external"
	KindContainer Kind = "container"
	KindComponent Kind = "component"
	KindStore     Kind = "store" // db, queue, cache, object storage, vector index
	KindTable     Kind = "table"
	KindOperation Kind = "operation" // API operation or event
	KindPlatform  Kind = "platform"
	KindEnv       Kind = "env"
	KindZone      Kind = "zone"     // network contour / trust zone
	KindNodePool  Kind = "nodepool" // compute pool inside a zone
	KindSecurity  Kind = "security" // security control: WAF, TLS, secrets, guardrail, isolation
	KindTelemetry Kind = "telemetry"
	KindPipeline  Kind = "pipeline" // deploy, eval, testing

	// Business graph.
	KindRequirement Kind = "requirement" // PRD section or NFR
	KindPhase       Kind = "phase"
	KindEpic        Kind = "epic"
	KindStory       Kind = "story"
	KindTask        Kind = "task"

	// Causality graph.
	KindConstraint Kind = "constraint"
	KindDecision   Kind = "decision"
	KindAssumption Kind = "assumption"
	KindRisk       Kind = "risk"
	KindNorm       Kind = "norm"
)

// Layer is the graph a kind belongs to.
func (k Kind) Layer() string {
	switch k {
	case KindRequirement, KindPhase, KindEpic, KindStory, KindTask:
		return "business"
	case KindConstraint, KindDecision, KindAssumption, KindRisk, KindNorm:
		return "causal"
	}
	return "system"
}

// EdgeKind is a relation type.
type EdgeKind string

const (
	EdgeContains    EdgeKind = "contains"     // parent → child (system → container, epic → story, zone → pool)
	EdgeCalls       EdgeKind = "calls"        // runtime interaction; Props["protocol"]
	EdgeStores      EdgeKind = "stores"       // store → table
	EdgeDeployedIn  EdgeKind = "deployed_in"  // container → nodepool / env
	EdgeServes      EdgeKind = "serves"       // container → operation
	EdgeImplements  EdgeKind = "implements"   // operation → story
	EdgeRealizes    EdgeKind = "realizes"     // task → system element
	EdgeDerivesFrom EdgeKind = "derives_from" // anything → requirement
	EdgeConstrains  EdgeKind = "constrains"   // constraint → decision
	EdgeImplies     EdgeKind = "implies"      // decision → system element
	EdgeImpacts     EdgeKind = "impacts"      // decision / risk → task
	EdgeEstimatedBy EdgeKind = "estimated_by" // task → norm
)

// Source says where a node or edge comes from. A node without a source is a
// hallucination candidate: it cannot enter a baseline until it gets one.
type Source string

const (
	SourcePRD        Source = "prd"
	SourceDecision   Source = "decision"
	SourceNorm       Source = "norm"
	SourceAssumption Source = "assumption"
	SourceArchitect  Source = "architect" // added or edited by hand
	SourceInferred   Source = "inferred"  // produced by a model, not yet backed by anything
	SourceNone       Source = ""
)

// Provenance ties an element to its origin; Ref is a PRD section ("§6.5"),
// a decision id ("ADR-003") or a norm id.
type Provenance struct {
	Source Source `json:"source,omitempty"`
	Ref    string `json:"ref,omitempty"`
}

// Status is the review state of an element.
type Status string

const (
	StatusProposed Status = "proposed"
	StatusAccepted Status = "accepted"
	StatusLocked   Status = "locked" // regeneration must not change it
)

type Node struct {
	ID         string            `json:"id"` // unique across the graph, "<kind>:<local id>"
	Kind       Kind              `json:"kind"`
	Label      string            `json:"label"`
	Props      map[string]string `json:"props,omitempty"`
	Provenance Provenance        `json:"provenance,omitempty"`
	Status     Status            `json:"status,omitempty"`
}

type Edge struct {
	From       string            `json:"from"`
	To         string            `json:"to"`
	Kind       EdgeKind          `json:"kind"`
	Props      map[string]string `json:"props,omitempty"`
	Provenance Provenance        `json:"provenance,omitempty"`
}

func (e Edge) key() string { return e.From + "|" + string(e.Kind) + "|" + e.To }

type Graph struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// NodeID is the canonical id of a node of the given kind.
func NodeID(k Kind, local string) string { return string(k) + ":" + local }

// Builder collects nodes and edges, ignoring duplicates (first wins).
type Builder struct {
	nodes map[string]int
	edges map[string]bool
	g     Graph
}

func NewBuilder() *Builder {
	return &Builder{nodes: map[string]int{}, edges: map[string]bool{}}
}

// Node adds a node and returns its id.
func (b *Builder) Node(n Node) string {
	if n.ID == "" {
		return ""
	}
	if _, ok := b.nodes[n.ID]; !ok {
		b.nodes[n.ID] = len(b.g.Nodes)
		b.g.Nodes = append(b.g.Nodes, n)
	}
	return n.ID
}

func (b *Builder) Has(id string) bool { _, ok := b.nodes[id]; return ok }

// Update changes a node already added; false — no such node.
func (b *Builder) Update(id string, fn func(*Node)) bool {
	i, ok := b.nodes[id]
	if ok {
		fn(&b.g.Nodes[i])
	}
	return ok
}

// Edge adds an edge; edges to unknown nodes are kept and reported by Validate.
func (b *Builder) Edge(e Edge) {
	if e.From == "" || e.To == "" || b.edges[e.key()] {
		return
	}
	b.edges[e.key()] = true
	b.g.Edges = append(b.g.Edges, e)
}

// Graph returns the graph sorted by id, so the same input serializes the same.
func (b *Builder) Graph() Graph {
	g := Graph{Nodes: append([]Node{}, b.g.Nodes...), Edges: append([]Edge{}, b.g.Edges...)}
	sort.Slice(g.Nodes, func(i, j int) bool { return g.Nodes[i].ID < g.Nodes[j].ID })
	sort.Slice(g.Edges, func(i, j int) bool { return g.Edges[i].key() < g.Edges[j].key() })
	return g
}

// Index is a read view of a graph.
type Index struct {
	Nodes map[string]Node
	Out   map[string][]Edge
	In    map[string][]Edge
}

func (g Graph) Index() Index {
	ix := Index{Nodes: map[string]Node{}, Out: map[string][]Edge{}, In: map[string][]Edge{}}
	for _, n := range g.Nodes {
		ix.Nodes[n.ID] = n
	}
	for _, e := range g.Edges {
		ix.Out[e.From] = append(ix.Out[e.From], e)
		ix.In[e.To] = append(ix.In[e.To], e)
	}
	return ix
}

// OfKind returns the nodes of the given kinds, sorted by id.
func (g Graph) OfKind(kinds ...Kind) []Node {
	want := map[Kind]bool{}
	for _, k := range kinds {
		want[k] = true
	}
	var out []Node
	for _, n := range g.Nodes {
		if want[n.Kind] {
			out = append(out, n)
		}
	}
	return out
}

// Impact returns every node reachable from id along outgoing edges: what a
// change of id (a decision, a constraint, a container) touches.
func (ix Index) Impact(id string) []string {
	seen := map[string]bool{id: true}
	queue := []string{id}
	var out []string
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range ix.Out[cur] {
			if !seen[e.To] {
				seen[e.To] = true
				out = append(out, e.To)
				queue = append(queue, e.To)
			}
		}
	}
	sort.Strings(out)
	return out
}
