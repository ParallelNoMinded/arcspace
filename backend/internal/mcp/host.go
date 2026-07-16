package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type ServerProcess struct {
	Skill   *Skill
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.ReadCloser
	reader  *bufio.Scanner
	mu      sync.Mutex
	msgID   int
	pending map[int]chan JSONRPCResponse
	info    *InitResult
}

// BuiltinFunc is a Go function that serves as an MCP tool
type BuiltinFunc func(ctx context.Context, args json.RawMessage) (*CallToolResult, error)

// BuiltinTool describes a builtin tool
type BuiltinTool struct {
	Tool
	Fn BuiltinFunc
}

type MCPHost struct {
	store    *SkillStore
	servers  map[string]*ServerProcess
	builtins map[string]BuiltinTool
}

func NewMCPHost(store *SkillStore) *MCPHost {
	return &MCPHost{
		store:    store,
		servers:  make(map[string]*ServerProcess),
		builtins: make(map[string]BuiltinTool),
	}
}

// RegisterBuiltin adds a builtin tool under the given skill name
func (h *MCPHost) RegisterBuiltin(skillName string, tool BuiltinTool) {
	h.builtins[skillName+":"+tool.Name] = tool
}

func (h *MCPHost) StartAll(ctx context.Context) error {
	if h.store == nil {
		return nil
	}
	for _, skill := range h.store.Skills {
		initCtx, cancel := context.WithTimeout(ctx, 10*time.Second) // MCP init timeout
		err := h.StartServer(initCtx, skill)
		cancel()
		if err != nil {
			slog.Warn("mcp server start failed", "skill", skill.Name, "error", err)
		}
	}
	return nil
}

func (h *MCPHost) StartServer(ctx context.Context, skill *Skill) error {
	cfg := skill.Config
	if cfg == nil || cfg.Command == "" || cfg.Command == "builtin" {
		return nil // builtin skills don't need a process
	}

	// Check if command exists
	if _, err := exec.LookPath(cfg.Command); err != nil {
		return fmt.Errorf("command %q not found: %w", cfg.Command, err)
	}

	slog.Info("starting MCP server", "skill", skill.Name, "command", cfg.Command)

	cmd := exec.CommandContext(ctx, cfg.Command, cfg.Args...)
	if cfg.Env != nil {
		cmd.Env = make([]string, 0)
		for k, v := range cfg.Env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start process: %w", err)
	}

	sp := &ServerProcess{
		Skill:   skill,
		cmd:     cmd,
		stdin:   stdin,
		stdout:  stdout,
		reader:  bufio.NewScanner(stdout),
		pending: make(map[int]chan JSONRPCResponse),
	}

	// Read stderr in background
	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			slog.Debug("mcp stderr", "skill", skill.Name, "msg", scanner.Text())
		}
	}()

	// Read stdout in background
	go sp.readLoop()

	h.servers[skill.Name] = sp

	// Initialize the server
	info, err := sp.Initialize(ctx)
	if err != nil {
		sp.Close()
		return fmt.Errorf("initialize: %w", err)
	}
	sp.info = info
	skill.Enabled = true

	slog.Info("MCP server initialized",
		"skill", skill.Name,
		"server", info.ServerInfo.Name,
		"version", info.ServerInfo.Version,
		"tools", info.Capabilities.Tools != nil,
	)

	// Discover tools
	tools, err := sp.ListTools(ctx)
	if err != nil {
		slog.Warn("mcp list tools failed", "skill", skill.Name, "error", err)
	} else {
		skill.Tools = tools
		slog.Info("mcp tools discovered", "skill", skill.Name, "count", len(tools))
	}

	return nil
}

func (sp *ServerProcess) readLoop() {
	for sp.reader.Scan() {
		line := sp.reader.Text()

		var resp JSONRPCResponse
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			continue
		}

		sp.mu.Lock()
		ch, ok := sp.pending[resp.ID]
		if ok {
			delete(sp.pending, resp.ID)
		}
		sp.mu.Unlock()

		if ok {
			ch <- resp
		}
	}
}

