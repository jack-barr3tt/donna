package api

import (
	"context"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/backend/attachments"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/inference"
	"github.com/jack-barr3tt/donna/backend/integrations"
	syncsvc "github.com/jack-barr3tt/donna/backend/sync"
	"github.com/jack-barr3tt/donna/backend/triage"
)

// Pinger is the database ping used by GET /health.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Availability is a chat or embedding probe used by GET /health.
type Availability interface {
	Probe(ctx context.Context) error
}

var _ ServerInterface = (*Server)(nil)

type deviceStore interface {
	SetAPNsToken(ctx context.Context, id uuid.UUID, token string) error
}

// Server implements the generated OpenAPI handlers.
type Server struct {
	captures     *captures.Service
	devices      deviceStore
	sync         *syncsvc.Service
	attachments  *attachments.Service
	db           Pinger
	inference    Availability
	embedding    Availability
	runtime      *inference.Runtime
	integrations *integrations.Registry
	triage       *triage.Store
}

// NewServer returns the API server. captures, devices, sync and attachments may be nil in health-only tests.
func NewServer(svc *captures.Service, devices deviceStore, syncSvc *syncsvc.Service, atts *attachments.Service) *Server {
	return &Server{captures: svc, devices: devices, sync: syncSvc, attachments: atts}
}

// SetDatabase sets the pool used by GET /health to report database reachability.
func (s *Server) SetDatabase(db Pinger) {
	s.db = db
}

// SetInference sets the chat and embedding probes used by GET /health.
func (s *Server) SetInference(chat, embedding Availability) {
	s.inference = chat
	s.embedding = embedding
}

// SetInferenceRuntime sets the live settings used by GET/PUT /inference.
func (s *Server) SetInferenceRuntime(runtime *inference.Runtime) {
	s.runtime = runtime
}

// SetTriage sets the store used by GET /captures/{id} to include rounds and actions.
func (s *Server) SetTriage(store *triage.Store) {
	s.triage = store
}
