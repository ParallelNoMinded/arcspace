package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"arcspace/backend/internal/db"
	"arcspace/backend/internal/gpucalc"
	"arcspace/backend/internal/mcp"
)

type readFileArgs struct {
	Path string `json:"path"`
}

type grepSearchArgs struct {
	Pattern string `json:"pattern"`
	Include string `json:"include,omitempty"`
}

type listDirArgs struct {
	Path string `json:"path"`
}

type listProjectsArgs struct{}

type getProjectArgs struct {
	ID string `json:"id"`
}

type normativeLookupArgs struct {
	Query string `json:"query"`
}

type calculatorArgs struct {
	TargetRPS     float64 `json:"target_rps"`
	ContextLen    int     `json:"context_length"`
	Quant         int     `json:"quant"`
	OutputTokens  int     `json:"output_tokens"`
	Mode          string  `json:"mode"`
	MaxLatencySLA float64 `json:"max_latency_sla"`
	MaxGPUs       int     `json:"max_gpus"`
	ModelIDs      string  `json:"model_ids"`
}

type writeFileArgs struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type createDirArgs struct {
	Path string `json:"path"`
}

type renameArgs struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type deleteArgs struct {
	Path string `json:"path"`
}

// deniedNames — каталоги и файлы, недоступные инструментам в любом месте workspace.
var deniedNames = []string{
	".env", ".git", "node_modules", "dist",
	"secret.yaml", "secret.yml",
	".gitlab-token", ".npmrc", ".pypirc", ".netrc",
	".ssh", ".aws", ".kube",
}

func isDeniedName(name string) bool {
	low := strings.ToLower(name)
	for _, d := range deniedNames {
		if low == d {
			return true
		}
	}
	return strings.HasPrefix(low, "id_rsa") ||
		strings.HasPrefix(low, "id_ed25519") ||
		strings.HasPrefix(low, "id_dsa") ||
		strings.HasPrefix(low, "id_ecdsa")
}

func safePath(path string) error {
	if path == "" {
		return fmt.Errorf("path is required")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("cannot resolve path: %w", err)
	}
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("cannot determine working directory: %w", err)
	}
	rel, err := filepath.Rel(wd, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path %q is outside the workspace", path)
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == ".." || isDeniedName(part) {
			return fmt.Errorf("path %q is not allowed", path)
		}
	}
	return nil
}

func builtinReadFile(ctx context.Context, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var args readFileArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid args: " + err.Error()), nil
	}
	if err := safePath(args.Path); err != nil {
		return errorResult(err.Error()), nil
	}
	data, err := os.ReadFile(args.Path)
	if err != nil {
		return errorResult("read error: " + err.Error()), nil
	}
	return &mcp.CallToolResult{
		Content: []mcp.ToolResultContent{{Type: "text", Text: string(data)}},
	}, nil
}

func builtinGrepSearch(ctx context.Context, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var args grepSearchArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid args: " + err.Error()), nil
	}
	re, err := regexp.Compile(args.Pattern)
	if err != nil {
		return errorResult("invalid regex: " + err.Error()), nil
	}
	var results []string
	filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if args.Include != "" {
			match, _ := filepath.Match(args.Include, filepath.Base(path))
			if !match {
				return nil
			}
		}
		if strings.HasPrefix(filepath.Base(path), ".") {
			return nil
		}
		if strings.HasPrefix(path, "node_modules") || strings.HasPrefix(path, ".git") || strings.HasPrefix(path, "dist") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if re.MatchString(line) {
				results = append(results, filepath.ToSlash(path)+":"+fmt.Sprintf("%d", i+1)+": "+strings.TrimSpace(line))
			}
		}
		if len(results) > 200 {
			return filepath.SkipAll
		}
		return nil
	})
	text := strings.Join(results, "\n")
	if text == "" {
		text = "no matches found"
	}
	return &mcp.CallToolResult{
		Content: []mcp.ToolResultContent{{Type: "text", Text: text}},
	}, nil
}

