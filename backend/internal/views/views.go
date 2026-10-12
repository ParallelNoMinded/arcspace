// Package views renders control views of a project graph: security,
// observability and delivery pipelines. Each view is a projection of the
// graph (internal/archgraph) to PlantUML: deterministic, no LLM. Anything a
// view needs that the graph does not back with a PRD fact or a decision is
// drawn as an explicit gap instead of being invented.
package views

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"arcspace/backend/internal/archgraph"
)

// View is one rendered control view.
type View struct {
	Kind     string    `json:"kind"`
	Title    string    `json:"title"`
	Puml     string    `json:"puml"`
	Summary  string    `json:"summary"`
	Controls []Control `json:"controls"`
}

// Control is one element a view checks for: present with its source, or a gap.
type Control struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Present bool   `json:"present"`
	Detail  string `json:"detail,omitempty"`
	Source  string `json:"source,omitempty"` // PRD section or decision id
}

// Gaps returns the controls that are missing.
func (v View) Gaps() []Control {
	var out []Control
	for _, c := range v.Controls {
		if !c.Present {
			out = append(out, c)
		}
	}
	return out
}

// Kinds lists the views Render knows.
var Kinds = []string{"security", "observability", "pipelines"}

// Render builds the view of the given kind.
func Render(kind string, g archgraph.Graph) (View, error) {
	ctx := newGraphCtx(g)
	switch kind {
	case "security":
		return security(ctx), nil
	case "observability":
		return observability(ctx), nil
	case "pipelines":
		return pipelines(ctx), nil
	}
	return View{}, fmt.Errorf("views: unknown view %q", kind)
}

// statement is a fact or decision the views search for evidence.
type statement struct {
	text string // lower case
	ref  string
	raw  string
}

type graphCtx struct {
	g          archgraph.Graph
	ix         archgraph.Index
	statements []statement
}

func newGraphCtx(g archgraph.Graph) *graphCtx {
	c := &graphCtx{g: g, ix: g.Index()}
	for _, n := range g.Nodes {
		switch n.Kind {
		case archgraph.KindConstraint, archgraph.KindDecision, archgraph.KindPlatform, archgraph.KindEnv,
			archgraph.KindZone, archgraph.KindSecurity, archgraph.KindTelemetry, archgraph.KindPipeline:
			ref := n.Provenance.Ref
			if n.Kind == archgraph.KindDecision {
				ref = strings.TrimPrefix(n.ID, string(archgraph.KindDecision)+":")
			}
			c.statements = append(c.statements, statement{text: strings.ToLower(n.Label + " " + n.Props["dim"]), ref: ref, raw: n.Label})
		}
	}
	return c
}

// find — first statement matching re: (label, source).
func (c *graphCtx) find(re *regexp.Regexp) (string, string, bool) {
	for _, s := range c.statements {
		if re.MatchString(s.text) {
			return s.raw, s.ref, true
		}
	}
	return "", "", false
}

func (c *graphCtx) control(id, name string, re *regexp.Regexp) Control {
	raw, ref, ok := c.find(re)
	return Control{ID: id, Name: name, Present: ok, Detail: raw, Source: ref}
}

func (c *graphCtx) nodes(kinds ...archgraph.Kind) []archgraph.Node { return c.g.OfKind(kinds...) }

var aliasRe = regexp.MustCompile(`[^A-Za-z0-9_]`)

func alias(id string) string { return "n_" + aliasRe.ReplaceAllString(id, "_") }

func quote(s string) string {
	s = strings.Join(strings.Fields(strings.NewReplacer(`"`, "'", "\n", " ").Replace(s)), " ")
	return `"` + s + `"`
}

func label(n archgraph.Node) string {
	if t := n.Props["tech"]; t != "" {
		return n.Label + "\\n[" + t + "]"
	}
	return n.Label
}

// gapNote — PlantUML note with the missing controls of a view.
func gapNote(cs []Control) string {
	var missing []string
	for _, c := range cs {
		if !c.Present {
			missing = append(missing, "• "+c.Name)
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return "legend right\n<b>Не задано в PRD и решениях</b>\n" + strings.Join(missing, "\n") + "\nendlegend\n"
}

func controlLine(c Control) string {
	if !c.Present {
		return c.Name + ": не задано"
	}
	s := c.Name
	if c.Detail != "" {
		s += ": " + c.Detail
	}
	if c.Source != "" {
		s += " (" + c.Source + ")"
	}
	return s
}

func summary(title string, cs []Control) string {
	present := 0
	for _, c := range cs {
		if c.Present {
			present++
		}
	}
	return fmt.Sprintf("%s: задано %d из %d, пробелов %d.", title, present, len(cs), len(cs)-present)
}

func sortedNodes(ns []archgraph.Node) []archgraph.Node {
	sort.Slice(ns, func(i, j int) bool { return ns[i].ID < ns[j].ID })
	return ns
}
