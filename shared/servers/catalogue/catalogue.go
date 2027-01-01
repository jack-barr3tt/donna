// Package catalogue describes Donna's tool-catalogue MCP server.
package catalogue

const (
	// ServerName is the catalogue name of the tool-lookup MCP server.
	ServerName = "catalogue"
	// ServerNote tells the agent how to use the server.
	ServerNote = "Looks up descriptions and input schemas for listed tools. Call describe when a tool's required argument names are not enough to plan it, unless an earlier round already returned that tool's schema."
	// ToolDescribe returns descriptions and schemas for listed tools.
	ToolDescribe = "describe"
	// DefaultURL is the local streamable HTTP endpoint.
	DefaultURL = "http://127.0.0.1:8094/mcp"
)

// Allow is the catalogue classification of the lookup tools.
func Allow() map[string]struct{ Access, Approval string } {
	return map[string]struct{ Access, Approval string }{
		ToolDescribe: {Access: "pure", Approval: "auto"},
	}
}
