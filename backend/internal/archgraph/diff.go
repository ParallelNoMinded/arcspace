package archgraph

import (
	"fmt"
	"sort"
	"strings"
)

// Change is one difference between two graph revisions.
type Change struct {
	Op     string `json:"op"` // added|removed|changed
	NodeID string `json:"nodeId,omitempty"`
	Edge   *Edge  `json:"edge,omitempty"`
	Field  string `json:"field,omitempty"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Dim    string `json:"dim"`
	// Normal — the change is backed by a decision (planned evolution);
	// otherwise it is abnormal drift and needs a decision or a rollback.
	Normal bool   `json:"normal"`
	Reason string `json:"reason,omitempty"` // the decision id for normal changes
}

// Diff compares base (e.g. the baseline) with next. A change is normal when
// the changed node in next is backed by a decision node that exists in next;
// removals are normal when a decision in next names the removed id in its
// "removes" prop. Locked nodes that changed are always abnormal.
func Diff(base, next Graph) []Change {
	bi, ni := base.Index(), next.Index()
	decisions := map[string]Node{}
	removedBy := map[string]string{}
	for _, d := range next.OfKind(KindDecision) {
		if d.Status == StatusProposed {
			continue
		}
		decisions[d.Provenance.Ref] = d
		decisions[d.ID] = d
		for _, id := range splitList(d.Props["removes"]) {
			removedBy[id] = d.ID
		}
	}
	backed := func(n Node) (bool, string) {
		if n.Provenance.Source != SourceDecision {
			return false, ""
		}
		if d, ok := decisions[n.Provenance.Ref]; ok {
			return true, d.ID
		}
		return false, ""
	}
	var out []Change
	ids := map[string]bool{}
	for id := range bi.Nodes {
		ids[id] = true
	}
	for id := range ni.Nodes {
		ids[id] = true
	}
	sorted := make([]string, 0, len(ids))
	for id := range ids {
		sorted = append(sorted, id)
	}
	sort.Strings(sorted)
	for _, id := range sorted {
		b, inB := bi.Nodes[id]
		n, inN := ni.Nodes[id]
		switch {
		case !inB:
			ok, why := backed(n)
			out = append(out, Change{Op: "added", NodeID: id, After: n.Label, Dim: dimOf(n.Kind), Normal: ok, Reason: why})
		case !inN:
			why, ok := removedBy[id]
			out = append(out, Change{Op: "removed", NodeID: id, Before: b.Label, Dim: dimOf(b.Kind), Normal: ok && b.Status != StatusLocked, Reason: why})
		default:
			for _, f := range nodeFieldDiff(b, n) {
				ok, why := backed(n)
				if b.Status == StatusLocked {
					ok, why = false, ""
				}
				f.NodeID, f.Dim, f.Normal, f.Reason = id, dimOf(n.Kind), ok, why
				out = append(out, f)
			}
		}
	}
	be, ne := map[string]Edge{}, map[string]Edge{}
	for _, e := range base.Edges {
		be[e.key()] = e
	}
	for _, e := range next.Edges {
		ne[e.key()] = e
	}
	edgeDim := func(e Edge) string {
		if n, ok := ni.Nodes[e.From]; ok {
			return dimOf(n.Kind)
		}
		if n, ok := bi.Nodes[e.From]; ok {
			return dimOf(n.Kind)
		}
		return "Связи"
	}
	var ekeys []string
	for k := range be {
		ekeys = append(ekeys, k)
	}
	for k := range ne {
		if _, ok := be[k]; !ok {
			ekeys = append(ekeys, k)
		}
	}
	sort.Strings(ekeys)
	for _, k := range ekeys {
		b, inB := be[k]
		n, inN := ne[k]
		switch {
		case !inB:
			e := n
			ok := e.Provenance.Source == SourceDecision && decisions[e.Provenance.Ref].ID != ""
			out = append(out, Change{Op: "added", Edge: &e, Dim: edgeDim(e), Normal: ok, Reason: e.Provenance.Ref})
		case !inN:
			e := b
			// An edge disappears together with an endpoint: covered by the node change.
			_, fromKept := ni.Nodes[e.From]
			_, toKept := ni.Nodes[e.To]
			if !fromKept || !toKept {
				continue
			}
			out = append(out, Change{Op: "removed", Edge: &e, Dim: edgeDim(e)})
		default:
			if b.Props["protocol"] != n.Props["protocol"] {
				e := n
				ok := e.Provenance.Source == SourceDecision && decisions[e.Provenance.Ref].ID != ""
				out = append(out, Change{Op: "changed", Edge: &e, Field: "protocol", Before: b.Props["protocol"], After: n.Props["protocol"], Dim: "Протоколы", Normal: ok, Reason: e.Provenance.Ref})
			}
		}
	}
	return out
}

func nodeFieldDiff(a, b Node) []Change {
	var out []Change
	if a.Label != b.Label {
		out = append(out, Change{Op: "changed", Field: "label", Before: a.Label, After: b.Label})
	}
	keys := map[string]bool{}
	for k := range a.Props {
		keys[k] = true
	}
	for k := range b.Props {
		keys[k] = true
	}
	var ks []string
	for k := range keys {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	for _, k := range ks {
		if a.Props[k] != b.Props[k] {
			out = append(out, Change{Op: "changed", Field: k, Before: a.Props[k], After: b.Props[k]})
		}
	}
	return out
}

func splitList(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// Summary counts changes per dimension and class, for the drift matrix.
type Summary struct {
	Dim      string `json:"dim"`
	Normal   int    `json:"normal"`
	Abnormal int    `json:"abnormal"`
}

func Summarize(cs []Change) []Summary {
	by := map[string]*Summary{}
	var dims []string
	for _, c := range cs {
		s, ok := by[c.Dim]
		if !ok {
			s = &Summary{Dim: c.Dim}
			by[c.Dim] = s
			dims = append(dims, c.Dim)
		}
		if c.Normal {
			s.Normal++
		} else {
			s.Abnormal++
		}
	}
	sort.Strings(dims)
	out := make([]Summary, 0, len(dims))
	for _, d := range dims {
		out = append(out, *by[d])
	}
	return out
}

func (c Change) String() string {
	target := c.NodeID
	if c.Edge != nil {
		target = fmt.Sprintf("%s -%s-> %s", c.Edge.From, c.Edge.Kind, c.Edge.To)
	}
	return fmt.Sprintf("%s %s %s %q→%q", c.Op, target, c.Field, c.Before, c.After)
}
