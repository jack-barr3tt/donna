package api_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jack-barr3tt/donna/backend/api"
)

func TestRequiresAuthFromSpec(t *testing.T) {
	assert.False(t, api.RequiresAuth(http.MethodGet, "/health"))
	assert.False(t, api.RequiresAuth(http.MethodHead, "/health"))
	assert.False(t, api.RequiresAuth(http.MethodGet, "/auth/status"))
	assert.False(t, api.RequiresAuth(http.MethodPost, "/auth/setup"))
	assert.False(t, api.RequiresAuth(http.MethodPost, "/auth/login"))
	assert.False(t, api.RequiresAuth(http.MethodPost, "/auth/refresh"))
	assert.False(t, api.RequiresAuth(http.MethodPost, "/auth/logout"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/sync/pull"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/inference"))
	assert.True(t, api.RequiresAuth(http.MethodPut, "/inference"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/inference/models"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/tools"))
	assert.True(t, api.RequiresAuth(http.MethodPost, "/tools/probe"))
	assert.True(t, api.RequiresAuth(http.MethodPost, "/tools/servers"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/tools/servers/pond"))
	assert.True(t, api.RequiresAuth(http.MethodPut, "/tools/servers/pond"))
	assert.True(t, api.RequiresAuth(http.MethodDelete, "/tools/servers/pond"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/tools/oauth/start"))
	assert.False(t, api.RequiresAuth(http.MethodGet, "/tools/oauth/callback"))
	assert.False(t, api.RequiresAuth(http.MethodGet, "/oauth/client.json"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/plans"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/memories"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/memories/6ba7b810-9dad-11d1-80b4-00c04fd430c8"))
	assert.True(t, api.RequiresAuth(http.MethodPost, "/captures"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/captures"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/captures/6ba7b810-9dad-11d1-80b4-00c04fd430c8"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/robots"))
	assert.True(t, api.RequiresAuth(http.MethodPost, "/robots"))
	assert.True(t, api.RequiresAuth(http.MethodDelete, "/robots/6ba7b810-9dad-11d1-80b4-00c04fd430c8"))
	assert.False(t, api.RequiresAuth(http.MethodPost, "/robot/v1/token"))
	assert.True(t, api.RequiresAuth(http.MethodPost, "/robot/v1/captures"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/robot/v1/captures/6ba7b810-9dad-11d1-80b4-00c04fd430c8"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/river"))
	assert.True(t, api.RequiresAuth(http.MethodGet, "/unknown"))
}

func TestAPIPathFromSpec(t *testing.T) {
	cases := map[string]bool{
		"/health":      true,
		"/auth/status": true,
		"/auth/setup":  true,
		"/auth/login":  true,
		"/captures":    true,
		"/captures/6ba7b810-9dad-11d1-80b4-00c04fd430c8":       true,
		"/captures/6ba7b810-9dad-11d1-80b4-00c04fd430c8/retry": true,
		"/sync/pull": true,
		"/attachments/6ba7b810-9dad-11d1-80b4-00c04fd430c8": true,
		"/devices":              true,
		"/inference":            true,
		"/inference/models":     true,
		"/tools":                true,
		"/tools/probe":          true,
		"/tools/servers":        true,
		"/tools/servers/pond":   true,
		"/tools/oauth/start":    true,
		"/tools/oauth/callback": true,
		"/oauth/client.json":    true,
		"/plans":                true,
		"/memories":             true,
		"/memories/6ba7b810-9dad-11d1-80b4-00c04fd430c8": true,
		"/robots":               true,
		"/robots/6ba7b810-9dad-11d1-80b4-00c04fd430c8": true,
		"/robot/v1/token":    true,
		"/robot/v1/captures": true,
		"/robot/v1/captures/6ba7b810-9dad-11d1-80b4-00c04fd430c8": true,
		"/river":         true,
		"/river/jobs":    true,
		"/settings":      false,
		"/inbox":         false,
		"/assets/app.js": false,
	}
	for path, want := range cases {
		assert.Equal(t, want, api.APIPath(path), "APIPath(%q)", path)
	}
}

func TestRobotAPIPathFromSpec(t *testing.T) {
	assert.True(t, api.RobotAPIPath("/robot/v1/token"))
	assert.True(t, api.RobotAPIPath("/robot/v1/captures"))
	assert.True(t, api.RobotAPIPath("/robot/v1/captures/6ba7b810-9dad-11d1-80b4-00c04fd430c8"))
	assert.False(t, api.RobotAPIPath("/robots"))
	assert.False(t, api.RobotAPIPath("/captures"))
}
