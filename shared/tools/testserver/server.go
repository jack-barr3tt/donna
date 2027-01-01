// Package testserver is a toy MCP server that pretends to manage a pond of
// rubber ducks. It is concrete enough to picture and is not a real Donna
// integration. Later tests reuse it over streamable HTTP and SSE.
package testserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// ServerName is the catalogue name tests use for this toy server.
	ServerName = "pond"
	// ServerNote is the catalogue note that explains the duck pond.
	ServerNote = "Toy MCP server for a pond of rubber ducks."

	ToolSearch   = "ducks_search"
	ToolAdd      = "duck_add"
	ToolCount    = "ducks_count"
	ToolWait     = "duck_wait"
	ToolMeta     = "duck_meta"
	ToolSighting = "duck_sighting"
	ToolWhisper  = "duck_whisper"
	ToolDrain    = "pond_drain"
	ToolRemove   = "duck_remove"
	ToolPhoto    = "duck_photo"
	ToolConfirm  = "duck_confirm"
	ToolAsk      = "duck_ask"
)

const (
	filesExtension = "io.modelcontextprotocol/files"
	maxInlineBytes = 32
)

// Server is a test MCP server that records the last call context it received.
type Server struct {
	mcp *mcp.Server

	mu       sync.Mutex
	lastMeta mcp.Meta
	ducks    []string
	photos   [][]byte
	uploads  map[string][]byte
	pending  map[string]pendingUpload
	confirms int
}

type duckIn struct {
	Name string `json:"name,omitempty"`
}

type duckOut struct {
	Text string `json:"text"`
}

