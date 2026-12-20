package api

import (
	"context"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/backend/attachments"
	"github.com/jack-barr3tt/donna/backend/captures"
	syncsvc "github.com/jack-barr3tt/donna/backend/sync"
)

var _ ServerInterface = (*Server)(nil)

type deviceStore interface {
	SetAPNsToken(ctx context.Context, id uuid.UUID, token string) error
}

// Server implements the generated OpenAPI handlers.
type Server struct {
	captures    *captures.Service
	devices     deviceStore
	sync        *syncsvc.Service
	attachments *attachments.Service
}

// NewServer returns the API server. captures, devices, sync and attachments may be nil in health-only tests.
func NewServer(svc *captures.Service, devices deviceStore, syncSvc *syncsvc.Service, atts *attachments.Service) *Server {
	return &Server{captures: svc, devices: devices, sync: syncSvc, attachments: atts}
}
