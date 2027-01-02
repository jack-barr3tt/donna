package tools_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/tools"
)

func TestRelevantPrefersCalendarTool(t *testing.T) {
	listed := []tools.Tool{
		{
			Server:      "calendar",
			Name:        "appointments_create",
			Description: "Create a calendar appointment.",
			Note:        "Calendar events for the user.",
		},
		{
			Server:      "pond",
			Name:        "ducks_search",
			Description: "Look up a rubber duck by name.",
			Note:        "Toy MCP server for a pond of rubber ducks.",
		},
		{
			Server:      "catalogue",
			Name:        "describe",
			Description: "Return the description and schema for listed tools.",
		},
	}

	got := tools.Relevant("book a dentist appointment", listed, 3)
	require.NotEmpty(t, got)
	assert.Equal(t, "calendar", got[0].Server)
	assert.Equal(t, "appointments_create", got[0].Name)

	for _, tool := range got {
		assert.NotEqual(t, "describe", tool.Name)
		assert.NotEqual(t, "ducks_search", tool.Name)
	}
}

func TestRelevantEmptyQuery(t *testing.T) {
	listed := []tools.Tool{{
		Server:      "calendar",
		Name:        "appointments_create",
		Description: "Create a calendar appointment.",
	}}

	assert.Empty(t, tools.Relevant("  ", listed, 3))
	assert.Empty(t, tools.Relevant("book a dentist appointment", listed, 0))
}
