// Package memory describes Donna's memory MCP server.
package memory

const (
	// ServerName is the catalogue name of the memory MCP server.
	ServerName = "memory"
	// ServerNote tells the agent how to use the server.
	ServerNote = "Facts kept about the user. Search before asking who someone is. Update an existing memory rather than creating a duplicate. memory_create returns close matches instead of inserting; set force only when the fact is different. Store facts about the user. Do not put the assistant's name in memory text or tags. When the fact is about assistant behaviour, describe the preference without naming the assistant."
	// ToolSearch searches memories by words and meaning.
	ToolSearch = "memory_search"
	// ToolCreate stores a new memory.
	ToolCreate = "memory_create"
	// ToolUpdate changes an existing memory.
	ToolUpdate = "memory_update"
	// ToolLink links two memories with a relation.
	ToolLink = "memory_link"
	// ToolUnlink removes one live link between two memories.
	ToolUnlink = "memory_unlink"
	// ToolDelete deletes a memory.
	ToolDelete = "memory_delete"
	// DefaultURL is the local streamable HTTP endpoint.
	DefaultURL = "http://127.0.0.1:8092/mcp"
)

// Allow is the catalogue classification of the memory tools.
func Allow() map[string]struct{ Access, Approval string } {
	return map[string]struct{ Access, Approval string }{
		ToolSearch: {Access: "pure", Approval: "auto"},
		ToolCreate: {Access: "impure", Approval: "auto"},
		ToolUpdate: {Access: "impure", Approval: "auto"},
		ToolLink:   {Access: "impure", Approval: "auto"},
		ToolUnlink: {Access: "impure", Approval: "auto"},
		ToolDelete: {Access: "impure", Approval: "manual"},
	}
}
