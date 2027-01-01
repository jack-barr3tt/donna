package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/inference"
	"github.com/jack-barr3tt/donna/shared/tools"
)

func TestRepairOnceAsksAgainWithErrors(t *testing.T) {
	chat := &inference.FakeChat{Responses: []inference.ChatResponse{{Raw: `{"ok":true}`}}}
	schema := map[string]any{"type": "object"}
	messages := []inference.Message{{Role: "user", Text: "thread"}}
	first := modelCall{raw: `{"bad":true}`}

	second, name, version, err := repairOnce(context.Background(), chat, messages, schema, first, []string{"output is not valid JSON"}, uuid.Nil)
	require.NoError(t, err)
	assert.Equal(t, `{"ok":true}`, second.raw)
	assert.Equal(t, promptNameRepair, name)
	assert.NotEmpty(t, version)
	require.Len(t, chat.Requests, 1)
	assert.Contains(t, chat.Requests[0].Messages[len(chat.Requests[0].Messages)-1].Text, "Validation errors")
}

func TestTurnSchemaIsStrictObject(t *testing.T) {
	schema := turnSchema(schemaOpts{
		maxPlanCalls: 10,
		tools:        []tools.Tool{{Server: "pond", Name: "ducks_search"}},
	})
	assert.Equal(t, "object", schema["type"])
	assert.Equal(t, false, schema["additionalProperties"])
	assert.Contains(t, schemaKinds(schema), "plan")

	encoded, err := json.Marshal(schema)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "anyOf")
	assert.NotContains(t, string(encoded), "ducks_search")
}

func TestCallModelRecordsLatency(t *testing.T) {
	chat := &inference.FakeChat{Responses: []inference.ChatResponse{{Raw: `{"ok":true}`, Reasoning: "because"}}}
	got, err := callModel(context.Background(), chat, []inference.Message{{Role: "user", Text: "hi"}}, map[string]any{"type": "object"})
	require.NoError(t, err)
	assert.Equal(t, `{"ok":true}`, got.raw)
	assert.Equal(t, "because", got.reasoning)
	assert.Contains(t, encodeRaw(got.raw, got.reasoning), "because")
}
