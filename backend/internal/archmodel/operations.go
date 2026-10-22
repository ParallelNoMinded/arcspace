package archmodel

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"arcspace/backend/internal/c4puml"
)

// ArchOperation — операция API.
type Operation struct {
	ID          string   `json:"id"`
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	Summary     string   `json:"summary,omitempty"`
	ContainerID string   `json:"containerId"`
	Tables      []string `json:"tables,omitempty"`
	Stories     []string `json:"stories,omitempty"`
}

var opMethods = map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true}

// NormalizeOperations — канонические id, известные методы, путь с «/»,
// владелец — сервис модели, таблицы — из модели, без дублей метод+путь.
func (m *Model) NormalizeOperations() {
	owners := map[string]bool{}
	firstService := ""
	for _, c := range m.Containers {
		if c.Kind == KindService || c.Kind == KindUI {
			owners[c.ID] = true
			if firstService == "" && c.Kind == KindService {
				firstService = c.ID
			}
		}
	}
	tables := map[string]bool{}
	for _, t := range m.Tables {
		tables[t.ID] = true
	}
	seen := map[string]bool{}
	ids := map[string]bool{}
	var out []Operation
	for _, op := range m.Operations {
		op.Method = strings.ToUpper(strings.TrimSpace(op.Method))
		op.Path = pathCleanRe.ReplaceAllString(strings.TrimSpace(op.Path), "")
		if !strings.HasPrefix(op.Path, "/") {
			op.Path = "/" + op.Path
		}
		if len(op.Path) > 1 {
			op.Path = strings.TrimSuffix(op.Path, "/")
		}
		if !opMethods[op.Method] || op.Path == "/" || seen[op.Method+" "+op.Path] {
			continue
		}
		seen[op.Method+" "+op.Path] = true
		op.ID = c4puml.CanonID(op.ID)
		if op.ID == "" || ids[op.ID] {
			op.ID = c4puml.CanonID(strings.ToLower(op.Method) + "_" + op.Path)
		}
		ids[op.ID] = true
		op.Summary = CleanText(op.Summary)
		if op.ContainerID = c4puml.CanonID(op.ContainerID); !owners[op.ContainerID] {
			op.ContainerID = firstService
		}
		var ts []string
		for _, t := range op.Tables {
			if t = c4puml.CanonID(t); tables[t] {
				ts = append(ts, t)
			}
		}
		op.Tables = ts
		var ss []string
		for _, s := range op.Stories {
			if s = strings.TrimSpace(s); s != "" {
				ss = append(ss, s)
			}
		}
		op.Stories = ss
		out = append(out, op)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Method < out[j].Method
	})
	m.Operations = out
}

// openAPIType — тип OpenAPI для типа поля таблицы.
func openAPIType(sqlType string) (typ, format string) {
	t := strings.ToUpper(sqlType)
	switch {
	case strings.Contains(t, "UUID"):
		return "string", "uuid"
	case strings.Contains(t, "TIMESTAMP"), strings.Contains(t, "DATETIME"):
		return "string", "date-time"
	case strings.Contains(t, "DATE"):
		return "string", "date"
	case strings.Contains(t, "BOOL"):
		return "boolean", ""
	case strings.Contains(t, "INT"), strings.Contains(t, "SERIAL"):
		return "integer", ""
	case strings.Contains(t, "NUMERIC"), strings.Contains(t, "DECIMAL"), strings.Contains(t, "FLOAT"),
		strings.Contains(t, "DOUBLE"), strings.Contains(t, "REAL"), strings.Contains(t, "MONEY"):
		return "number", ""
	case strings.Contains(t, "JSON"):
		return "object", ""
	}
	return "string", ""
}

