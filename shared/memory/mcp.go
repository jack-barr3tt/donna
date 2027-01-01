package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	memserver "github.com/jack-barr3tt/donna/shared/servers/memory"
)

const metaThreadID = "donna/thread_id"

// Handler serves the memory tools over streamable HTTP.
func (s *Service) Handler() http.Handler {
	server := s.MCP()

	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil)
}

// MCP returns the memory MCP server.
func (s *Service) MCP() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: memserver.ServerName, Version: "v0.0.1"}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        memserver.ToolSearch,
		Description: "Search memories by words and meaning. Results include IDs, a score, and memories linked one hop. Hybrid score is cosine similarity; weak vector neighbours below the similarity floor are omitted. Search before asking who someone is.",
	}, s.mcpSearch)
	mcp.AddTool(server, &mcp.Tool{
		Name:        memserver.ToolCreate,
		Description: "Store a new memory. If a close match already exists, returns those memories and does not insert. Update a match with memory_update, or set force to store a different fact.",
	}, s.mcpCreate)
	mcp.AddTool(server, &mcp.Tool{
		Name:        memserver.ToolUpdate,
		Description: "Change an existing memory. Use this rather than creating a duplicate.",
	}, s.mcpUpdate)
	mcp.AddTool(server, &mcp.Tool{
		Name:        memserver.ToolLink,
		Description: "Link two memories with a relation, for example a person and their home. The relation is from the first memory to the second.",
	}, s.mcpLink)
	mcp.AddTool(server, &mcp.Tool{
		Name:        memserver.ToolUnlink,
		Description: "Remove one live link between two memories. Pass the link id from search, or the same from, to and relation used to create it.",
	}, s.mcpUnlink)
	mcp.AddTool(server, &mcp.Tool{
		Name:        memserver.ToolDelete,
		Description: "Delete a memory.",
	}, s.mcpDelete)

	return server
}

type searchIn struct {
	Query string `json:"query,omitempty" jsonschema:"Words to search for. Omit to list recent memories."`
}

type createIn struct {
	Content string   `json:"content" jsonschema:"One or two sentences about the user. Do not name the assistant."`
	Tags    []string `json:"tags,omitempty"`
	Force   bool     `json:"force,omitempty" jsonschema:"Store the memory even when close matches exist"`
}

type updateIn struct {
	MemoryID string   `json:"memory_id" jsonschema:"ID of the memory to change"`
	Content  *string  `json:"content,omitempty" jsonschema:"One or two sentences about the user. Do not name the assistant."`
	Tags     []string `json:"tags,omitempty"`
}

type linkIn struct {
	From     string `json:"from" jsonschema:"ID of the first memory"`
	To       string `json:"to" jsonschema:"ID of the second memory"`
	Relation string `json:"relation" jsonschema:"Relation from the first memory to the second"`
}

type unlinkIn struct {
	ID       string `json:"id,omitempty" jsonschema:"ID of the link to remove"`
	From     string `json:"from,omitempty" jsonschema:"ID of the first memory"`
	To       string `json:"to,omitempty" jsonschema:"ID of the second memory"`
	Relation string `json:"relation,omitempty" jsonschema:"Relation from the first memory to the second"`
}

type deleteIn struct {
	MemoryID string `json:"memory_id" jsonschema:"ID of the memory to delete"`
}

type searchOut struct {
	Memories []searchHitJSON `json:"memories"`
}

type memoryJSON struct {
	ID      string       `json:"id"`
	Content string       `json:"content"`
	Tags    []string     `json:"tags"`
	Linked  []linkedJSON `json:"linked,omitempty"`
}

type searchHitJSON struct {
	memoryJSON
	Score *float64 `json:"score,omitempty"`
}

type linkedJSON struct {
	ID       string   `json:"id"`
	LinkID   string   `json:"link_id"`
	Content  string   `json:"content"`
	Tags     []string `json:"tags"`
	Relation string   `json:"relation"`
	From     string   `json:"from"`
	To       string   `json:"to"`
}

type writeOut struct {
	ID         string       `json:"id,omitempty"`
	Candidates []memoryJSON `json:"candidates,omitempty"`
	Note       string       `json:"note,omitempty"`
}

const closeMatchNote = "Matching memories already exist. Update one with memory_update, or call memory_create again with force true if this is a different fact."

