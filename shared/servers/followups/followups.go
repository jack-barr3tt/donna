// Package followups describes Donna's follow-ups MCP server (spec §8.5.7).
package followups

const (
	// ServerName is the catalogue name of the follow-ups MCP server.
	ServerName = "followups"
	// ServerNote tells the agent how to use the server.
	ServerNote = "Schedule Donna to check back later. Use at for a clock time, or after for a delay such as P2D or PT4H. The instruction says what to check and decide."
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
