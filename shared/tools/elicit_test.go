package tools_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jack-barr3tt/donna/shared/tools"
	"github.com/jack-barr3tt/donna/shared/tools/testserver"
)

func TestFormElicitationAllowOnceContinuesCall(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler func(*testserver.Server) http.Handler
	}{
		{name: "legacy", handler: func(s *testserver.Server) http.Handler { return s.Handler() }},
		{name: "stateless", handler: func(s *testserver.Server) http.Handler { return s.StatelessHandler() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			srv := testserver.New()
			httpSrv := httptest.NewServer(tc.handler(srv))
			t.Cleanup(httpSrv.Close)

			allow := testserver.AllowList()
			allow[testserver.ToolConfirm] = testserver.Allow{Access: "impure", Approval: "manual"}
			cat := startExternal(t, ctx, extServer{
				URL:   httpSrv.URL,
				Trust: "trusted",
				Tools: allow,
			})

			res, err := cat.Executor().Call(ctx, tools.Call{
				Server:    testserver.ServerName,
				Tool:      testserver.ToolConfirm,
				Arguments: json.RawMessage(`{"name":"Ada"}`),
			})
			require.NoError(t, err)
			assert.Contains(t, res.Text, "added Ada")
			assert.Equal(t, []string{"Ada"}, srv.Ducks())
			assert.Equal(t, 1, srv.Confirms())
		})
	}
}

func TestFormElicitationUnknownFormFails(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler func(*testserver.Server) http.Handler
	}{
		{name: "legacy", handler: func(s *testserver.Server) http.Handler { return s.Handler() }},
		{name: "stateless", handler: func(s *testserver.Server) http.Handler { return s.StatelessHandler() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			srv := testserver.New()
			httpSrv := httptest.NewServer(tc.handler(srv))
			t.Cleanup(httpSrv.Close)

			allow := testserver.AllowList()
			allow[testserver.ToolAsk] = testserver.Allow{Access: "impure", Approval: "manual"}
			cat := startExternal(t, ctx, extServer{
				URL:   httpSrv.URL,
				Trust: "trusted",
				Tools: allow,
			})

			_, err := cat.Executor().Call(ctx, tools.Call{
				Server:    testserver.ServerName,
				Tool:      testserver.ToolAsk,
				Arguments: json.RawMessage(`{"name":"Ada"}`),
			})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "cannot answer automatically")
			assert.Empty(t, srv.Ducks())
		})
	}
}
