// Package codegraph compares the designed architecture (internal/archgraph)
// with what the code actually has. The code side comes from external tools
// as plain artifacts: a C4 model in Structurizr DSL (e.g. `repowise export
// --format structurizr`, or any other exporter) and the OpenAPI spec of the
// implementation. ArcSpace never links those tools in: swapping repowise for
// another code indexer changes nothing here.
package codegraph

import (
	"fmt"
	"strings"
)

// Element is a C4 element of the code model.
type Element struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // person | softwareSystem | container | component
	Name   string `json:"name"`
	Tech   string `json:"tech,omitempty"`
	Parent string `json:"parent,omitempty"`
}

// Relation is a dependency between elements.
type Relation struct {
	From string `json:"from"`
	To   string `json:"to"`
	Desc string `json:"desc,omitempty"`
	Tech string `json:"tech,omitempty"`
}

// Model is the code-side C4 model.
type Model struct {
	Elements  []Element  `json:"elements"`
	Relations []Relation `json:"relations"`
}

// OfKind returns elements of the kind.
func (m Model) OfKind(kind string) []Element {
	var out []Element
	for _, e := range m.Elements {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

var elementKinds = map[string]bool{"person": true, "softwareSystem": true, "softwaresystem": true, "container": true, "component": true}

// skipBlocks — blocks without model elements (views, styles, deployment).
var skipBlocks = map[string]bool{"views": true, "styles": true, "configuration": true, "deploymentEnvironment": true, "branding": true, "terminology": true, "properties": true, "perspectives": true}

// ParseStructurizr reads the model part of a Structurizr DSL workspace:
// people, software systems, containers, components and relationships
// (explicit "a -> b" and implicit "-> b" inside an element). Views, styles
// and deployment blocks are skipped.
func ParseStructurizr(dsl string) (Model, error) {
	var m Model
	type frame struct {
		elem string // element id; "" — a non-element block
		skip bool
	}
	var stack []frame
	idents := map[string]string{} // identifier → element id
	type pendingRel struct{ from, to, desc, tech string }
	var rels []pendingRel
	current := func() (string, bool) {
		for i := len(stack) - 1; i >= 0; i-- {
			if stack[i].skip {
				return "", true
			}
			if stack[i].elem != "" {
				return stack[i].elem, false
			}
		}
		return "", false
	}
	n := 0
	for lineNo, raw := range strings.Split(stripBlockComments(dsl), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		toks, err := tokenize(line)
		if err != nil {
			return Model{}, fmt.Errorf("structurizr: line %d: %w", lineNo+1, err)
		}
		if len(toks) == 0 {
			continue
		}
		parent, skipping := current()
		opens := toks[len(toks)-1] == "{"
		if opens {
			toks = toks[:len(toks)-1]
		}
		if len(toks) == 1 && toks[0] == "}" {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		push := func(elem string, skip bool) {
			if opens {
				stack = append(stack, frame{elem: elem, skip: skip})
			}
		}
		if skipping {
			push("", true)
			continue
		}
		ident := ""
		if len(toks) >= 3 && toks[1] == "=" {
			ident, toks = toks[0], toks[2:]
		}
		switch {
		case len(toks) > 0 && skipBlocks[toks[0]]:
			push("", true)
		case len(toks) >= 2 && elementKinds[toks[0]]:
			n++
			kind := toks[0]
			if kind == "softwaresystem" {
				kind = "softwareSystem"
			}
			args := unquoteAll(toks[1:])
			e := Element{ID: fmt.Sprintf("e%d", n), Kind: kind, Name: at(args, 0), Parent: parent}
			if kind == "container" || kind == "component" {
				e.Tech = at(args, 2)
			}
			m.Elements = append(m.Elements, e)
			if ident != "" {
				idents[ident] = e.ID
				if parent != "" {
					for pid, eid := range idents {
						if eid == parent {
							idents[pid+"."+ident] = e.ID
						}
					}
				}
			}
			push(e.ID, false)
		case len(toks) >= 2 && toks[0] == "->":
			args := unquoteAll(toks[2:])
			rels = append(rels, pendingRel{from: "@" + parent, to: toks[1], desc: at(args, 0), tech: at(args, 1)})
			push("", false)
		case len(toks) >= 3 && toks[1] == "->":
			args := unquoteAll(toks[3:])
			rels = append(rels, pendingRel{from: toks[0], to: toks[2], desc: at(args, 0), tech: at(args, 1)})
			push("", false)
		default: // model, workspace, group, enterprise, tags, description…
			push("", false)
		}
	}
	resolve := func(ref string) string {
		if strings.HasPrefix(ref, "@") {
			return ref[1:]
		}
		if id, ok := idents[ref]; ok {
			return id
		}
		if i := strings.LastIndex(ref, "."); i >= 0 {
			return idents[ref[i+1:]]
		}
		return ""
	}
	for _, r := range rels {
		from, to := resolve(r.from), resolve(r.to)
		if from != "" && to != "" {
			m.Relations = append(m.Relations, Relation{From: from, To: to, Desc: r.desc, Tech: r.tech})
		}
	}
	return m, nil
}

func at(xs []string, i int) string {
	if i < len(xs) {
		return xs[i]
	}
	return ""
}

func unquoteAll(toks []string) []string {
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = strings.TrimSuffix(strings.TrimPrefix(t, `"`), `"`)
	}
	return out
}

// tokenize splits a DSL line into words, quoted strings (kept with quotes),
// "->", "=", "{" and "}".
func tokenize(line string) ([]string, error) {
	var out []string
	for i := 0; i < len(line); {
		c := line[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '"':
			j := i + 1
			for j < len(line) && (line[j] != '"' || line[j-1] == '\\') {
				j++
			}
			if j >= len(line) {
				return nil, fmt.Errorf("unterminated string")
			}
			out = append(out, strings.ReplaceAll(line[i:j+1], `\"`, `"`))
			i = j + 1
		case c == '{' || c == '}' || c == '=':
			out = append(out, string(c))
			i++
		case c == '-' && i+1 < len(line) && line[i+1] == '>':
			out = append(out, "->")
			i += 2
		case c == '/' && i+1 < len(line) && line[i+1] == '/':
			return out, nil
		default:
			j := i
			for j < len(line) && !strings.ContainsRune(" \t\r\"{}=", rune(line[j])) && !(line[j] == '-' && j+1 < len(line) && line[j+1] == '>') {
				j++
			}
			out = append(out, line[i:j])
			i = j
		}
	}
	return out, nil
}

func stripBlockComments(s string) string {
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			return s
		}
		j := strings.Index(s[i+2:], "*/")
		if j < 0 {
			return s[:i]
		}
		// Keep line count: block comments may span lines.
		s = s[:i] + strings.Repeat("\n", strings.Count(s[i:i+2+j+2], "\n")) + s[i+2+j+2:]
	}
}
