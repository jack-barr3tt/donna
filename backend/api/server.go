package api

import (
	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/captures"
)

var _ ServerInterface = (*Server)(nil)

// Server implements the generated OpenAPI handlers.
type Server struct {
	captures *captures.Service
	devices  *auth.Store
}

// NewServer returns the API server. captures and devices may be nil in health-only tests.
func NewServer(svc *captures.Service, devices *auth.Store) *Server {
	return &Server{captures: svc, devices: devices}
}
