package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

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

func builtinReadFile(ctx context.Context, raw json.RawMessage) (*mcp.CallToolResult, error) {
	var args readFileArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid args: " + err.Error()), nil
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
	entries, err := os.ReadDir(args.Path)
	if err != nil {
		return errorResult("read dir error: " + err.Error()), nil
	}
	var lines []string
	for _, e := range entries {
		suffix := ""
		if e.IsDir() {
			suffix = "/"
		}
		lines = append(lines, e.Name()+suffix)
	}
	return &mcp.CallToolResult{
		Content: []mcp.ToolResultContent{{Type: "text", Text: strings.Join(lines, "\n")}},
	}, nil
}

func errorResult(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.ToolResultContent{{Type: "text", Text: msg}},
	}
}
