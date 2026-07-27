package mcp

// JSON-RPC message
type JSONRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type JSONRPCResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      int         `json:"id"`
	Result  any         `json:"result,omitempty"`
	Error   *RPCError   `json:"error,omitempty"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// MCP Initialize
type InitResult struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    *Capabilities  `json:"capabilities"`
	ServerInfo      *ServerInfo    `json:"serverInfo"`
}

type Capabilities struct {
	Tools      *ToolCapability      `json:"tools,omitempty"`
	Resources  *ResourceCapability  `json:"resources,omitempty"`
	Prompts    *PromptCapability    `json:"prompts,omitempty"`
}

type ToolCapability struct {
	ListChanged bool `json:"listChanged"`
}

type ResourceCapability struct {
	ListChanged bool `json:"listChanged"`
	Subscribe   bool `json:"subscribe"`
}

type PromptCapability struct {
	ListChanged bool `json:"listChanged"`
}

type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// MCP Tools
type Tool struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	InputSchema InputSchema `json:"inputSchema"`
}

type InputSchema struct {
	Type       string     `json:"type"`
	Properties map[string]ToolProperty `json:"properties,omitempty"`
	Required   []string   `json:"required,omitempty"`
}

type ToolProperty struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

type ToolsListResult struct {
	Tools []Tool `json:"tools"`
}

// MCP Resources
type Resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
}

type ResourcesListResult struct {
	Resources []Resource `json:"resources"`
}

// MCP Prompts
type Prompt struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Arguments   []PromptArgument `json:"arguments,omitempty"`
}

type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

type PromptsListResult struct {
	Prompts []Prompt `json:"prompts"`
}

// Tool call
type ToolCall struct {
	Name      string `json:"name"`
	Arguments any    `json:"arguments"`
}

type CallToolResult struct {
	Content []ToolResultContent `json:"content"`
	IsError bool                `json:"isError,omitempty"`
}

type ToolResultContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}
