package api

// Операции API в модели архитектуры: метод, путь, сервис-владелец, таблицы и
// истории WBS. LLM строит их один раз по модели и историям, а контракт
// OpenAPI рисуется из них кодом (renderAPISpec) — API больше не расходится с
// ER и историями и не меняется от перегенерации к перегенерации.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"arcspace/backend/internal/ai"
)

// ArchOperation — операция API.
type ArchOperation struct {
	ID          string   `json:"id"`
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	Summary     string   `json:"summary,omitempty"`
	ContainerID string   `json:"containerId"`
	Tables      []string `json:"tables,omitempty"`
	Stories     []string `json:"stories,omitempty"`
}

var opMethods = map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true}

var (
	pathCleanRe   = regexp.MustCompile(`[^A-Za-z0-9_{}/\-.]`)
	plainScalarRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.\-]*$`)
)

// normalizeOperations — канонические id, известные методы, путь с «/»,
// владелец — сервис модели, таблицы — из модели, без дублей метод+путь.
func (m *ArchModel) normalizeOperations() {
	owners := map[string]bool{}
	firstService := ""
	for _, c := range m.Containers {
		if c.Kind == ckService || c.Kind == ckUI {
			owners[c.ID] = true
			if firstService == "" && c.Kind == ckService {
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
	var out []ArchOperation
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
		op.ID = canonID(op.ID)
		if op.ID == "" || ids[op.ID] {
			op.ID = canonID(strings.ToLower(op.Method) + "_" + op.Path)
		}
		ids[op.ID] = true
		op.Summary = cleanText(op.Summary)
		if op.ContainerID = canonID(op.ContainerID); !owners[op.ContainerID] {
			op.ContainerID = firstService
		}
		var ts []string
		for _, t := range op.Tables {
			if t = canonID(t); tables[t] {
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

func buildOperationsPrompt(m *ArchModel, stories []WBSStory, requirements string) string {
	var b strings.Builder
	b.WriteString("## Операции API для модели архитектуры\n\n")
	b.WriteString("Сервисы (владелец операции — один из них, id 1-в-1):\n")
	for _, c := range m.Containers {
		if c.Kind == ckService || c.Kind == ckUI {
			b.WriteString(fmt.Sprintf("- %s «%s» [%s] — %s\n", c.ID, c.Name, c.Tech, c.Description))
		}
	}
	b.WriteString("\nТаблицы (ресурсы и тела запросов — из них, id 1-в-1):\n")
	for _, t := range m.Tables {
		var fs []string
		for _, f := range t.Fields {
			fs = append(fs, f.Name)
		}
		b.WriteString(fmt.Sprintf("- %s «%s»: %s\n", t.ID, t.Name, strings.Join(fs, ", ")))
	}
	b.WriteString("\nИстории WBS (id 1-в-1 в stories):\n")
	for _, s := range stories {
		b.WriteString(fmt.Sprintf("- %s «%s»: %s\n", s.ID, s.Name, truncate(cleanText(s.Description+" "+s.AcceptanceCriteria), 300)))
	}
	b.WriteString("\n## Requirements (PRD)\n" + requirements + "\n\n")
	b.WriteString(`Составь операции REST API системы.
- Каждая история, которую пользователь выполняет через систему, реализуется хотя бы одной операцией; в stories — id историй операции.
- Пути — ресурсы во множественном числе латиницей, параметры в {}: /applications/{id}/approve. Бизнес-действия — отдельные операции (approve, export, upload), не только CRUD.
- containerId — сервис, который реализует операцию; tables — таблицы, которые операция читает или меняет.
- Аутентификация и прочие операции — только если они есть в PRD или паспорте выше.

Return ONLY valid JSON without markdown fences:
{"operations": [{"id": "approve_grade", "method": "POST", "path": "/grades/{id}/approve", "summary": "Утвердить оценку", "containerId": "api", "tables": ["grades"], "stories": ["ST-3"]}]}
`)
	return b.String()
}

// ensureOperations строит операции модели, если их нет. stories — истории
// WBS проекта.
func ensureOperations(ctx context.Context, queue *ai.RequestQueue, router *ai.Router, m *ArchModel, stories []WBSStory, requirements string) (bool, error) {
	if len(m.Operations) > 0 {
		return false, nil
	}
	prompt := buildOperationsPrompt(m, stories, requirements)
	var out struct {
		Operations []ArchOperation `json:"operations"`
	}
	for attempt := 0; ; attempt++ {
		actx := ctx
		if attempt > 0 {
			actx = WithFreshGeneration(ctx)
		}
		raw, err := callArchModelAI(actx, queue, router, prompt, "arch.operations")
		if err != nil {
			return false, err
		}
		out.Operations = nil
		if err = json.Unmarshal([]byte(cleanAIJSON(raw)), &out); err == nil {
			m.Operations = out.Operations
			m.normalizeOperations()
			if len(m.Operations) > 0 {
				return true, nil
			}
		}
		if attempt > 0 {
			if err != nil {
				return false, fmt.Errorf("разбор операций API: %w", err)
			}
			return false, fmt.Errorf("модель не вернула операций API")
		}
	}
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
func schemaName(t ArchTable) string {
	parts := strings.Split(t.ID, "_")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "")
}

// renderAPISpec — контракт OpenAPI 3 из операций и таблиц модели.
func renderAPISpec(m *ArchModel) string {
	tables := map[string]ArchTable{}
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
	byPath := map[string][]ArchOperation{}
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

// absorbSpecEdits — операции, добавленные архитектором в контракт вручную,
// переходят в модель (удаления не втягиваются, как и в схемах).
func absorbSpecEdits(m *ArchModel, spec string) bool {
	if strings.TrimSpace(spec) == "" || len(m.Operations) == 0 || spec == renderAPISpec(m) {
		return false
	}
	have := map[string]bool{}
	for _, op := range m.Operations {
		have[op.Method+" "+op.Path] = true
	}
	added := false
	for op, stories := range specOperations(spec) {
		if have[op] {
			continue
		}
		method, path, _ := strings.Cut(op, " ")
		m.Operations = append(m.Operations, ArchOperation{Method: method, Path: path, Stories: stories})
		added = true
	}
	if added {
		m.normalizeOperations()
	}
	return added
}
