package api

import (
	"github.com/jack-barr3tt/donna/backend/auth"
	"github.com/jack-barr3tt/donna/backend/captures"
	syncsvc "github.com/jack-barr3tt/donna/backend/sync"
)

var _ ServerInterface = (*Server)(nil)

// Server implements the generated OpenAPI handlers.
type Server struct {
	captures *captures.Service
	devices  *auth.Store
	sync     *syncsvc.Service
}

// NewServer returns the API server. captures, devices and sync may be nil in health-only tests.
func NewServer(svc *captures.Service, devices *auth.Store, syncSvc *syncsvc.Service) *Server {
	return &Server{captures: svc, devices: devices, sync: syncSvc}
}
