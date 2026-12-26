// Package followups describes Donna's follow-ups MCP server.
package followups

const (
	// ServerName is the catalogue name of the follow-ups MCP server.
	ServerName = "followups"
	// ServerNote tells the agent how to use the server.
	ServerNote = "Prompt Donna again after a delay. The user is not notified. Use at for a clock time, or after for a delay such as P2D or PT4H. The instruction is the prompt for Donna when the follow-up fires."
	// ToolSchedule schedules a follow-up.
	ToolSchedule = "followup_schedule"
	// DefaultURL is the local streamable HTTP endpoint.
	DefaultURL = "http://127.0.0.1:8093/mcp"
)

// Allow is the catalogue classification of the follow-up tools.
func Allow() map[string]struct{ Access, Approval string } {
	return map[string]struct{ Access, Approval string }{
		ToolSchedule: {Access: "impure", Approval: "auto"},
	}
}
