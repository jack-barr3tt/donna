package tools

import (
	"context"
	"encoding/json"
)

// Tool is one allow-listed tool on a healthy server.
type Tool struct {
	Server      string
	Name        string
	Description string
	InputSchema json.RawMessage
	Access      Access
	Approval    string
	Trust       Trust
	Note        string
}

// Call is one tool invocation.
type Call struct {
	Server    string
	Tool      string
	Arguments json.RawMessage
	Context   CallContext
}

// CallContext is sent as MCP _meta to Donna's own servers.
type CallContext struct {
	ThreadID string
	CallID   string
	Approved bool
	Trust    Trust
	URLs     []string
}

// Result is a tool result as text, cut to the configured token limit.
type Result struct {
	Text    string
	Trust   Trust
	IsError bool
}

// ServerStatus is one server as GET /tools reports it.
type ServerStatus struct {
	Name      string
	Healthy   bool
	Error     string
	Trust     Trust
	Note      string
	Own       bool
	URL       string
	Auth      string
	TokenSet  bool
	Template  string
	Transport string
	Command   string
	Args      []string
	Env       []EnvVar
	Tools     []ToolStatus
}

// ToolStatus is one stored tool on a server, including when the server is down.
type ToolStatus struct {
	Name           string
	Description    string
	Access         Access
	Approval       string
	ApprovalSource string
	Enabled        bool
	ApprovedCount  int
	RejectedCount  int
}

// Reader lists tools and runs pure ones. It refuses an impure tool.
type Reader interface {
	List() []Tool
	Call(ctx context.Context, call Call) (Result, error)
}

// Executor runs a tool call from an approved plan.
type Executor interface {
	Call(ctx context.Context, call Call) (Result, error)
}
