package catalogue

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	catserver "github.com/jack-barr3tt/donna/shared/servers/catalogue"
	"github.com/jack-barr3tt/donna/shared/tools"
)

// Handler serves the catalogue lookup tools over streamable HTTP.
func Handler(reader tools.Reader) http.Handler {
	server := MCP(reader)

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil)
}

// MCP returns the catalogue lookup MCP server.
func MCP(reader tools.Reader) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: catserver.ServerName, Version: "v0.0.1"}, nil)
	h := mcpHandler{reader: reader}

	mcp.AddTool(server, &mcp.Tool{
		Name:        catserver.ToolDescribe,
		Description: "Return the description, note, access, trust and input schema for one or more listed tools. Call this when the required argument names are not enough to plan those tools.",
	}, h.describe)

	return server
}

type mcpHandler struct {
	reader tools.Reader
}

type describeIn struct {
	Tools []describeTarget `json:"tools" jsonschema:"Tools to describe. Each item is a server and tool name from the list."`
}

type describeTarget struct {
	Server string `json:"server" jsonschema:"Server name"`
	Tool   string `json:"tool" jsonschema:"Tool name"`
}

type describeOut struct {
	Tools []describedTool `json:"tools"`
}

type describedTool struct {
	Server      string         `json:"server"`
	Tool        string         `json:"tool"`
	Description string         `json:"description,omitempty"`
	Note        string         `json:"note,omitempty"`
	Access      string         `json:"access,omitempty"`
	Trust       string         `json:"trust,omitempty"`
	Schema      map[string]any `json:"schema,omitempty"`
	Error       string         `json:"error,omitempty"`
}

func (h mcpHandler) describe(_ context.Context, _ *mcp.CallToolRequest, in describeIn) (*mcp.CallToolResult, describeOut, error) {
	if len(in.Tools) == 0 {
		return toolError(fmt.Errorf("tools is required")), describeOut{}, nil
	}

	listed := map[string]tools.Tool{}

	if h.reader != nil {
		for _, tool := range h.reader.List() {
			listed[tool.Server+"/"+tool.Name] = tool
		}
	}

	out := describeOut{Tools: make([]describedTool, 0, len(in.Tools))}
	for _, want := range in.Tools {
		item := describedTool{Server: want.Server, Tool: want.Tool}

		got, ok := listed[want.Server+"/"+want.Tool]
		if !ok {
			item.Error = "unknown tool"
			out.Tools = append(out.Tools, item)

			continue
		}

		item.Description = got.Description
		item.Note = got.Note
		item.Access = string(got.Access)
		item.Trust = string(got.Trust)

		if len(got.InputSchema) > 0 {
			var schema map[string]any
			if err := json.Unmarshal(got.InputSchema, &schema); err != nil {
				item.Error = "schema is not an object"
				out.Tools = append(out.Tools, item)

				continue
			}

			item.Schema = schema
		}

		out.Tools = append(out.Tools, item)
	}

	return nil, out, nil
}

func toolError(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}
}