// yq — скаляр YAML (JSON-строка — валидный YAML).
func yq(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// schemaName — имя схемы компонента для таблицы.
func schemaName(t Table) string {
	parts := strings.Split(t.ID, "_")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}

// RenderAPISpec — контракт OpenAPI 3 из операций и таблиц модели.
func RenderAPISpec(m *Model) string {
	tables := map[string]Table{}
	for _, t := range m.Tables {
		tables[t.ID] = t
	}
	var b strings.Builder
	b.WriteString("openapi: 3.0.3\ninfo:\n")
	b.WriteString("  title: " + yq(m.System.Name+" API") + "\n  version: \"1.0\"\n")
	if m.System.Description != "" {
		b.WriteString("  description: " + yq(m.System.Description) + "\n")
	}
	b.WriteString("paths:\n")
	byPath := map[string][]Operation{}
	var paths []string
	for _, op := range m.Operations {
		if _, ok := byPath[op.Path]; !ok {
			paths = append(paths, op.Path)
		}
		byPath[op.Path] = append(byPath[op.Path], op)
	}
	sort.Strings(paths)
	used := map[string]bool{}
	for _, p := range paths {
		b.WriteString("  " + p + ":\n")
		for _, op := range byPath[p] {
			b.WriteString("    " + strings.ToLower(op.Method) + ":\n")
			b.WriteString("      operationId: " + op.ID + "\n")
			if op.Summary != "" {
				b.WriteString("      summary: " + yq(op.Summary) + "\n")
			}
			if op.ContainerID != "" {
				b.WriteString("      tags:\n        - " + op.ContainerID + "\n")
			}
			if len(op.Stories) > 0 {
				b.WriteString("      x-stories:\n")
				for _, s := range op.Stories {
					if plainScalarRe.MatchString(s) {
						b.WriteString("        - " + s + "\n") // id истории — без кавычек, как в спеках LLM
					} else {
						b.WriteString("        - " + yq(s) + "\n")
					}
				}
			}
			var params []string
			for _, seg := range strings.Split(op.Path, "/") {
				if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
					params = append(params, strings.Trim(seg, "{}"))
				}
			}
			if len(params) > 0 {
				b.WriteString("      parameters:\n")
				for _, pn := range params {
					b.WriteString("        - name: " + pn + "\n          in: path\n          required: true\n          schema:\n            type: string\n")
				}
			}
			ref := ""
			if len(op.Tables) > 0 {
				if t, ok := tables[op.Tables[0]]; ok {
					ref = "#/components/schemas/" + schemaName(t)
					used[t.ID] = true
				}
			}
			if ref != "" && (op.Method == "POST" || op.Method == "PUT" || op.Method == "PATCH") {
				b.WriteString("      requestBody:\n        required: true\n        content:\n          application/json:\n            schema:\n              $ref: '" + ref + "'\n")
			}
			b.WriteString("      responses:\n")
			switch {
			case op.Method == "DELETE":
				b.WriteString("        '204':\n          description: Удалено\n")
			case ref != "" && op.Method == "GET" && len(params) == 0:
				b.WriteString("        '200':\n          description: OK\n          content:\n            application/json:\n              schema:\n                type: array\n                items:\n                  $ref: '" + ref + "'\n")
			case ref != "":
				b.WriteString("        '200':\n          description: OK\n          content:\n            application/json:\n              schema:\n                $ref: '" + ref + "'\n")
			default:
				b.WriteString("        '200':\n          description: OK\n")
			}
		}
	}
	if len(used) > 0 {
		b.WriteString("components:\n  schemas:\n")
		for _, t := range m.Tables {
			if !used[t.ID] {
				continue
			}
			b.WriteString("    " + schemaName(t) + ":\n      type: object\n")
			if t.Name != "" {
				b.WriteString("      description: " + yq(t.Name) + "\n")
			}
			var required []string
			if len(t.Fields) > 0 {
				b.WriteString("      properties:\n")
			}
			for _, f := range t.Fields {
				typ, format := openAPIType(f.Type)
				b.WriteString("        " + f.Name + ":\n          type: " + typ + "\n")
				if format != "" {
					b.WriteString("          format: " + format + "\n")
				}
				if len(f.Enum) > 0 {
					b.WriteString("          enum:\n")
					for _, v := range f.Enum {
						b.WriteString("            - " + yq(v) + "\n")
					}
				}
				if f.NotNull || f.PK {
					required = append(required, f.Name)
				}
			}
			if len(required) > 0 {
				b.WriteString("      required:\n")
				for _, r := range required {
					b.WriteString("        - " + r + "\n")
				}
			}
		}
	}
	return b.String()
}

var (
	pathCleanRe   = regexp.MustCompile(`[^A-Za-z0-9_{}/\-.]`)
	plainScalarRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.\-]*$`)
)