func builtinListDir(ctx context.Context, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var args listDirArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid args: " + err.Error()), nil
	}
	if err := safePath(args.Path); err != nil {
		return errorResult(err.Error()), nil
	}
	entries, err := os.ReadDir(args.Path)
	if err != nil {
		return errorResult("read dir error: " + err.Error()), nil
	}
	var lines []string
	for _, e := range entries {
		suffix := ""
		if e.IsDir() {
			suffix = "/"
		} else if e.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(filepath.Join(args.Path, e.Name())); err == nil && info.IsDir() {
				suffix = "/"
			}
		}
		lines = append(lines, e.Name()+suffix)
	}
	return &mcp.CallToolResult{
		Content: []mcp.ToolResultContent{{Type: "text", Text: strings.Join(lines, "\n")}},
	}, nil
}

func builtinListProjects(dbConn *db.Client) mcp.BuiltinFunc {
	return func(ctx context.Context, raw json.RawMessage) (*mcp.CallToolResult, error) {
		if dbConn == nil {
			return errorResult("database not available"), nil
		}
		rows, err := dbConn.Pool.Query(ctx,
			`SELECT id, author, requirements, created_at, updated_at FROM saved_projects ORDER BY updated_at DESC LIMIT 50`)
		if err != nil {
			return errorResult("query error: " + err.Error()), nil
		}
		defer rows.Close()

		var sb strings.Builder
		for rows.Next() {
			var id, author, req string
			var createdAt, updatedAt interface{}
			if err := rows.Scan(&id, &author, &req, &createdAt, &updatedAt); err != nil {
				continue
			}
			desc := req
			if len(desc) > 120 {
				desc = desc[:120] + "..."
			}
			sb.WriteString(fmt.Sprintf("- %s | author: %s | %s\n", id, author, desc))
		}
		if sb.Len() == 0 {
			return &mcp.CallToolResult{
				Content: []mcp.ToolResultContent{{Type: "text", Text: "no projects found"}},
			}, nil
		}
		return &mcp.CallToolResult{
			Content: []mcp.ToolResultContent{{Type: "text", Text: sb.String()}},
		}, nil
	}
}

func builtinGetProject(dbConn *db.Client) mcp.BuiltinFunc {
	return func(ctx context.Context, raw json.RawMessage) (*mcp.CallToolResult, error) {
		if dbConn == nil {
			return errorResult("database not available"), nil
		}
		var args getProjectArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return errorResult("invalid args: " + err.Error()), nil
		}

		var id, author, req string
		var resultJSON *string
		var createdAt, updatedAt interface{}
		err := dbConn.Pool.QueryRow(ctx,
			`SELECT id, author, requirements, result, created_at, updated_at FROM saved_projects WHERE id = $1`, args.ID,
		).Scan(&id, &author, &req, &resultJSON, &createdAt, &updatedAt)
		if err != nil {
			return errorResult("project not found: " + err.Error()), nil
		}

		out := fmt.Sprintf("ID: %s\nAuthor: %s\nRequirements:\n%s\n", id, author, req)
		if resultJSON != nil && *resultJSON != "" {
			var pretty map[string]interface{}
			if json.Unmarshal([]byte(*resultJSON), &pretty) == nil {
				formatted, _ := json.MarshalIndent(pretty, "", "  ")
				out += "\nAnalysis:\n" + string(formatted)
			}
		}
		return &mcp.CallToolResult{
			Content: []mcp.ToolResultContent{{Type: "text", Text: out}},
		}, nil
	}
}

func errorResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.ToolResultContent{{Type: "text", Text: msg}},
	}
}