func (s *Service) mcpSearch(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, searchOut, error) {
	found, err := s.Search(ctx, Query{Text: in.Query, Limit: s.topK, Touch: true})
	if err != nil {
		return toolError(err), searchOut{}, nil
	}

	out := searchOut{Memories: make([]searchHitJSON, 0, len(found))}
	scored := strings.TrimSpace(in.Query) != ""

	for _, hit := range found {
		item := searchHitJSON{memoryJSON: toJSON(hit.Memory)}
		if scored {
			score := hit.Score
			item.Score = &score
		}

		out.Memories = append(out.Memories, item)
	}

	return nil, out, nil
}

func (s *Service) mcpCreate(ctx context.Context, req *mcp.CallToolRequest, in createIn) (*mcp.CallToolResult, writeOut, error) {
	m, candidates, err := s.CreateChecked(ctx, CreateInput{
		Content:        in.Content,
		Tags:           in.Tags,
		SourceThreadID: threadID(req),
	}, in.Force)
	if err != nil {
		return toolError(err), writeOut{}, nil
	}

	if len(candidates) > 0 {
		out := writeOut{
			Candidates: make([]memoryJSON, 0, len(candidates)),
			Note:       closeMatchNote,
		}
		for _, candidate := range candidates {
			out.Candidates = append(out.Candidates, toJSON(candidate))
		}

		return nil, out, nil
	}

	return nil, writeOut{ID: m.ID.String()}, nil
}

func (s *Service) mcpUpdate(ctx context.Context, _ *mcp.CallToolRequest, in updateIn) (*mcp.CallToolResult, writeOut, error) {
	id, err := uuid.Parse(in.MemoryID)
	if err != nil {
		return toolError(wrapInvalid("memory_id")), writeOut{}, nil
	}

	upd := UpdateInput{ID: id, Content: in.Content}
	if in.Tags != nil {
		upd.Tags = &in.Tags
	}

	m, err := s.Update(ctx, upd)
	if err != nil {
		return toolError(err), writeOut{}, nil
	}

	return nil, writeOut{ID: m.ID.String()}, nil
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

func (s *Service) mcpUnlink(ctx context.Context, _ *mcp.CallToolRequest, in unlinkIn) (*mcp.CallToolResult, map[string]string, error) {
	if strings.TrimSpace(in.ID) != "" {
		id, err := uuid.Parse(in.ID)
		if err != nil {
			return toolError(wrapInvalid("id")), map[string]string{}, nil
		}

		if err := s.Unlink(ctx, id); err != nil {
			return toolError(err), map[string]string{}, nil
		}

		return nil, map[string]string{"id": id.String()}, nil
	}

	from, err := uuid.Parse(in.From)
	if err != nil {
		return toolError(wrapInvalid("from")), map[string]string{}, nil
	}

	to, err := uuid.Parse(in.To)
	if err != nil {
		return toolError(wrapInvalid("to")), map[string]string{}, nil
	}

	link, err := s.UnlinkRelation(ctx, from, to, in.Relation)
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
		ID:      m.ID.String(),
		Content: m.Content,
		Tags:    m.Tags,
	}
	if out.Tags == nil {
		out.Tags = []string{}
	}

	for _, linked := range m.Linked {
		out.Linked = append(out.Linked, linkedJSON{
			ID:       linked.ID.String(),
			LinkID:   linked.LinkID.String(),
			Content:  linked.Content,
			Tags:     linked.Tags,
			Relation: linked.Relation,
			From:     linked.FromID.String(),
			To:       linked.ToID.String(),
		})
	}

	return out
}

func threadID(req *mcp.CallToolRequest) *uuid.UUID {
	if req == nil || req.Params == nil || req.Params.Meta == nil {
		return nil
	}

	raw, ok := req.Params.Meta[metaThreadID]
	if !ok {
		return nil
	}

	s, ok := raw.(string)
	if !ok {
		return nil
	}

	id, err := uuid.Parse(s)
	if err != nil {
		return nil
	}

	return &id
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
func FormatHits(hits []Hit) string {
	out := searchOut{Memories: make([]searchHitJSON, 0, len(hits))}
	for _, hit := range hits {
		score := hit.Score
		out.Memories = append(out.Memories, searchHitJSON{
			memoryJSON: toJSON(hit.Memory),
			Score:      &score,
		})
	}

	b, err := json.Marshal(out)
	if err != nil {
		return fmt.Sprintf(`{"error":%q}`, err.Error())
	}

	return string(b)
}
