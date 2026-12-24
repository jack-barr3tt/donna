// Package js describes Donna's sandboxed JavaScript MCP server (spec §8.5.1).
package js

const (
	// ServerName is the catalogue name of the JavaScript MCP server.
	ServerName = "js"
	// ServerNote tells the agent how to use the server.
	ServerNote = "Sandboxed JavaScript for computation such as dates, formatting and data handling. Scripts cannot change anything outside the sandbox. Call packages, then import from those packages in run. Put any values the script needs in the script."
	// ToolPackages lists the packages a script can import.
	ToolPackages = "packages"
	// ToolRun is the pure tool that evaluates a script.
	ToolRun = "run"
	// DefaultURL is the local streamable HTTP endpoint.
	DefaultURL = "http://127.0.0.1:8091/mcp"
)

// Allow is the catalogue classification of the JavaScript tools.
func Allow() map[string]struct{ Access, Approval string } {
	return map[string]struct{ Access, Approval string }{
		ToolPackages: {Access: "pure", Approval: "auto"},
		ToolRun:      {Access: "pure", Approval: "auto"},
	}
}