func builtinNormativeLookup(dbConn *db.Client) mcp.BuiltinFunc {
	return func(ctx context.Context, raw json.RawMessage) (*mcp.CallToolResult, error) {
		if dbConn == nil || dbConn.Pool == nil {
			return errorResult("database not available"), nil
		}
		var args normativeLookupArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return errorResult("invalid args: " + err.Error()), nil
		}

		query := "%" + args.Query + "%"
		rows, err := dbConn.Pool.Query(ctx, `
			SELECT nt.id, nt.title, nt.base_hours, c.name AS category, dl.name AS difficulty,
			       nt.dor, nt.dod, nt.risks_blockers, nt.scale_description
			FROM normative_tasks nt
			LEFT JOIN categories c ON c.id = nt.category_id
			LEFT JOIN difficulty_levels dl ON dl.id = nt.difficulty_level_id
			WHERE nt.id ILIKE $1 OR nt.title ILIKE $1
			ORDER BY nt.id
			LIMIT 20`, query)
		if err != nil {
			return errorResult("query error: " + err.Error()), nil
		}
		defer rows.Close()

		var sb strings.Builder
		count := 0
		for rows.Next() {
			var id, title, category, difficulty, dor, dod, risks, scale string
			var baseHours float64
			if err := rows.Scan(&id, &title, &baseHours, &category, &difficulty, &dor, &dod, &risks, &scale); err != nil {
				continue
			}
			sb.WriteString(fmt.Sprintf("### %s\n", id))
			sb.WriteString(fmt.Sprintf("Title: %s\n", title))
			sb.WriteString(fmt.Sprintf("Category: %s | Difficulty: %s | Base Hours: %.0f\n", category, difficulty, baseHours))
			if dor != "" {
				sb.WriteString(fmt.Sprintf("DOR: %s\n", dor))
			}
			if dod != "" {
				sb.WriteString(fmt.Sprintf("DOD: %s\n", dod))
			}
			if risks != "" {
				sb.WriteString(fmt.Sprintf("Risks: %s\n", risks))
			}
			sb.WriteString("\n")
			count++
		}
		if count == 0 {
			return &mcp.CallToolResult{
				Content: []mcp.ToolResultContent{{Type: "text", Text: "No normative tasks found matching: " + args.Query}},
			}, nil
		}
		return &mcp.CallToolResult{
			Content: []mcp.ToolResultContent{{Type: "text", Text: sb.String()}},
		}, nil
	}
}

func builtinCalculator(dbConn *db.Client) mcp.BuiltinFunc {
	return func(ctx context.Context, raw json.RawMessage) (*mcp.CallToolResult, error) {
		if dbConn == nil || dbConn.Pool == nil {
			return errorResult("database not available"), nil
		}
		var args calculatorArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return errorResult("invalid args: " + err.Error()), nil
		}

		repo := gpucalc.NewRepo(dbConn.Pool)
		models, err := repo.ListModels(ctx)
		if err != nil {
			return errorResult("failed to list models: " + err.Error()), nil
		}
		gpus, err := repo.ListGPUs(ctx)
		if err != nil {
			return errorResult("failed to list GPUs: " + err.Error()), nil
		}

		var modelIDs []string
		if args.ModelIDs != "" {
			for _, s := range strings.Split(args.ModelIDs, ",") {
				if id := strings.TrimSpace(s); id != "" {
					modelIDs = append(modelIDs, id)
				}
			}
		}

		req := gpucalc.CalculateRequest{
			TargetRPS:     args.TargetRPS,
			ContextLen:    args.ContextLen,
			Quant:         args.Quant,
			OutputTokens:  args.OutputTokens,
			Mode:          args.Mode,
			MaxLatencySLA: args.MaxLatencySLA,
			MaxGPUs:       args.MaxGPUs,
			ModelIDs:      modelIDs,
		}

		results := gpucalc.CalculateSizing(req, models, gpus)
		if len(results) == 0 {
			return &mcp.CallToolResult{
				Content: []mcp.ToolResultContent{{Type: "text", Text: "No results"}},
			}, nil
		}

		data, _ := json.MarshalIndent(results, "", "  ")
		return &mcp.CallToolResult{
			Content: []mcp.ToolResultContent{{Type: "text", Text: string(data)}},
		}, nil
	}
}

func builtinWriteFile(ctx context.Context, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var args writeFileArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid args: " + err.Error()), nil
	}
	if args.Path == "" {
		return errorResult("path is required"), nil
	}
	if err := safePath(args.Path); err != nil {
		return errorResult(err.Error()), nil
	}
	if err := os.MkdirAll(filepath.Dir(args.Path), 0755); err != nil {
		return errorResult("mkdir error: " + err.Error()), nil
	}
	if err := os.WriteFile(args.Path, []byte(args.Content), 0644); err != nil {
		return errorResult("write error: " + err.Error()), nil
	}
	return &mcp.CallToolResult{
		Content: []mcp.ToolResultContent{{Type: "text", Text: "ok"}},
	}, nil
}

func builtinCreateDir(ctx context.Context, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var args createDirArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid args: " + err.Error()), nil
	}
	if args.Path == "" {
		return errorResult("path is required"), nil
	}
	if err := safePath(args.Path); err != nil {
		return errorResult(err.Error()), nil
	}
	if err := os.MkdirAll(args.Path, 0755); err != nil {
		return errorResult("mkdir error: " + err.Error()), nil
	}
	return &mcp.CallToolResult{
		Content: []mcp.ToolResultContent{{Type: "text", Text: "ok"}},
	}, nil
}

