package followups

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	followserver "github.com/jack-barr3tt/donna/shared/servers/followups"
)

const (
	metaCaptureID = "donna/capture_id"
	metaCallID    = "donna/call_id"
)

// Handler serves the follow-up tools over streamable HTTP.
func Handler(svc Scheduler) http.Handler {
	server := MCP(svc)

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil)
}

// MCP returns the follow-ups MCP server.
func MCP(svc Scheduler) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: followserver.ServerName, Version: "v0.0.1"}, nil)
	h := mcpHandler{svc: svc}

	mcp.AddTool(server, &mcp.Tool{
		Name:        followserver.ToolSchedule,
		Description: "Prompt Donna again after a delay. The user is not notified. Provide at as an ISO datetime, or after as an ISO 8601 duration such as P2D or PT4H. Instruction is the prompt for Donna when this fires.",
	}, h.schedule)

	return server
}

type mcpHandler struct {
	svc Scheduler
}

type scheduleIn struct {
	At          string `json:"at,omitempty" jsonschema:"ISO datetime for Donna to run again"`
	After       string `json:"after,omitempty" jsonschema:"ISO 8601 duration from now, such as P2D or PT4H"`
	Instruction string `json:"instruction" jsonschema:"Prompt for Donna when this follow-up fires"`
}

type scheduleOut struct {
	ID    string `json:"id"`
	RunAt string `json:"run_at"`
}

func (h mcpHandler) schedule(ctx context.Context, req *mcp.CallToolRequest, in scheduleIn) (*mcp.CallToolResult, scheduleOut, error) {
	captureID, callID, err := callMeta(req)
	if err != nil {
		return toolError(err), scheduleOut{}, nil
	}

	item, err := h.svc.Schedule(ctx, ScheduleInput{
		ParentCaptureID: captureID,
		CallID:          callID,
		At:              in.At,
		After:           in.After,
		Instruction:     in.Instruction,
	})
	if err != nil {
		return toolError(err), scheduleOut{}, nil
	}

	return nil, scheduleOut{ID: item.ID.String(), RunAt: item.RunAt.UTC().Format("2006-01-02T15:04:05Z07:00")}, nil
}

func callMeta(req *mcp.CallToolRequest) (uuid.UUID, uuid.UUID, error) {
	if req == nil || req.Params == nil || req.Params.Meta == nil {
		return uuid.Nil, uuid.Nil, fmtInvalid("call context is required")
	}

	captureID, err := metaUUID(req.Params.Meta[metaCaptureID])
	if err != nil {
		return uuid.Nil, uuid.Nil, fmtInvalid("capture_id")
	}

	callID, err := metaUUID(req.Params.Meta[metaCallID])
	if err != nil {
		return uuid.Nil, uuid.Nil, fmtInvalid("call_id")
	}

	return captureID, callID, nil
}

func metaUUID(raw any) (uuid.UUID, error) {
	s, ok := raw.(string)
	if !ok || s == "" {
		return uuid.Nil, ErrInvalid
	}

	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, err
	}

	return id, nil
}

func fmtInvalid(field string) error {
	return &invalidError{field: field}
}

type invalidError struct {
	field string
}

func (e *invalidError) Error() string {
	return ErrInvalid.Error() + ": " + e.field
}

func (e *invalidError) Unwrap() error { return ErrInvalid }

func toolError(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}
}
