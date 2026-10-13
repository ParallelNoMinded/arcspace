package codegraph

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

var httpMethods = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true, "options": true}

// Operations returns "METHOD /path" of an OpenAPI spec (YAML or JSON).
func Operations(spec string) ([]string, error) {
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal([]byte(spec), &doc); err != nil {
		return nil, fmt.Errorf("openapi: %w", err)
	}
	var out []string
	for path, ops := range doc.Paths {
		for method := range ops {
			if httpMethods[strings.ToLower(method)] {
				out = append(out, strings.ToUpper(method)+" "+path)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

var paramRe = regexp.MustCompile(`\{[^}]*\}|:[A-Za-z_]\w*`)

// opKey normalizes an operation: lower case, path params as {}, no trailing
// slash ("GET /projects/{projectId}/" ≡ "get /projects/:id").
func opKey(op string) string {
	method, path, _ := strings.Cut(strings.TrimSpace(op), " ")
	path = paramRe.ReplaceAllString(strings.ToLower(strings.TrimSpace(path)), "{}")
	if len(path) > 1 {
		path = strings.TrimSuffix(path, "/")
	}
	return strings.ToLower(method) + " " + path
}

// sameOp: equal keys, or one path is the other with a base prefix
// (designed "/projects" vs implemented "/api/v1/projects").
func sameOp(a, b string) bool {
	ka, kb := opKey(a), opKey(b)
	if ka == kb {
		return true
	}
	ma, pa, _ := strings.Cut(ka, " ")
	mb, pb, _ := strings.Cut(kb, " ")
	if ma != mb {
		return false
	}
	if len(pa) < len(pb) {
		pa, pb = pb, pa
	}
	return pb != "/" && strings.HasSuffix(pa, pb) && strings.Count(pb, "/") >= 1 && pa[len(pa)-len(pb)-1] != '{'
}
