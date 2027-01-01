package testserver

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (s *Server) confirm(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	s.record(req)

	var in duckIn
	if req != nil && req.Params != nil && len(req.Params.Arguments) > 0 {
		if err := json.Unmarshal(req.Params.Arguments, &in); err != nil {
			return toolError("confirm arguments are invalid"), nil
		}
	}

	name := in.Name
	if name == "" {
		name = "a rubber duck"
	}

	if req != nil && req.Params != nil && len(req.Params.InputResponses) > 0 {
		return s.finishConfirm(name, req.Params.InputResponses)
	}

	return &mcp.CallToolResult{
		InputRequests: mcp.InputRequestMap{
			"approval_choice": &mcp.ElicitParams{
				Mode:    "form",
				Message: "Add **" + name + "** to the pond?",
				RequestedSchema: map[string]any{
					"type":     "object",
					"required": []string{"approval_choice"},
					"properties": map[string]any{
						"approval_choice": map[string]any{
							"type":      "string",
							"title":     "Allow duck_confirm to add this duck?",
							"enum":      []string{"ALLOW_ONCE", "ALLOW_TOOL_ALWAYS", "DENY_ONCE"},
							"enumNames": []string{"Allow once", "Always allow this tool", "Don't allow"},
						},
					},
				},
			},
		},
		RequestState: "confirm:" + name,
	}, nil
}

func (s *Server) finishConfirm(name string, responses mcp.InputResponseMap) (*mcp.CallToolResult, error) {
	raw, ok := responses["approval_choice"]
	if !ok {
		return toolError("confirmation is missing"), nil
	}

	got, ok := raw.(*mcp.ElicitResult)
	if !ok {
		return toolError("confirmation is invalid"), nil
	}

	if got.Action != "accept" {
		return toolError("the user did not allow this action"), nil
	}

	choice, _ := got.Content["approval_choice"].(string)
	if choice == "DENY_ONCE" {
		return toolError("the user did not allow this action"), nil
	}

	if choice != "ALLOW_ONCE" {
		return toolError("confirmation choice is invalid"), nil
	}

	s.mu.Lock()
	s.ducks = append(s.ducks, name)
	s.confirms++
	id := len(s.ducks)
	s.mu.Unlock()

	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("added %s to the pond as duck-%d", name, id)}},
	}, nil
}

func (s *Server) ask(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	s.record(req)

	if req != nil && req.Params != nil && len(req.Params.InputResponses) > 0 {
		return toolError("duck_ask should not be resumed"), nil
	}

	return &mcp.CallToolResult{
		InputRequests: mcp.InputRequestMap{
			"note": &mcp.ElicitParams{
				Mode:    "form",
				Message: "What note should I attach?",
				RequestedSchema: map[string]any{
					"type":     "object",
					"required": []string{"note"},
					"properties": map[string]any{
						"note": map[string]any{"type": "string"},
					},
				},
			},
		},
		RequestState: "ask",
	}, nil
}
