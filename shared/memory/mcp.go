package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	metaCaptureID = "donna/capture_id"
	metaApproved  = "donna/approved"

	ToolSearch = "memory_search"
	ToolCreate = "memory_create"
	ToolUpdate = "memory_update"
	ToolLink   = "memory_link"
	ToolDelete = "memory_delete"
)

// Allow is the catalogue classification of the memory tools.
func Allow() map[string]struct{ Access, Approval string } {
	return map[string]struct{ Access, Approval string }{
		ToolSearch: {Access: "pure", Approval: "auto"},
		ToolCreate: {Access: "impure", Approval: "auto"},
		ToolUpdate: {Access: "impure", Approval: "auto"},
		ToolLink:   {Access: "impure", Approval: "auto"},
		ToolDelete: {Access: "impure", Approval: "manual"},
	}
}

// Handler serves the memory tools over streamable HTTP.
func (s *Service) Handler() http.Handler {
	server := s.MCP()

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil)
}

// MCP returns the memory MCP server.
func (s *Service) MCP() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: ServerName, Version: "v0.0.1"}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolSearch,
		Description: "Search memories by words and meaning. Results include IDs, unconfirmed labels and memories linked one hop. Search before asking who someone is.",
	}, s.mcpSearch)
	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolCreate,
		Description: "Store a new memory. Prefer memory_update when the subject already exists.",
	}, s.mcpCreate)
	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolUpdate,
		Description: "Change an existing memory. Use this rather than creating a duplicate.",
	}, s.mcpUpdate)
	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolLink,
		Description: "Link two memories with a relation, for example a person and their home.",
	}, s.mcpLink)
	mcp.AddTool(server, &mcp.Tool{
		Name:        ToolDelete,
		Description: "Delete a memory.",
	}, s.mcpDelete)

	return server
}

type searchIn struct {
	Query string `json:"query,omitempty" jsonschema:"Words to search for. Omit to list recent memories."`
}

type createIn struct {
	Subject string   `json:"subject" jsonschema:"Short name of what the memory is about"`
	Content string   `json:"content" jsonschema:"One or two sentences"`
	Tags    []string `json:"tags,omitempty"`
}

type updateIn struct {
	MemoryID string   `json:"memory_id" jsonschema:"ID of the memory to change"`
	Subject  *string  `json:"subject,omitempty"`
	Content  *string  `json:"content,omitempty"`
	Tags     []string `json:"tags,omitempty"`
}

type linkIn struct {
	From     string `json:"from" jsonschema:"ID of the first memory"`
	To       string `json:"to" jsonschema:"ID of the second memory"`
	Relation string `json:"relation" jsonschema:"Relation from the first memory to the second"`
}

type deleteIn struct {
	MemoryID string `json:"memory_id" jsonschema:"ID of the memory to delete"`
}

type searchOut struct {
	Memories []memoryJSON `json:"memories"`
}

type memoryJSON struct {
	ID          string       `json:"id"`
	Subject     string       `json:"subject"`
	Content     string       `json:"content"`
	Tags        []string     `json:"tags"`
	Pinned      bool         `json:"pinned"`
	Confirmed   bool         `json:"confirmed"`
	Unconfirmed bool         `json:"unconfirmed"`
	Linked      []linkedJSON `json:"linked,omitempty"`
}

type linkedJSON struct {
	ID          string   `json:"id"`
	Subject     string   `json:"subject"`
	Content     string   `json:"content"`
	Tags        []string `json:"tags"`
	Confirmed   bool     `json:"confirmed"`
	Unconfirmed bool     `json:"unconfirmed"`
	Relation    string   `json:"relation"`
}

type writeOut struct {
	ID        string `json:"id"`
	Confirmed bool   `json:"confirmed"`
}

func (s *Service) mcpSearch(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, searchOut, error) {
	found, err := s.Search(ctx, Query{Text: in.Query, Limit: s.topK})
	if err != nil {
		return toolError(err), searchOut{}, nil
	}

	out := searchOut{Memories: make([]memoryJSON, 0, len(found))}
	for _, m := range found {
		out.Memories = append(out.Memories, toJSON(m))
	}

	return nil, out, nil
}

