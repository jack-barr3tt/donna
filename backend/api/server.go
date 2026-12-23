package api

import (
	"context"

	"github.com/google/uuid"

	"github.com/jack-barr3tt/donna/backend/attachments"
	"github.com/jack-barr3tt/donna/backend/captures"
	"github.com/jack-barr3tt/donna/backend/clarifications"
	"github.com/jack-barr3tt/donna/backend/inference"
	"github.com/jack-barr3tt/donna/backend/plans"
	syncsvc "github.com/jack-barr3tt/donna/backend/sync"
	"github.com/jack-barr3tt/donna/backend/tools"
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
	captures       *captures.Service
	devices        deviceStore
	sync           *syncsvc.Service
	attachments    *attachments.Service
	db             Pinger
	inference      Availability
	embedding      Availability
	runtime        *inference.Runtime
	plans          *plans.Service
	clarifications *clarifications.Service
	tools          *tools.Catalogue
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

// SetPlans sets the store used by GET /captures/{id} to include rounds, plans and tool calls.
func (s *Server) SetPlans(store *plans.Service) {
	s.plans = store
}

// SetClarifications sets the store used by GET /captures/{id} to include questions.
func (s *Server) SetClarifications(store *clarifications.Service) {
	s.clarifications = store
}

// SetTools sets the catalogue used by GET /tools.
func (s *Server) SetTools(catalogue *tools.Catalogue) {
	s.tools = catalogue
}
