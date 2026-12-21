package api

import (
	"context"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/backend/attachments"
	"github.com/jack-barr3tt/donna/backend/captures"
	syncsvc "github.com/jack-barr3tt/donna/backend/sync"
)

type dbPinger interface {
	Ping(ctx context.Context) error
}

type availability interface {
	Probe(ctx context.Context) error
}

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
	db          dbPinger
	inference   availability
	embedding   availability
}

// NewServer returns the API server. captures, devices, sync and attachments may be nil in health-only tests.
func NewServer(svc *captures.Service, devices deviceStore, syncSvc *syncsvc.Service, atts *attachments.Service) *Server {
	return &Server{captures: svc, devices: devices, sync: syncSvc, attachments: atts}
}

// SetDatabase sets the pool used by GET /health to report database reachability.
func (s *Server) SetDatabase(db dbPinger) {
	s.db = db
}

// SetInference sets the chat and embedding probes used by GET /health.
func (s *Server) SetInference(chat, embedding availability) {
	s.inference = chat
	s.embedding = embedding
}