func (s *Service) mcpCreate(ctx context.Context, req *mcp.CallToolRequest, in createIn) (*mcp.CallToolResult, writeOut, error) {
	captureID, approved := callMeta(req)

	m, err := s.Create(ctx, CreateInput{
		Subject:         in.Subject,
		Content:         in.Content,
		Tags:            in.Tags,
		Confirmed:       approved,
		SourceCaptureID: captureID,
	})
	if err != nil {
		return toolError(err), writeOut{}, nil
	}

	return nil, writeOut{ID: m.ID.String(), Confirmed: m.Confirmed}, nil
}

func (s *Service) mcpUpdate(ctx context.Context, req *mcp.CallToolRequest, in updateIn) (*mcp.CallToolResult, writeOut, error) {
	id, err := uuid.Parse(in.MemoryID)
	if err != nil {
		return toolError(wrapInvalid("memory_id")), writeOut{}, nil
	}

	_, approved := callMeta(req)

	upd := UpdateInput{ID: id, Subject: in.Subject, Content: in.Content}
	if in.Tags != nil {
		upd.Tags = &in.Tags
	}

	if approved {
		confirmed := true
		upd.Confirmed = &confirmed
	}

	m, err := s.Update(ctx, upd)
	if err != nil {
		return toolError(err), writeOut{}, nil
	}

	return nil, writeOut{ID: m.ID.String(), Confirmed: m.Confirmed}, nil
}

func (s *Service) mcpLink(ctx context.Context, _ *mcp.CallToolRequest, in linkIn) (*mcp.CallToolResult, map[string]string, error) {
	from, err := uuid.Parse(in.From)
	if err != nil {
		return toolError(wrapInvalid("from")), map[string]string{}, nil
	}

	to, err := uuid.Parse(in.To)
	if err != nil {
		return toolError(wrapInvalid("to")), map[string]string{}, nil
	}

	link, err := s.Link(ctx, from, to, in.Relation)
	if err != nil {
		return toolError(err), map[string]string{}, nil
	}

	return nil, map[string]string{"id": link.ID.String()}, nil
}

func (s *Service) mcpDelete(ctx context.Context, _ *mcp.CallToolRequest, in deleteIn) (*mcp.CallToolResult, map[string]string, error) {
	id, err := uuid.Parse(in.MemoryID)
	if err != nil {
		return toolError(wrapInvalid("memory_id")), map[string]string{}, nil
	}

	if err := s.Delete(ctx, id, timeZero()); err != nil {
		return toolError(err), map[string]string{}, nil
	}

	return nil, map[string]string{"id": id.String()}, nil
}

func toJSON(m Memory) memoryJSON {
	out := memoryJSON{
		ID:          m.ID.String(),
		Subject:     m.Subject,
		Content:     m.Content,
		Tags:        m.Tags,
		Pinned:      m.Pinned,
		Confirmed:   m.Confirmed,
		Unconfirmed: !m.Confirmed,
	}
	if out.Tags == nil {
		out.Tags = []string{}
	}

	for _, linked := range m.Linked {
		out.Linked = append(out.Linked, linkedJSON{
			ID:          linked.ID.String(),
			Subject:     linked.Subject,
			Content:     linked.Content,
			Tags:        linked.Tags,
			Confirmed:   linked.Confirmed,
			Unconfirmed: !linked.Confirmed,
			Relation:    linked.Relation,
		})
	}

	return out
}

func callMeta(req *mcp.CallToolRequest) (*uuid.UUID, bool) {
	if req == nil || req.Params == nil || req.Params.Meta == nil {
		return nil, false
	}

	var captureID *uuid.UUID

	if raw, ok := req.Params.Meta[metaCaptureID]; ok {
		if s, ok := raw.(string); ok {
			if id, err := uuid.Parse(s); err == nil {
				captureID = &id
			}
		}
	}

	approved := false

	switch v := req.Params.Meta[metaApproved].(type) {
	case bool:
		approved = v
	case string:
		approved = v == "true"
	}

	return captureID, approved
}

func toolError(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}
}

func timeZero() time.Time { return time.Time{} }

// FormatHits is the JSON the MCP search tool returns, used by tests that
// compare the API with the agent tools.
func FormatHits(memories []Memory) string {
	out := searchOut{Memories: make([]memoryJSON, 0, len(memories))}
	for _, m := range memories {
		out.Memories = append(out.Memories, toJSON(m))
	}

	b, err := json.Marshal(out)
	if err != nil {
		return fmt.Sprintf(`{"error":%q}`, err.Error())
	}

	return string(b)
}