func builtinRename(ctx context.Context, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var args renameArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid args: " + err.Error()), nil
	}
	if args.From == "" || args.To == "" {
		return errorResult("from and to are required"), nil
	}
	if err := safePath(args.From); err != nil {
		return errorResult(err.Error()), nil
	}
	if err := safePath(args.To); err != nil {
		return errorResult(err.Error()), nil
	}
	if err := os.Rename(args.From, args.To); err != nil {
		return errorResult("rename error: " + err.Error()), nil
	}
	return &mcp.CallToolResult{
		Content: []mcp.ToolResultContent{{Type: "text", Text: "ok"}},
	}, nil
}

func builtinDelete(ctx context.Context, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var args deleteArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid args: " + err.Error()), nil
	}
	if args.Path == "" {
		return errorResult("path is required"), nil
	}
	if err := safePath(args.Path); err != nil {
		return errorResult(err.Error()), nil
	}
	if err := os.RemoveAll(args.Path); err != nil {
		return errorResult("delete error: " + err.Error()), nil
	}
	return &mcp.CallToolResult{
		Content: []mcp.ToolResultContent{{Type: "text", Text: "ok"}},
	}, nil
}

func registerProjectBuiltins(mcpHost *mcp.MCPHost, dbConn *db.Client) {
	if dbConn == nil {
		return
	}
	mcpHost.RegisterBuiltin("builtin", mcp.BuiltinTool{
		Tool: mcp.Tool{
			Name:        "list_projects",
			Description: "List all saved projects with their IDs, authors, and requirements snippets",
			InputSchema: mcp.InputSchema{
				Type:       "object",
				Properties: map[string]mcp.ToolProperty{},
			},
		},
		Fn: builtinListProjects(dbConn),
	})
	mcpHost.RegisterBuiltin("builtin", mcp.BuiltinTool{
		Tool: mcp.Tool{
			Name:        "get_project",
			Description: "Get full project details including requirements and analysis by project ID",
			InputSchema: mcp.InputSchema{
				Type: "object",
				Properties: map[string]mcp.ToolProperty{
					"id": {Type: "string", Description: "Project ID"},
				},
				Required: []string{"id"},
			},
		},
		Fn: builtinGetProject(dbConn),
	})
	mcpHost.RegisterBuiltin("builtin", mcp.BuiltinTool{
		Tool: mcp.Tool{
			Name:        "normative_lookup",
			Description: "Search the normative catalog by ID (SEC-OP-01) or keywords. Returns task details including base hours, DOR, DOD, risks, and category.",
			InputSchema: mcp.InputSchema{
				Type: "object",
				Properties: map[string]mcp.ToolProperty{
					"query": {Type: "string", Description: "Search query — normative ID (e.g. SEC-OP-01) or keywords"},
				},
				Required: []string{"query"},
			},
		},
		Fn: builtinNormativeLookup(dbConn),
	})
	mcpHost.RegisterBuiltin("builtin", mcp.BuiltinTool{
		Tool: mcp.Tool{
			Name:        "get_calculator_results",
			Description: "Calculate GPU sizing for LLM models (physical TTFT/TPOT model). Returns GPU topology, latency breakdown and VRAM per model.",
			InputSchema: mcp.InputSchema{
				Type: "object",
				Properties: map[string]mcp.ToolProperty{
					"target_rps":      {Type: "number", Description: "Target requests per second (optional)"},
					"context_length":  {Type: "integer", Description: "Context length in tokens (optional)"},
					"quant":           {Type: "integer", Description: "Quantization bits (4, 8, 16; default 16)"},
					"output_tokens":   {Type: "integer", Description: "Generation tokens (optional, default 512)"},
					"mode":            {Type: "string", Description: "latency (batch<=8) or throughput (batch<=32) (optional)"},
					"max_latency_sla": {Type: "number", Description: "Max latency SLA in seconds, 0 = none (optional)"},
					"max_gpus":        {Type: "integer", Description: "GPU budget cap; when exceeded the config is trimmed with an honest RPS gap plus deployment strategy and quantization alternatives (optional, 0 = none)"},
					"model_ids":       {Type: "string", Description: "Comma-separated model IDs to calculate (optional, all if empty)"},
				},
			},
		},
		Fn: builtinCalculator(dbConn),
	})
}