func (sp *ServerProcess) sendRequest(ctx context.Context, method string, params any) (json.RawMessage, error) {
	sp.mu.Lock()
	sp.msgID++
	id := sp.msgID
	ch := make(chan JSONRPCResponse, 1)
	sp.pending[id] = ch

	req := JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}
	raw, _ := json.Marshal(req)
	raw = append(raw, '\n')
	sp.mu.Unlock()

	if _, err := sp.stdin.Write(raw); err != nil {
		return nil, fmt.Errorf("write: %w", err)
	}

	select {
	case resp := <-ch:
		if resp.Error != nil {
			return nil, fmt.Errorf("rpc error %d: %s", resp.Error.Code, resp.Error.Message)
		}
		if resp.Result == nil {
			return nil, nil
		}
		resultRaw, err := json.Marshal(resp.Result)
		if err != nil {
			return nil, fmt.Errorf("marshal result: %w", err)
		}
		return resultRaw, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (sp *ServerProcess) Initialize(ctx context.Context) (*InitResult, error) {
	result, err := sp.sendRequest(ctx, "initialize", map[string]any{
		"protocolVersion": "2025-03-26",
		"capabilities":    map[string]any{},
		"clientInfo": map[string]string{
			"name":    "arcspace",
			"version": "1.0.0",
		},
	})
	if err != nil {
		return nil, err
	}

	var info InitResult
	if err := json.Unmarshal(result, &info); err != nil {
		return nil, fmt.Errorf("unmarshal init result: %w", err)
	}

	// Send initialized notification
	notif := JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      0,
		Method:  "notifications/initialized",
	}
	raw, _ := json.Marshal(notif)
	raw = append(raw, '\n')
	sp.stdin.Write(raw)

	return &info, nil
}

func (sp *ServerProcess) ListTools(ctx context.Context) ([]Tool, error) {
	result, err := sp.sendRequest(ctx, "tools/list", nil)
	if err != nil {
		return nil, err
	}

	var list ToolsListResult
	if err := json.Unmarshal(result, &list); err != nil {
		return nil, fmt.Errorf("unmarshal tools: %w", err)
	}
	return list.Tools, nil
}

func (sp *ServerProcess) CallTool(ctx context.Context, name string, args any) (*CallToolResult, error) {
	result, err := sp.sendRequest(ctx, "tools/call", map[string]any{
		"name":      name,
		"arguments": args,
	})
	if err != nil {
		return nil, err
	}

	var callResult CallToolResult
	if err := json.Unmarshal(result, &callResult); err != nil {
		return nil, fmt.Errorf("unmarshal call result: %w", err)
	}
	return &callResult, nil
}

func (sp *ServerProcess) Close() {
	sp.stdin.Close()
	sp.cmd.Process.Kill()
	time.Sleep(100 * time.Millisecond)
	sp.cmd.Wait()
}

func (h *MCPHost) StopAll() {
	for name, sp := range h.servers {
		slog.Info("stopping MCP server", "skill", name)
		sp.Close()
	}
}

func (h *MCPHost) CallTool(ctx context.Context, skillName, toolName string, args any) (*CallToolResult, error) {
	key := skillName + ":" + toolName
	if bt, ok := h.builtins[key]; ok {
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, fmt.Errorf("marshal args: %w", err)
		}
		return bt.Fn(ctx, raw)
	}
	sp, ok := h.servers[skillName]
	if !ok {
		return nil, fmt.Errorf("no handler for %s/%s", skillName, toolName)
	}
	return sp.CallTool(ctx, toolName, args)
}

func (h *MCPHost) AllTools() []ToolWithSkill {
	var result []ToolWithSkill
	for name, sp := range h.servers {
		for _, tool := range sp.Skill.Tools {
			result = append(result, ToolWithSkill{
				SkillName: name,
				Tool:      tool,
			})
		}
	}
	for key, bt := range h.builtins {
		parts := strings.SplitN(key, ":", 2)
		if len(parts) == 2 {
			result = append(result, ToolWithSkill{
				SkillName: parts[0],
				Tool:      bt.Tool,
			})
		}
	}
	return result
}

type ToolWithSkill struct {
	SkillName string `json:"skillName"`
	Tool      Tool   `json:"tool"`
}
