package catalogue_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/catalogue"
	catserver "github.com/jack-barr3tt/donna/shared/servers/catalogue"
	"github.com/jack-barr3tt/donna/shared/tools"
	"github.com/jack-barr3tt/donna/shared/tools/testserver"
)

func TestDescribeReturnsSchema(t *testing.T) {
	res := describeDuckSearch(t, 2000)
	assert.False(t, res.IsError)
	assert.Contains(t, res.Text, "Look up a rubber duck by name.")
	assert.Contains(t, res.Text, `"name"`)
	assert.NotContains(t, res.Text, "cut to the tool result token limit")
}

func TestDescribeResultIsCapped(t *testing.T) {
	res := describeDuckSearch(t, 20)
	assert.False(t, res.IsError)
	assert.Contains(t, res.Text, "cut to the tool result token limit")
}

func describeDuckSearch(t *testing.T, resultMaxTokens int) tools.Result {
	t.Helper()

	ctx := context.Background()
	pond := testserver.New()
	pondHTTP := httptest.NewServer(pond.Handler())
	t.Cleanup(pondHTTP.Close)

	cat := tools.New(tools.Options{ResultMaxTokens: resultMaxTokens, ReconnectEvery: time.Hour})
	require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  testserver.ServerName,
		URL:   pondHTTP.URL,
		Trust: "trusted",
		Note:  testserver.ServerNote,
		Tools: ownAllow(testserver.AllowList()),
	}))

	lookup := httptest.NewServer(catalogue.Handler(cat.Reader()))
	t.Cleanup(lookup.Close)
	require.NoError(t, cat.RegisterHTTP(tools.OwnHTTPServer{
		Name:  catserver.ServerName,
		URL:   lookup.URL,
		Trust: "trusted",
		Note:  catserver.ServerNote,
		Tools: map[string]tools.Allow{
			catserver.ToolDescribe: {Access: "pure", Approval: "auto"},
		},
	}))
	require.NoError(t, cat.Start(ctx))
	t.Cleanup(func() { require.NoError(t, cat.Close()) })

	res, err := cat.Reader().Call(ctx, tools.Call{
		Server:    catserver.ServerName,
		Tool:      catserver.ToolDescribe,
		Arguments: json.RawMessage(`{"tools":[{"server":"pond","tool":"ducks_search"}]}`),
	})
	require.NoError(t, err)

	return res
}

func ownAllow(in map[string]testserver.Allow) map[string]tools.Allow {
	out := make(map[string]tools.Allow, len(in))
	for name, allow := range in {
		out[name] = tools.Allow{Access: allow.Access, Approval: allow.Approval}
	}

	return out
}
