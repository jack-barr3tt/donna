package integrations_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/jack-barr3tt/donna/backend/index"
	"github.com/jack-barr3tt/donna/backend/integrations"
	"github.com/jack-barr3tt/donna/backend/integrations/testint"
)

func TestRegisterToyIntegration(t *testing.T) {
	reg := integrations.NewRegistry()
	require.NoError(t, integrations.RegisterCore(reg))

	in, enabled, err := testint.Open(map[string]any{"enabled": true, "label": "Demo"})
	require.NoError(t, err)
	require.True(t, enabled)
	require.NoError(t, reg.Register(in))

	lookup, ok := reg.Lookup(testint.LookupName)
	require.True(t, ok)
	assert.Equal(t, "Search the duck pond by name.", lookup.Description)
	assert.JSONEq(t, `{"type":"object","properties":{"query":{"type":"string"}},"required":["query"],"additionalProperties":false}`, string(lookup.Params))
	assert.JSONEq(t, `{"query":"captain"}`, string(lookup.Example))

	action, ok := reg.Action(testint.ActionName)
	require.True(t, ok)
	assert.Equal(t, integrations.ApprovalManual, action.DefaultApproval)
	mode, ok := reg.DefaultApproval(testint.ActionName)
	require.True(t, ok)
	assert.Equal(t, integrations.ApprovalManual, mode)

	schema, ok := reg.ActionSchema(testint.ActionName)
	require.True(t, ok)
	assert.Contains(t, string(schema), `"name"`)

	docs := names(reg.ActionDocs())
	assert.Contains(t, docs, "none")
	assert.Contains(t, docs, testint.ActionName)
	assert.Contains(t, names(reg.LookupDocs()), testint.LookupName)

	none, ok := reg.Action("none")
	require.True(t, ok)
	assert.Equal(t, integrations.ApprovalAuto, none.DefaultApproval)

	status := reg.Status(context.Background())
	require.Len(t, status, 1)
	assert.Equal(t, testint.Name, status[0].Name)
	assert.True(t, status[0].Enabled)
	assert.True(t, status[0].Healthy)

	blocks, err := in.Context(context.Background(), integrations.ContextRequest{CaptureID: "c1", Body: "hello"})
	require.NoError(t, err)
	require.Len(t, blocks, 1)
	assert.Equal(t, integrations.TrustTrusted, blocks[0].Trust)

	result, err := lookup.Run(context.Background(), json.RawMessage(`{"query":"captain"}`))
	require.NoError(t, err)
	assert.Contains(t, result.Text, "captain")

	require.NoError(t, action.Validate(context.Background(), json.RawMessage(`{"name":"pip"}`), integrations.ValidationContext{}))
	ref, undo, err := action.Execute(context.Background(), json.RawMessage(`{"name":"pip"}`))
	require.NoError(t, err)
	require.NoError(t, action.Undo(context.Background(), ref, undo))

	var indexed index.MemoryWriter
	require.NoError(t, in.Index(context.Background(), &indexed))
	assert.NotEmpty(t, indexed.Docs)
	require.NotEmpty(t, in.Sources())
	require.NotEmpty(t, in.Panels())

	var fixture yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte("ducks: [pip]\n"), &fixture))
	fake, err := in.Fake(fixture)
	require.NoError(t, err)
	assert.Equal(t, testint.Name, fake.Name())
}

func TestDisabledToyIntegrationOmitsTypes(t *testing.T) {
	reg := integrations.NewRegistry()
	require.NoError(t, integrations.RegisterCore(reg))

	in, enabled, err := testint.Open(map[string]any{"enabled": false, "label": "Demo"})
	require.NoError(t, err)
	assert.False(t, enabled)
	assert.Nil(t, in)
	require.NoError(t, reg.RegisterDisabled(testint.Name))

	_, ok := reg.Lookup(testint.LookupName)
	assert.False(t, ok)
	_, ok = reg.Action(testint.ActionName)
	assert.False(t, ok)
	_, ok = reg.Action("none")
	assert.True(t, ok)

	status := reg.Status(context.Background())
	require.Len(t, status, 1)
	assert.Equal(t, testint.Name, status[0].Name)
	assert.False(t, status[0].Enabled)
}

func TestNameClashFailsStartup(t *testing.T) {
	reg := integrations.NewRegistry()
	first, enabled, err := testint.Open(map[string]any{"enabled": true})
	require.NoError(t, err)
	require.True(t, enabled)
	require.NoError(t, reg.Register(first))

	err = reg.Register(testint.Named("other"))
	require.Error(t, err)
	require.ErrorContains(t, err, testint.LookupName)
	require.ErrorContains(t, err, testint.Name)
	require.ErrorContains(t, err, "other")
}

func names(docs []integrations.TypeDoc) []string {
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.Name)
	}
	return out
}