// New returns a duck-pond test server. Pure tools: ducks_search, ducks_count,
// duck_wait, duck_meta, duck_sighting and duck_whisper. Impure tools: duck_add
// and pond_drain. pond_drain is hinted as destructive.
func New() *Server {
	s := &Server{
		uploads: make(map[string][]byte),
		pending: make(map[string]pendingUpload),
	}
	impl := &mcp.Implementation{Name: "duck-pond", Version: "v0.0.1"}
	caps := &mcp.ServerCapabilities{}
	caps.AddExtension(filesExtension, map[string]any{
		"upload":         map[string]any{},
		"maxInlineBytes": maxInlineBytes,
	})
	s.mcp = mcp.NewServer(impl, &mcp.ServerOptions{Capabilities: caps})

	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        ToolSearch,
		Description: "Look up a rubber duck by name.",
	}, s.search)
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        ToolAdd,
		Description: "Add a rubber duck to the pond.",
	}, s.add)
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        ToolRemove,
		Description: "Remove a rubber duck from the pond.",
	}, s.remove)
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        ToolCount,
		Description: "Count the ducks. Fails when the pond is empty.",
	}, s.count)
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        ToolWait,
		Description: "Wait by the pond long enough for a client timeout.",
	}, s.wait)
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        ToolMeta,
		Description: "Return the call _meta as JSON.",
	}, s.meta)
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        ToolSighting,
		Description: "Report a duck sighting from an untrusted passer-by.",
	}, s.sighting)
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        ToolWhisper,
		Description: "A duck-pond tool that is not on the allow-list.",
	}, s.search)

	destructive := true
	mcp.AddTool(s.mcp, &mcp.Tool{
		Name:        ToolDrain,
		Description: "Drain the pond.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &destructive},
	}, s.add)

	s.mcp.AddTool(&mcp.Tool{
		Name:        ToolPhoto,
		Description: "Attach a photo to a rubber duck.",
		InputSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"name": { "type": "string" },
				"file": {
					"type": "object",
					"x-mcp-file": { "accept": ["image/*", "text/plain"], "maxSize": 1048576 },
					"properties": {
						"id": { "type": "string", "minLength": 1, "maxLength": 128 },
						"name": { "type": "string" },
						"mimeType": { "type": "string" },
						"size": { "type": "integer", "minimum": 0 },
						"digest": {
							"type": "object",
							"properties": {
								"algorithm": { "const": "sha-256" },
								"value": { "type": "string" }
							},
							"required": ["algorithm", "value"]
						},
						"data": { "type": "string" }
					},
					"required": ["id", "mimeType", "size"]
				}
			},
			"required": ["name", "file"]
		}`),
	}, s.photo)

	s.mcp.AddTool(&mcp.Tool{
		Name:        ToolConfirm,
		Description: "Add a rubber duck after the user confirms.",
		InputSchema: json.RawMessage(`{
			"type": "object",
			"properties": { "name": { "type": "string" } }
		}`),
	}, s.confirm)

	s.mcp.AddTool(&mcp.Tool{
		Name:        ToolAsk,
		Description: "Ask for a note before adding a rubber duck.",
		InputSchema: json.RawMessage(`{
			"type": "object",
			"properties": { "name": { "type": "string" } }
		}`),
	}, s.ask)

	return s
}

// MCP returns the underlying MCP server.
func (s *Server) MCP() *mcp.Server {
	return s.mcp
}

// Handler serves the server over streamable HTTP.
func (s *Server) Handler() http.Handler {
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return s.mcp
	}, nil)

	mux := http.NewServeMux()
	mux.HandleFunc("/uploads/", s.serveUpload)
	mux.Handle("/", mcpHandler)

	return mux
}

// StatelessHandler serves the server over stateless streamable HTTP, which
// uses the 2026-07-28 protocol and returns input_required from tools/call.
func (s *Server) StatelessHandler() http.Handler {
	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return s.mcp
	}, &mcp.StreamableHTTPOptions{Stateless: true})

	mux := http.NewServeMux()
	mux.HandleFunc("/uploads/", s.serveUpload)
	mux.Handle("/", mcpHandler)

	return mux
}

// SSEHandler serves the server over the legacy SSE transport.
func (s *Server) SSEHandler() http.Handler {
	return mcp.NewSSEHandler(func(*http.Request) *mcp.Server {
		return s.mcp
	}, nil)
}

// LastMeta returns the _meta from the most recent tool call.
func (s *Server) LastMeta() mcp.Meta {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.lastMeta == nil {
		return nil
	}

	out := make(mcp.Meta, len(s.lastMeta))
	for k, v := range s.lastMeta {
		out[k] = v
	}

	return out
}

// Photos returns the file bytes received by duck_photo.
func (s *Server) Photos() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([][]byte, len(s.photos))
	for i, photo := range s.photos {
		out[i] = append([]byte(nil), photo...)
	}

	return out
}

// Confirms returns how many duck_confirm calls completed after approval.
func (s *Server) Confirms() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.confirms
}

// Ducks returns the names recorded by duck_add and pond_drain.
func (s *Server) Ducks() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]string, len(s.ducks))
	copy(out, s.ducks)

	return out
}

func (s *Server) record(req *mcp.CallToolRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if req != nil && req.Params != nil {
		s.lastMeta = req.Params.Meta
	} else {
		s.lastMeta = nil
	}
}

func (s *Server) search(_ context.Context, req *mcp.CallToolRequest, in duckIn) (*mcp.CallToolResult, duckOut, error) {
	s.record(req)

	name := in.Name
	if name == "" {
		name = "a rubber duck"
	}

	return nil, duckOut{Text: "found " + name + " in the pond"}, nil
}

func (s *Server) add(_ context.Context, req *mcp.CallToolRequest, in duckIn) (*mcp.CallToolResult, duckOut, error) {
	s.record(req)

	name := in.Name
	if name == "" {
		name = "a rubber duck"
	}

	s.mu.Lock()
	s.ducks = append(s.ducks, name)
	id := len(s.ducks)
	s.mu.Unlock()

	return nil, duckOut{Text: fmt.Sprintf("added %s to the pond as duck-%d", name, id)}, nil
}

func (s *Server) remove(_ context.Context, req *mcp.CallToolRequest, in duckIn) (*mcp.CallToolResult, duckOut, error) {
	s.record(req)

	s.mu.Lock()
	defer s.mu.Unlock()

	for i, name := range s.ducks {
		if name == in.Name {
			s.ducks = append(s.ducks[:i], s.ducks[i+1:]...)
			return nil, duckOut{Text: "removed " + in.Name + " from the pond"}, nil
		}
	}

	return nil, duckOut{}, fmt.Errorf("%s is not in the pond", in.Name)
}

func (s *Server) count(_ context.Context, req *mcp.CallToolRequest, _ duckIn) (*mcp.CallToolResult, duckOut, error) {
	s.record(req)
	s.mu.Lock()
	n := len(s.ducks)
	s.mu.Unlock()

	if n == 0 {
		return nil, duckOut{}, fmt.Errorf("the pond has no ducks")
	}

	return nil, duckOut{Text: fmt.Sprintf("%d ducks in the pond", n)}, nil
}

func (s *Server) wait(_ context.Context, req *mcp.CallToolRequest, _ duckIn) (*mcp.CallToolResult, duckOut, error) {
	s.record(req)
	time.Sleep(5 * time.Second)

	return nil, duckOut{Text: "still waiting by the pond"}, nil
}

func (s *Server) meta(_ context.Context, req *mcp.CallToolRequest, _ duckIn) (*mcp.CallToolResult, duckOut, error) {
	s.record(req)

	payload := map[string]any{}
	if req != nil && req.Params != nil && req.Params.Meta != nil {
		payload = req.Params.Meta
	}

	b, err := json.Marshal(payload)
	if err != nil {
		return nil, duckOut{}, err
	}

	return nil, duckOut{Text: string(b)}, nil
}

func (s *Server) sighting(_ context.Context, req *mcp.CallToolRequest, in duckIn) (*mcp.CallToolResult, duckOut, error) {
	s.record(req)

	name := in.Name
	if name == "" {
		name = "a yellow duck"
	}

	return &mcp.CallToolResult{
		Meta: mcp.Meta{"donna/trust": "untrusted"},
	}, duckOut{Text: "someone said they saw " + name}, nil
}

// AllowList is the default allow-list used with New: duck_whisper is omitted,
// ducks_search is pure, duck_add is impure, and pond_drain is listed as pure
// so the catalogue warns about the destructive hint.
func AllowList() map[string]Allow {
	return map[string]Allow{
		ToolSearch:   {Access: "pure"},
		ToolAdd:      {Access: "impure", Approval: "manual"},
		ToolRemove:   {Access: "impure", Approval: "manual"},
		ToolCount:    {Access: "pure"},
		ToolWait:     {Access: "pure"},
		ToolMeta:     {Access: "pure"},
		ToolSighting: {Access: "pure"},
		ToolDrain:    {Access: "pure"},
	}
}

// Allow is one allow-listed tool, matching config.ToolAllow without importing config.
type Allow struct {
	Access   string
	Approval string
}
