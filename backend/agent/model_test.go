package agent

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/backend/inference"
)

func TestRepairOnceAsksAgainWithErrors(t *testing.T) {
	chat := &inference.FakeChat{Responses: []inference.ChatResponse{{Raw: `{"ok":true}`}}}
	schema := map[string]any{"type": "object"}
	messages := []inference.Message{{Role: "user", Text: "capture"}}
	first := modelCall{raw: `{"bad":true}`}

	second, name, version, err := repairOnce(context.Background(), chat, messages, schema, first, []string{"output is not valid JSON"})
	require.NoError(t, err)
	assert.Equal(t, `{"ok":true}`, second.raw)
	assert.Equal(t, promptNameRepair, name)
	assert.NotEmpty(t, version)
	require.Len(t, chat.Requests, 1)
	assert.Contains(t, chat.Requests[0].Messages[len(chat.Requests[0].Messages)-1].Text, "Validation errors")
}

func TestTurnSchemaIsStrictObject(t *testing.T) {
	schema := turnSchema(schemaOpts{allowCalls: true, maxPureCalls: 10, maxPlanCalls: 10})
	assert.Equal(t, "object", schema["type"])
	assert.Equal(t, false, schema["additionalProperties"])
	assert.Contains(t, schemaKinds(schema), "done")
}

func TestCallModelRecordsLatency(t *testing.T) {
	chat := &inference.FakeChat{Responses: []inference.ChatResponse{{Raw: `{"ok":true}`, Reasoning: "because"}}}
	got, err := callModel(context.Background(), chat, []inference.Message{{Role: "user", Text: "hi"}}, map[string]any{"type": "object"})
	require.NoError(t, err)
	assert.Equal(t, `{"ok":true}`, got.raw)
	assert.Equal(t, "because", got.reasoning)
	assert.Contains(t, encodeRaw(got.raw, got.reasoning), "because")
}
