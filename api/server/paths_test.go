package api_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/jack-barr3tt/donna/api/server"
)

func TestRequiresAuthFromSpec(t *testing.T) {
	assert.False(t, api.RequiresAuth(http.MethodGet, "/api/health"))
	assert.False(t, api.RequiresAuth(http.MethodHead, "/api/health"))
	assert.False(t, api.RequiresAuth(http.MethodGet, "/api/auth/status"))
	assert.False(t, api.RequiresAuth(http.MethodPost, "/api/auth/setup"))
	assert.False(t, api.RequiresAuth(http.MethodPost, "/api/auth/login"))
	assert.False(t, api.RequiresAuth(http.MethodPost, "/api/auth/refresh"))
	assert.False(t, api.RequiresAuth(http.MethodPost, "/api/auth/logout"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/sync/pull"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/inference"))
	assert.True(t, api.RequiresAuth(http.MethodPut, "/api/inference"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/inference/models"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/tools"))
	assert.True(t, api.RequiresAuth(http.MethodPut, "/api/tools/pond/duck_add/rule"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/followups"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/tools/registry"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/tools/registry/search"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/tools/registry/categories/productivity"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/tools/registry/listings/pond"))
	assert.True(t, api.RequiresAuth(http.MethodPost, "/api/tools/probe"))
	assert.True(t, api.RequiresAuth(http.MethodPost, "/api/tools/servers"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/tools/servers/pond"))
	assert.True(t, api.RequiresAuth(http.MethodPut, "/api/tools/servers/pond"))
	assert.True(t, api.RequiresAuth(http.MethodDelete, "/api/tools/servers/pond"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/tools/oauth/start"))
	assert.False(t, api.RequiresAuth(http.MethodGet, "/api/tools/oauth/callback"))
	assert.False(t, api.RequiresAuth(http.MethodGet, "/api/oauth/client.json"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/plans"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/memories"))
	assert.True(t, api.RequiresAuth(http.MethodPost, "/api/memories"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/memories/6ba7b810-9dad-11d1-80b4-00c04fd430c8"))
	assert.True(t, api.RequiresAuth(http.MethodPost, "/api/threads"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/threads"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/threads/6ba7b810-9dad-11d1-80b4-00c04fd430c8"))
	assert.False(t, api.RequiresAuth(http.MethodGet, "/api/threads/6ba7b810-9dad-11d1-80b4-00c04fd430c8/live"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/robots"))
	assert.True(t, api.RequiresAuth(http.MethodPost, "/api/robots"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/robots/endpoints"))
	assert.True(t, api.RequiresAuth(http.MethodDelete, "/api/robots/6ba7b810-9dad-11d1-80b4-00c04fd430c8"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/api/river"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/unknown"))
}

func TestOperationIDFromSpec(t *testing.T) {
	assert.Equal(t, "CreateThread", api.OperationID(http.MethodPost, "/api/threads"))
	assert.Equal(t, "GetThread", api.OperationID(http.MethodGet, "/api/threads/6ba7b810-9dad-11d1-80b4-00c04fd430c8"))
	assert.Empty(t, api.OperationID(http.MethodGet, "/api/threads/6ba7b810-9dad-11d1-80b4-00c04fd430c8/live"))
	assert.Empty(t, api.OperationID(http.MethodGet, "/api/river"))
}

func TestGrantableOperationsSkipPublic(t *testing.T) {
	ops := api.GrantableOperations()
	require.NotEmpty(t, ops)

	ids := map[string]bool{}
	for _, op := range ops {
		ids[op.ID] = true
		assert.NotEmpty(t, op.Method)
		assert.NotEmpty(t, op.Path)
	}

	assert.True(t, ids["CreateThread"])
	assert.True(t, ids["ListRobots"])
	assert.False(t, ids["GetHealth"])
	assert.False(t, ids["getThreadLive"])
	assert.False(t, ids["GetThreadLive"])
	assert.True(t, api.GrantableOperationID("CreateThread"))
}
